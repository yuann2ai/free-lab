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

	"saferouter/internal/models"
)

type OpenAICompatProvider struct {
	name      string
	endpoint  string
	apiKey    string
	accountID string
	model     string
	enabled   bool
	client    *http.Client
}

func NewOpenAICompatProvider(name, endpoint, apiKey, accountID, model string, enabled bool, timeoutSeconds int) *OpenAICompatProvider {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 90
	}
	return &OpenAICompatProvider{
		name:      name,
		endpoint:  endpoint,
		apiKey:    apiKey,
		accountID: accountID,
		model:     model,
		enabled:   enabled,
		client:    &http.Client{Timeout: time.Duration(timeoutSeconds) * time.Second},
	}
}

func (p *OpenAICompatProvider) Name() string       { return p.name }
func (p *OpenAICompatProvider) Tier() ProviderTier { return TierFreeAPI }
func (p *OpenAICompatProvider) Model() string      { return p.model }

func (p *OpenAICompatProvider) IsAvailable(ctx context.Context) bool {
	if !p.enabled || strings.TrimSpace(p.apiKey) == "" {
		return false
	}
	if p.name == "cloudflare" && strings.TrimSpace(p.accountID) == "" {
		return false
	}
	return true
}

func (p *OpenAICompatProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	model := p.model
	if req.Model != "" {
		model = req.Model
	}
	msgs := buildAPIMessages(req)

	if p.name == "cloudflare" {
		return p.chatCloudflare(ctx, model, msgs)
	}

	payload := map[string]any{
		"model":    model,
		"messages": msgs,
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.MaxTokens != nil {
		payload["max_tokens"] = *req.MaxTokens
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: truncate(string(respBytes), 300)}
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return nil, fmt.Errorf("%s returned empty choices", p.name)
	}

	return &models.ChatResponse{
		Content:  strings.TrimSpace(parsed.Choices[0].Message.Content),
		Provider: p.name,
		Tier:     string(TierFreeAPI),
		Model:    model,
	}, nil
}

func (p *OpenAICompatProvider) chatCloudflare(ctx context.Context, model string, msgs []map[string]string) (*models.ChatResponse, error) {
	url := fmt.Sprintf("https://api.cloudflare.com/client/v4/accounts/%s/ai/run/%s", p.accountID, model)
	body, err := json.Marshal(map[string]any{"messages": msgs})
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: truncate(string(respBytes), 300)}
	}

	var parsed struct {
		Result struct {
			Response string `json:"response"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, err
	}
	content := strings.TrimSpace(parsed.Result.Response)
	if content == "" {
		return nil, fmt.Errorf("cloudflare returned empty response")
	}
	return &models.ChatResponse{
		Content:  content,
		Provider: p.name,
		Tier:     string(TierFreeAPI),
		Model:    model,
	}, nil
}

func buildAPIMessages(req models.ChatRequest) []map[string]string {
	var msgs []map[string]string
	if len(req.Messages) > 0 {
		for _, m := range req.Messages {
			msgs = append(msgs, map[string]string{"role": m.Role, "content": m.Content})
		}
		return msgs
	}
	if strings.TrimSpace(req.System) != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": req.System})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": req.Message})
	return msgs
}
