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

type CohereProvider struct {
	apiKey  string
	model   string
	enabled bool
	client  *http.Client
}

func NewCohereProvider(apiKey, model string, enabled bool, timeoutSeconds int) *CohereProvider {
	if model == "" {
		model = "command-r-plus"
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 90
	}
	return &CohereProvider{
		apiKey:  apiKey,
		model:   model,
		enabled: enabled,
		client:  &http.Client{Timeout: time.Duration(timeoutSeconds) * time.Second},
	}
}

func (c *CohereProvider) Name() string       { return "cohere" }
func (c *CohereProvider) Tier() ProviderTier { return TierFreeAPI }
func (c *CohereProvider) Model() string      { return c.model }
func (c *CohereProvider) IsAvailable(ctx context.Context) bool {
	return c.enabled && strings.TrimSpace(c.apiKey) != ""
}

func (c *CohereProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	model := c.model
	if req.Model != "" {
		model = req.Model
	}
	payload := map[string]any{
		"model":    model,
		"messages": buildAPIMessages(req),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.cohere.com/v2/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(httpReq)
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
		Message struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, err
	}
	var texts []string
	for _, item := range parsed.Message.Content {
		if item.Text != "" {
			texts = append(texts, item.Text)
		}
	}
	content := strings.TrimSpace(strings.Join(texts, "\n"))
	if content == "" {
		return nil, fmt.Errorf("cohere returned empty text")
	}
	return &models.ChatResponse{
		Content:  content,
		Provider: "cohere",
		Tier:     string(TierFreeAPI),
		Model:    model,
	}, nil
}
