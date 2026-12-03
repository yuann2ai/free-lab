package models

import "time"

// Message represents a single conversation turn.
type Message struct {
	ID             int64     `json:"id,omitempty"`
	ConversationID string    `json:"conversation_id,omitempty"`
	Role           string    `json:"role"` // "system", "user", "assistant"
	Content        string    `json:"content"`
	Provider       string    `json:"provider,omitempty"`
	Model          string    `json:"model,omitempty"`
	CreatedAt      time.Time `json:"created_at,omitempty"`
}

// Conversation represents a persisted multi-turn session.
type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatRequest is the internal normalized chat request.
type ChatRequest struct {
	Message        string    `json:"message"`
	Messages       []Message `json:"messages,omitempty"`
	ConversationID string    `json:"conversation_id,omitempty"`
	Provider       string    `json:"provider,omitempty"`
	Model          string    `json:"model,omitempty"`
	System         string    `json:"system,omitempty"`
	Temperature    *float64  `json:"temperature,omitempty"`
	MaxTokens      *int      `json:"max_tokens,omitempty"`
	TimeoutSeconds int       `json:"timeout,omitempty"`
}

// ChatResponse is the internal normalized chat response.
type ChatResponse struct {
	Content        string `json:"content"`
	Provider       string `json:"provider"`
	Tier           string `json:"tier"`
	Model          string `json:"model"`
	ConversationID string `json:"conversation_id,omitempty"`
	ElapsedMs      int64  `json:"elapsed_ms"`
}

// ProviderStatus reports availability and rate-limit configuration.
type ProviderStatus struct {
	Name      string `json:"name"`
	Tier      string `json:"tier"`
	Model     string `json:"model"`
	Enabled   bool   `json:"enabled"`
	Available bool   `json:"available"`
	RPMLimit  int    `json:"rpm_limit"`
	Detail    string `json:"detail,omitempty"`
}

// OpenAI-compatible DTOs for /v1/chat/completions and /v1/models.
type OpenAIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type OpenAIChatRequest struct {
	Model       string              `json:"model"`
	Messages    []OpenAIChatMessage `json:"messages"`
	Temperature *float64            `json:"temperature,omitempty"`
	MaxTokens   *int                `json:"max_tokens,omitempty"`
}

type OpenAIChatChoice struct {
	Index        int               `json:"index"`
	Message      OpenAIChatMessage `json:"message"`
	FinishReason string            `json:"finish_reason"`
}

type OpenAIChatResponse struct {
	ID      string             `json:"id"`
	Object  string             `json:"object"`
	Created int64              `json:"created"`
	Model   string             `json:"model"`
	Choices []OpenAIChatChoice `json:"choices"`
}

type OpenAIModelInfo struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type OpenAIModelList struct {
	Object string            `json:"object"`
	Data   []OpenAIModelInfo `json:"data"`
}
