package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"saferouter/internal/config"
	sctx "saferouter/internal/context"
	"saferouter/internal/models"
	"saferouter/internal/provider"
)

type Server struct {
	cfg      *config.Config
	registry *provider.Registry
	rotator  *provider.Rotator
	store    *sctx.Store
	ctxMgr   *sctx.Manager
}

func NewServer(cfg *config.Config, registry *provider.Registry, rotator *provider.Rotator, store *sctx.Store) *Server {
	return &Server{
		cfg:      cfg,
		registry: registry,
		rotator:  rotator,
		store:    store,
		ctxMgr:   sctx.NewManager(store, cfg.MaxContextMessages),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /v1/models", s.handleModels)
	mux.HandleFunc("POST /v1/chat/completions", s.handleChatCompletions)
	mux.HandleFunc("GET /openapi.json", s.handleOpenAPI)
	mux.HandleFunc("GET /swagger", s.handleSwagger)
	return BearerAuthMiddleware(s.cfg.Server.LocalAPIKey, mux)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	var localEngines []string
	var apiProviders []string
	for _, p := range s.registry.AvailableProviders(r.Context()) {
		if p.Tier() == provider.TierLocal {
			localEngines = append(localEngines, p.Name())
		} else {
			apiProviders = append(apiProviders, p.Name())
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"local_engines": localEngines,
		"api_providers": apiProviders,
	})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	var list []models.OpenAIModelInfo
	for _, p := range s.registry.AvailableProviders(r.Context()) {
		list = append(list, models.OpenAIModelInfo{
			ID:      p.Model(),
			Object:  "model",
			Created: now,
			OwnedBy: p.Name(),
		})
	}
	writeJSON(w, http.StatusOK, models.OpenAIModelList{
		Object: "list",
		Data:   list,
	})
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	var req models.OpenAIChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if len(req.Messages) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "messages is required"})
		return
	}

	convID := strings.TrimSpace(r.Header.Get("X-Conversation-ID"))
	var msgs []models.Message
	var lastUserMsg string
	for _, m := range req.Messages {
		msgs = append(msgs, models.Message{Role: m.Role, Content: m.Content})
		if m.Role == "user" {
			lastUserMsg = m.Content
		}
	}

	if convID != "" && s.store != nil && lastUserMsg != "" {
		var err error
		convID, err = s.store.EnsureConversation(convID, lastUserMsg)
		if err == nil {
			if built, err := s.ctxMgr.BuildMessages(convID, s.cfg.DefaultSystemPrompt, lastUserMsg); err == nil {
				msgs = built
			}
		}
	}

	chatReq := models.ChatRequest{
		Message:        lastUserMsg,
		Messages:       msgs,
		ConversationID: convID,
		Model:          req.Model,
		Temperature:    req.Temperature,
		MaxTokens:      req.MaxTokens,
	}

	resp, err := s.rotator.Execute(r.Context(), chatReq)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	if convID != "" && s.store != nil {
		if lastUserMsg != "" {
			_ = s.store.AddMessage(convID, "user", lastUserMsg, "", "")
		}
		_ = s.store.AddMessage(convID, "assistant", resp.Content, resp.Provider, resp.Model)
		w.Header().Set("X-Conversation-ID", convID)
	}

	writeJSON(w, http.StatusOK, models.OpenAIChatResponse{
		ID:      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   resp.Model,
		Choices: []models.OpenAIChatChoice{
			{
				Index: 0,
				Message: models.OpenAIChatMessage{
					Role:    "assistant",
					Content: resp.Content,
				},
				FinishReason: "stop",
			},
		},
	})
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(OpenAPISpecJSON))
}

func (s *Server) handleSwagger(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(SwaggerUIHTML))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
