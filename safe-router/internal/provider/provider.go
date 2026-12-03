package provider

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"saferouter/internal/models"

	"golang.org/x/time/rate"
)

type ProviderTier string

const (
	TierLocal   ProviderTier = "local"
	TierFreeAPI ProviderTier = "free_api"
	TierPaidAPI ProviderTier = "paid_api"
)

type Provider interface {
	Name() string
	Tier() ProviderTier
	Model() string
	IsAvailable(ctx context.Context) bool
	Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error)
}

// HTTPError captures HTTP status codes for rate-limit and transient error classification.
type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("http %d: %s", e.StatusCode, e.Body)
}

// RateLimitedProvider wraps a Provider with a token-bucket RPM limiter.
type RateLimitedProvider struct {
	inner    Provider
	limiter  *rate.Limiter
	rpmLimit int
}

func NewRateLimitedProvider(inner Provider, rpmLimit int) *RateLimitedProvider {
	var lim *rate.Limiter
	if rpmLimit > 0 {
		perSec := rate.Every(time.Minute / time.Duration(rpmLimit))
		lim = rate.NewLimiter(perSec, 1)
	}
	return &RateLimitedProvider{
		inner:    inner,
		limiter:  lim,
		rpmLimit: rpmLimit,
	}
}

func (r *RateLimitedProvider) Name() string       { return r.inner.Name() }
func (r *RateLimitedProvider) Tier() ProviderTier { return r.inner.Tier() }
func (r *RateLimitedProvider) Model() string      { return r.inner.Model() }
func (r *RateLimitedProvider) RPMLimit() int      { return r.rpmLimit }
func (r *RateLimitedProvider) IsAvailable(ctx context.Context) bool {
	return r.inner.IsAvailable(ctx)
}

func (r *RateLimitedProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	if r.limiter != nil {
		if err := r.limiter.Wait(ctx); err != nil {
			return nil, fmt.Errorf("rate limiter wait: %w", err)
		}
	}
	return r.inner.Chat(ctx, req)
}

func (r *RateLimitedProvider) Inner() Provider {
	return r.inner
}

func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
