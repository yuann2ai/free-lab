package provider

import (
	"context"
	"errors"
	"testing"

	"freeapi/internal/models"
)

type stubProvider struct {
	name      string
	available bool
	resp      string
	err       error
}

func (s *stubProvider) Name() string       { return s.name }
func (s *stubProvider) Type() ProviderType { return TypeAPI }
func (s *stubProvider) Model() string      { return "stub-model" }
func (s *stubProvider) IsAvailable() bool  { return s.available }
func (s *stubProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &models.ChatResponse{
		Response: s.resp,
		Content:  s.resp,
		Provider: s.name,
		Model:    "stub-model",
	}, nil
}

func TestRotatorFallback(t *testing.T) {
	reg := &Registry{
		byName: map[string]Provider{
			"p1": &stubProvider{name: "p1", available: true, err: errors.New("rate limit 429")},
			"p2": &stubProvider{name: "p2", available: true, resp: "ok from p2"},
		},
	}
	reg.ordered = []Provider{reg.byName["p1"], reg.byName["p2"]}

	rot := NewRotator(reg, nil)
	resp, err := rot.Execute(context.Background(), models.ChatRequest{Message: "hello"})
	if err != nil {
		t.Fatalf("expected fallback to succeed, got error: %v", err)
	}
	if resp.Provider != "p2" || resp.Content != "ok from p2" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}
