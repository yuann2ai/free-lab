package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	fctx "freeapi/internal/context"
	"freeapi/internal/models"
)

// --- OpenAI-compatible DTOs & Handlers ---

type openAIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIChatRequest struct {
	Model    string              `json:"model"`
	Messages []openAIChatMessage `json:"messages"`
	Stream   bool                `json:"stream"`
}

func (s *Server) handleOpenAIModels(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	var data []map[string]any
	seen := make(map[string]bool)
	addModel := func(id, owner string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		data = append(data, map[string]any{
			"id":       id,
			"object":   "model",
			"created":  now,
			"owned_by": owner,
		})
	}
	for _, p := range s.registry.AvailableProviders() {
		addModel(p.Model(), p.Name())
		if p.Name() == "claude-cli" {
			for _, m := range []string{
				"sonnet",
				"opus",
				"haiku",
				"claude-sonnet-4-5",
				"claude-opus-4-5",
				"claude-haiku-4-5",
			} {
				addModel(m, "claude-cli")
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   data,
	})
}

func (s *Server) handleOpenAIChatCompletions(w http.ResponseWriter, r *http.Request) {
	var req openAIChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if len(req.Messages) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "messages is required"})
		return
	}

	var msgs []models.Message
	var sysPrompt, lastUser string
	for _, m := range req.Messages {
		if m.Role == "system" && sysPrompt == "" {
			sysPrompt = m.Content
		}
		if m.Role == "user" {
			lastUser = m.Content
		}
		msgs = append(msgs, models.Message{Role: m.Role, Content: m.Content})
	}

	chatReq := models.ChatRequest{
		Message:         lastUser,
		Messages:        msgs,
		FormattedPrompt: fctx.FormatForCLI(sysPrompt, msgs, lastUser),
		Model:           req.Model,
		System:          sysPrompt,
	}

	resp, err := s.rotator.Execute(r.Context(), chatReq)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	id := fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano())
	created := time.Now().Unix()

	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.WriteHeader(http.StatusOK)

		chunk := map[string]any{
			"id":      id,
			"object":  "chat.completion.chunk",
			"created": created,
			"model":   resp.Model,
			"choices": []map[string]any{
				{
					"index":         0,
					"delta":         map[string]string{"role": "assistant", "content": resp.Content},
					"finish_reason": nil,
				},
			},
		}
		writeSSEData(w, chunk)
		doneChunk := map[string]any{
			"id":      id,
			"object":  "chat.completion.chunk",
			"created": created,
			"model":   resp.Model,
			"choices": []map[string]any{
				{
					"index":         0,
					"delta":         map[string]any{},
					"finish_reason": "stop",
				},
			},
		}
		writeSSEData(w, doneChunk)
		fmt.Fprint(w, "data: [DONE]\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":      id,
		"object":  "chat.completion",
		"created": created,
		"model":   resp.Model,
		"choices": []map[string]any{
			{
				"index": 0,
				"message": map[string]string{
					"role":    "assistant",
					"content": resp.Content,
				},
				"finish_reason": "stop",
			},
		},
	})
}

// --- Anthropic Messages API (/v1/messages) DTOs & Handlers ---

type anthropicMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type anthropicMessagesRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    json.RawMessage    `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
	Stream    bool               `json:"stream"`
}

func extractAnthropicText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var asStr string
	if err := json.Unmarshal(raw, &asStr); err == nil {
		return asStr
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var parts []string
		for _, b := range blocks {
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return string(raw)
}

func (s *Server) handleAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	var req anthropicMessagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAnthropicError(w, http.StatusBadRequest, "invalid_request_error", "invalid JSON request body")
		return
	}
	if len(req.Messages) == 0 {
		writeAnthropicError(w, http.StatusBadRequest, "invalid_request_error", "messages is required")
		return
	}

	sysPrompt := extractAnthropicText(req.System)
	var msgs []models.Message
	if sysPrompt != "" {
		msgs = append(msgs, models.Message{Role: "system", Content: sysPrompt})
	}
	var lastUser string
	for _, m := range req.Messages {
		text := extractAnthropicText(m.Content)
		if m.Role == "user" {
			lastUser = text
		}
		msgs = append(msgs, models.Message{Role: m.Role, Content: text})
	}

	chatReq := models.ChatRequest{
		Message:         lastUser,
		Messages:        msgs,
		FormattedPrompt: fctx.FormatForCLI(sysPrompt, msgs, lastUser),
		Model:           req.Model,
		System:          sysPrompt,
	}

	resp, err := s.rotator.Execute(r.Context(), chatReq)
	if err != nil {
		writeAnthropicError(w, http.StatusBadGateway, "api_error", err.Error())
		return
	}

	msgID := fmt.Sprintf("msg_%d", time.Now().UnixNano())
	modelName := req.Model
	if modelName == "" {
		modelName = resp.Model
	}
	inputTokens := estimateTokens(lastUser)
	outputTokens := estimateTokens(resp.Content)

	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.WriteHeader(http.StatusOK)

		writeAnthropicSSE(w, "message_start", map[string]any{
			"type": "message_start",
			"message": map[string]any{
				"id":            msgID,
				"type":          "message",
				"role":          "assistant",
				"content":       []any{},
				"model":         modelName,
				"stop_reason":   nil,
				"stop_sequence": nil,
				"usage":         map[string]int{"input_tokens": inputTokens, "output_tokens": 0},
			},
		})
		writeAnthropicSSE(w, "content_block_start", map[string]any{
			"type":          "content_block_start",
			"index":         0,
			"content_block": map[string]string{"type": "text", "text": ""},
		})
		writeAnthropicSSE(w, "content_block_delta", map[string]any{
			"type":  "content_block_delta",
			"index": 0,
			"delta": map[string]string{"type": "text_delta", "text": resp.Content},
		})
		writeAnthropicSSE(w, "content_block_stop", map[string]any{
			"type":  "content_block_stop",
			"index": 0,
		})
		writeAnthropicSSE(w, "message_delta", map[string]any{
			"type":  "message_delta",
			"delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil},
			"usage": map[string]int{"output_tokens": outputTokens},
		})
		writeAnthropicSSE(w, "message_stop", map[string]any{
			"type": "message_stop",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":            msgID,
		"type":          "message",
		"role":          "assistant",
		"model":         modelName,
		"stop_reason":   "end_turn",
		"stop_sequence": nil,
		"content": []map[string]string{
			{"type": "text", "text": resp.Content},
		},
		"usage": map[string]int{
			"input_tokens":  inputTokens,
			"output_tokens": outputTokens,
		},
	})
}

func (s *Server) handleAnthropicCountTokens(w http.ResponseWriter, r *http.Request) {
	var req anthropicMessagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAnthropicError(w, http.StatusBadRequest, "invalid_request_error", "invalid JSON")
		return
	}
	total := estimateTokens(extractAnthropicText(req.System))
	for _, m := range req.Messages {
		total += estimateTokens(extractAnthropicText(m.Content))
	}
	writeJSON(w, http.StatusOK, map[string]int{"input_tokens": total})
}

func estimateTokens(s string) int {
	n := len([]rune(strings.TrimSpace(s)))
	if n == 0 {
		return 0
	}
	est := n / 3
	if est < 1 {
		return 1
	}
	return est
}

func writeAnthropicError(w http.ResponseWriter, status int, errType, msg string) {
	writeJSON(w, status, map[string]any{
		"type": "error",
		"error": map[string]string{
			"type":    errType,
			"message": msg,
		},
	})
}

func writeAnthropicSSE(w http.ResponseWriter, event string, payload any) {
	b, _ := json.Marshal(payload)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b))
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func writeSSEData(w http.ResponseWriter, payload any) {
	b, _ := json.Marshal(payload)
	fmt.Fprintf(w, "data: %s\n\n", string(b))
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}
