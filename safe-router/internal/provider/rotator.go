package provider

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"saferouter/internal/models"
)

// Rotator executes requests across ordered providers with cooldown tracking on 429/5xx.
type Rotator struct {
	registry        *Registry
	logger          *slog.Logger
	mu              sync.RWMutex
	cooldowns       map[string]time.Time
	cooldownPeriod  time.Duration
}

func NewRotator(registry *Registry, logger *slog.Logger) *Rotator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Rotator{
		registry:       registry,
		logger:         logger,
		cooldowns:      make(map[string]time.Time),
		cooldownPeriod: 60 * time.Second,
	}
}

func (r *Rotator) isCoolingDown(name string) bool {
	r.mu.RLock()
	until, ok := r.cooldowns[name]
	r.mu.RUnlock()
	if !ok {
		return false
	}
	return time.Now().Before(until)
}

func (r *Rotator) setCooldown(name string, d time.Duration) {
	r.mu.Lock()
	r.cooldowns[name] = time.Now().Add(d)
	r.mu.Unlock()
}

func (r *Rotator) Execute(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	if req.Provider != "" {
		p, ok := r.registry.Get(req.Provider)
		if !ok || !p.IsAvailable(ctx) {
			return nil, fmt.Errorf("provider %s not configured or unreachable", req.Provider)
		}
		start := time.Now()
		resp, err := p.Chat(ctx, req)
		if err != nil {
			if isRateLimitOrTransient(err) {
				r.setCooldown(p.Name(), r.cooldownPeriod)
			}
			return nil, err
		}
		resp.ElapsedMs = time.Since(start).Milliseconds()
		return resp, nil
	}

	var errs []string
	for _, p := range r.registry.OrderedProviders() {
		if r.isCoolingDown(p.Name()) || !p.IsAvailable(ctx) {
			continue
		}
		start := time.Now()
		resp, err := p.Chat(ctx, req)
		if err == nil && resp != nil && strings.TrimSpace(resp.Content) != "" {
			resp.ElapsedMs = time.Since(start).Milliseconds()
			r.logger.Info("provider_succeeded", "provider", p.Name(), "tier", p.Tier(), "elapsed_ms", resp.ElapsedMs)
			return resp, nil
		}

		if isRateLimitOrTransient(err) {
			r.setCooldown(p.Name(), r.cooldownPeriod)
		}
		reason := classifyError(err)
		r.logger.Warn("provider_fallback", "provider", p.Name(), "reason", reason)
		errs = append(errs, fmt.Sprintf("%s: %s", p.Name(), reason))
	}

	return nil, fmt.Errorf("all configured providers failed:\n%s", strings.Join(errs, "\n"))
}

func isRateLimitOrTransient(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return isRetryableStatus(httpErr.StatusCode)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "429") || strings.Contains(low, "timeout") || strings.Contains(low, "connection refused")
}

func classifyError(err error) string {
	if err == nil {
		return "empty_response"
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return fmt.Sprintf("http_%d", httpErr.StatusCode)
	}
	return err.Error()
}
