package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"freeapi/internal/config"
	"freeapi/internal/provider"
)

func TestCompatEndpointsValidation(t *testing.T) {
	cfg := config.DefaultConfig()
	reg := provider.NewRegistry(cfg)
	rot := provider.NewRotator(reg, nil)
	srv := NewServer(cfg, reg, rot, nil)
	h := srv.Handler()

	// 1. /v1/models should return 200 OK with list object
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /v1/models, got %d", rec.Code)
	}
	var modelsResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &modelsResp); err != nil {
		t.Fatalf("invalid json from /v1/models: %v", err)
	}
	if modelsResp["object"] != "list" {
		t.Fatalf("expected object=list, got %v", modelsResp["object"])
	}

	// 2. /v1/messages/count_tokens should estimate tokens
	tokBody := bytes.NewBufferString(`{"system":"sys","messages":[{"role":"user","content":"hello world"}]}`)
	req = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", tokBody)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for count_tokens, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "input_tokens") {
		t.Fatalf("expected input_tokens in response, got %s", rec.Body.String())
	}

	// 3. /v1/messages missing messages should return 400 Anthropic error
	req = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewBufferString(`{"messages":[]}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty messages, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "invalid_request_error") {
		t.Fatalf("expected invalid_request_error, got %s", rec.Body.String())
	}

	// 4. /v1/chat/completions missing messages should return 400
	req = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"messages":[]}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty openai messages, got %d", rec.Code)
	}
}
