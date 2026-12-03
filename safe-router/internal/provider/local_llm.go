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

// LocalLLMProvider connects to self-hosted Ollama or LM Studio instances.
type LocalLLMProvider struct {
	name        string // "ollama" or "lmstudio"
	baseURL     string
	model       string
	enabled     bool
	probeClient *http.Client
	chatClient  *http.Client
}

func NewLocalLLMProvider(name, baseURL, model string, enabled bool, timeoutSeconds int) *LocalLLMProvider {
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" {
		if name == "ollama" {
			baseURL = "http://127.0.0.1:11434"
		} else {
			baseURL = "http://127.0.0.1:1234"
		}
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 90
	}
	return &LocalLLMProvider{
		name:        name,
		baseURL:     baseURL,
		model:       model,
		enabled:     enabled,
		probeClient: &http.Client{Timeout: 500 * time.Millisecond},
		chatClient:  &http.Client{Timeout: time.Duration(timeoutSeconds) * time.Second},
	}
}

func (l *LocalLLMProvider) Name() string       { return l.name }
func (l *LocalLLMProvider) Tier() ProviderTier { return TierLocal }
func (l *LocalLLMProvider) Model() string      { return l.model }

func (l *LocalLLMProvider) DiscoverModels(ctx context.Context) ([]string, error) {
	if !l.enabled {
		return nil, nil
	}
	if l.name == "ollama" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.baseURL+"/api/tags", nil)
		if err != nil {
			return nil, err
		}
		resp, err := l.probeClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("status %d", resp.StatusCode)
		}
		var out struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return nil, err
		}
		var names []string
		for _, m := range out.Models {
			names = append(names, m.Name)
		}
		return names, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.baseURL+"/v1/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := l.probeClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	var names []string
	for _, m := range out.Data {
		names = append(names, m.ID)
	}
	return names, nil
}

func (l *LocalLLMProvider) IsAvailable(ctx context.Context) bool {
	if !l.enabled {
		return false
	}
	modelsList, err := l.DiscoverModels(ctx)
	if err != nil || len(modelsList) == 0 {
		return false
	}
	if l.model == "" {
		l.model = modelsList[0]
	}
	return true
}

func (l *LocalLLMProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	model := l.model
	if req.Model != "" {
		model = req.Model
	}
	if model == "" {
		if discovered, err := l.DiscoverModels(ctx); err == nil && len(discovered) > 0 {
			model = discovered[0]
		}
	}

	payload := map[string]any{
		"model":    model,
		"messages": buildAPIMessages(req),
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

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, l.baseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := l.chatClient.Do(httpReq)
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
		return nil, fmt.Errorf("%s returned empty choices", l.name)
	}

	return &models.ChatResponse{
		Content:  strings.TrimSpace(parsed.Choices[0].Message.Content),
		Provider: l.name,
		Tier:     string(TierLocal),
		Model:    model,
	}, nil
}
