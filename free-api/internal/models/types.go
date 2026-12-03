package models

import "time"

// Message represents a single turn in a conversation.
type Message struct {
	ID             int64     `json:"id,omitempty"`
	ConversationID string    `json:"conversation_id,omitempty"`
	Role           string    `json:"role"` // "system", "user", "assistant"
	Content        string    `json:"content"`
	Provider       string    `json:"provider,omitempty"`
	CreatedAt      time.Time `json:"created_at,omitempty"`
}

// Conversation represents a persisted multi-turn chat session.
type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatRequest is the unified request passed to providers and the rotator.
type ChatRequest struct {
	Message         string    `json:"message"`
	Messages        []Message `json:"messages,omitempty"`
	FormattedPrompt string    `json:"-"`
	ConversationID  string    `json:"conversation_id,omitempty"`
	Provider        string    `json:"provider,omitempty"`
	Model           string    `json:"model,omitempty"`
	System          string    `json:"system,omitempty"`
	TimeoutSeconds  int       `json:"timeout,omitempty"`
	Raw             bool      `json:"-"`
	NoStream        bool      `json:"-"`
}

// ChatResponse is the unified response returned by providers and HTTP handlers.
type ChatResponse struct {
	Response       string `json:"response"`
	Content        string `json:"content"`
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	ConversationID string `json:"conversation_id,omitempty"`
	ElapsedMs      int64  `json:"elapsed_ms"`
}

// ProviderStatus describes availability and configuration of a provider.
type ProviderStatus struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Model     string `json:"model"`
	Enabled   bool   `json:"enabled"`
	Available bool   `json:"available"`
	Detail    string `json:"detail,omitempty"`
}
