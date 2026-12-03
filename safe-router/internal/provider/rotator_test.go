package provider

import (
	"context"
	"testing"
	"time"

	"saferouter/internal/models"
)

type mockProvider struct {
	name      string
	tier      ProviderTier
	available bool
	calls     int
	resp      string
	err       error
}

func (m *mockProvider) Name() string                      { return m.name }
func (m *mockProvider) Tier() ProviderTier                { return m.tier }
func (m *mockProvider) Model() string                     { return "mock-model" }
func (m *mockProvider) IsAvailable(context.Context) bool  { return m.available }
func (m *mockProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	m.calls++
	if m.err != nil {
		return nil, m.err
	}
	return &models.ChatResponse{
		Content:  m.resp,
		Provider: m.name,
		Tier:     string(m.tier),
		Model:    "mock-model",
	}, nil
}

func TestRotatorFallbackAndCooldown(t *testing.T) {
	p1 := &mockProvider{name: "p1", tier: TierFreeAPI, available: true, err: &HTTPError{StatusCode: 429, Body: "rate limit"}}
	p2 := &mockProvider{name: "p2", tier: TierFreeAPI, available: true, resp: "ok from p2"}

	reg := &Registry{
		byName:  map[string]Provider{"p1": p1, "p2": p2},
		ordered: []Provider{p1, p2},
	}
	rot := NewRotator(reg, nil)
	rot.cooldownPeriod = 5 * time.Second

	// First request triggers 429 on p1, falls back to p2
	resp, err := rot.Execute(context.Background(), models.ChatRequest{Message: "hi"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Provider != "p2" {
		t.Fatalf("expected p2, got %s", resp.Provider)
	}
	if p1.calls != 1 {
		t.Fatalf("expected 1 call to p1, got %d", p1.calls)
	}

	// Second request should skip p1 due to cooldown
	_, err = rot.Execute(context.Background(), models.ChatRequest{Message: "hi again"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p1.calls != 1 {
		t.Fatalf("expected p1 to remain skipped during cooldown, calls=%d", p1.calls)
	}
}
