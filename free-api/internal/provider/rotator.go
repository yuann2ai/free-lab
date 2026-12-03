package provider

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"freeapi/internal/models"
)

// Rotator orchestrates provider execution with automatic fallback on errors.
type Rotator struct {
	registry *Registry
	logger   *slog.Logger
}

// NewRotator creates a Rotator using the given Registry and logger.
func NewRotator(registry *Registry, logger *slog.Logger) *Rotator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Rotator{
		registry: registry,
		logger:   logger,
	}
}

// Execute runs the request on an explicitly selected provider or falls back through AvailableProviders.
func (r *Rotator) Execute(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	if strings.EqualFold(req.Model, "auto") {
		req.Model = ""
	}
	if req.Provider != "" {
		p, ok := r.registry.Get(req.Provider)
		if !ok || !p.IsAvailable() {
			return nil, fmt.Errorf("provider %s not available", req.Provider)
		}
		start := time.Now()
		resp, err := p.Chat(ctx, req)
		if err != nil {
			r.logger.Warn("provider_failed", "provider", p.Name(), "error", err.Error())
			return nil, err
		}
		resp.ElapsedMs = time.Since(start).Milliseconds()
		return resp, nil
	}

	avail := r.registry.AvailableProviders()
	if len(avail) == 0 {
		return nil, fmt.Errorf("no available CLI or API providers configured; run `freeapi scan` or `freeapi setup`")
	}

	var errs []string
	for _, p := range avail {
		start := time.Now()
		resp, err := p.Chat(ctx, req)
		if err == nil && resp != nil && strings.TrimSpace(resp.Content) != "" {
			resp.ElapsedMs = time.Since(start).Milliseconds()
			r.logger.Info("provider_succeeded", "provider", p.Name(), "elapsed_ms", resp.ElapsedMs)
			return resp, nil
		}
		errMsg := "empty response"
		if err != nil {
			errMsg = err.Error()
		}
		r.logger.Warn("provider_failed", "provider", p.Name(), "duration_ms", time.Since(start).Milliseconds(), "error", errMsg)
		errs = append(errs, fmt.Sprintf("%s: %s", p.Name(), errMsg))
	}

	return nil, fmt.Errorf("all providers failed:\n%s", strings.Join(errs, "\n"))
}
