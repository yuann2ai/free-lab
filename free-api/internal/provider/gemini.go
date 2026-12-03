package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"freeapi/internal/models"
)

// GeminiProvider calls the native Google Generative Language REST API.
type GeminiProvider struct {
	apiKey  string
	model   string
	enabled bool
	client  *http.Client
}

// NewGeminiProvider creates a native Google Gemini REST API provider.
func NewGeminiProvider(apiKey, model string, enabled bool, timeoutSeconds int) *GeminiProvider {
	if model == "" {
		model = "gemini-2.5-flash"
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 120
	}
	return &GeminiProvider{
		apiKey:  apiKey,
		model:   model,
		enabled: enabled,
		client:  &http.Client{Timeout: time.Duration(timeoutSeconds) * time.Second},
	}
}

func (g *GeminiProvider) Name() string       { return "gemini" }
func (g *GeminiProvider) Type() ProviderType { return TypeAPI }
func (g *GeminiProvider) Model() string      { return g.model }
func (g *GeminiProvider) IsAvailable() bool  { return g.enabled && strings.TrimSpace(g.apiKey) != "" }

func (g *GeminiProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	model := g.model
	if req.Model != "" {
		model = req.Model
	}

	var contents []map[string]any
	var sysParts []map[string]string

	if len(req.Messages) > 0 {
		for _, m := range req.Messages {
			if m.Role == "system" {
				sysParts = append(sysParts, map[string]string{"text": m.Content})
				continue
			}
			role := "user"
			if m.Role == "assistant" {
				role = "model"
			}
			contents = append(contents, map[string]any{
				"role":  role,
				"parts": []map[string]string{{"text": m.Content}},
			})
		}
	} else {
		if strings.TrimSpace(req.System) != "" {
			sysParts = append(sysParts, map[string]string{"text": req.System})
		}
		contents = append(contents, map[string]any{
			"role":  "user",
			"parts": []map[string]string{{"text": req.Message}},
		})
	}

	payload := map[string]any{"contents": contents}
	if len(sysParts) > 0 {
		payload["systemInstruction"] = map[string]any{"parts": sysParts}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, g.apiKey)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("http %d: %s", resp.StatusCode, truncate(string(respBytes), 300))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("decode gemini response: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("gemini returned empty candidates")
	}

	var parts []string
	for _, p := range parsed.Candidates[0].Content.Parts {
		if p.Text != "" {
			parts = append(parts, p.Text)
		}
	}
	content := strings.TrimSpace(strings.Join(parts, "\n"))
	if content == "" {
		return nil, fmt.Errorf("gemini returned empty text")
	}

	return &models.ChatResponse{
		Response: content,
		Content:  content,
		Provider: "gemini",
		Model:    model,
	}, nil
}
