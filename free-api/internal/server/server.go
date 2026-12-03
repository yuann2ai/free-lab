package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"freeapi/internal/config"
	fctx "freeapi/internal/context"
	"freeapi/internal/models"
	"freeapi/internal/provider"
)

// Server exposes the local HTTP API gateway.
type Server struct {
	cfg      *config.Config
	registry *provider.Registry
	rotator  *provider.Rotator
	store    *fctx.Store
	ctxMgr   *fctx.Manager
}

// NewServer creates a new HTTP gateway Server.
func NewServer(cfg *config.Config, registry *provider.Registry, rotator *provider.Rotator, store *fctx.Store) *Server {
	return &Server{
		cfg:      cfg,
		registry: registry,
		rotator:  rotator,
		store:    store,
		ctxMgr:   fctx.NewManager(store, cfg.MaxContextMessages),
	}
}

// Handler returns the configured http.Handler using Go 1.22+ ServeMux routing.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("POST /freeapi/chat", s.handleChat)
	mux.HandleFunc("GET /v1/models", s.handleOpenAIModels)
	mux.HandleFunc("POST /v1/chat/completions", s.handleOpenAIChatCompletions)
	mux.HandleFunc("POST /v1/messages", s.handleAnthropicMessages)
	mux.HandleFunc("POST /v1/messages/count_tokens", s.handleAnthropicCountTokens)
	mux.HandleFunc("GET /openapi.json", s.handleOpenAPI)
	mux.HandleFunc("GET /swagger", s.handleSwagger)
	return mux
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	var names []string
	for _, p := range s.registry.AvailableProviders() {
		names = append(names, p.Name())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":              "ok",
		"available_providers": names,
	})
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var req models.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON request body"})
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "message is required"})
		return
	}
	if req.System == "" {
		req.System = s.cfg.DefaultSystemPrompt
	}

	convID := req.ConversationID
	if s.store != nil {
		var err error
		convID, err = s.store.EnsureConversation(convID, req.Message)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		msgs, err := s.ctxMgr.BuildMessages(convID, req.System, req.Message)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		req.Messages = msgs
		req.FormattedPrompt = fctx.FormatForCLI(req.System, msgs, req.Message)
	}

	resp, err := s.rotator.Execute(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	resp.ConversationID = convID

	if s.store != nil && convID != "" {
		_ = s.store.AddMessage(convID, "user", req.Message, "")
		_ = s.store.AddMessage(convID, "assistant", resp.Content, resp.Provider)
	}

	writeJSON(w, http.StatusOK, resp)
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
