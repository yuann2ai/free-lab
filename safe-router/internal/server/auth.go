package server

import (
	"net/http"
	"strings"
)

// BearerAuthMiddleware enforces Bearer token auth when localAPIKey is non-empty.
func BearerAuthMiddleware(localAPIKey string, next http.Handler) http.Handler {
	key := strings.TrimSpace(localAPIKey)
	if key == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/openapi.json" || r.URL.Path == "/swagger" {
			next.ServeHTTP(w, r)
			return
		}
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") || strings.TrimPrefix(auth, "Bearer ") != key {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": map[string]string{
					"message": "Unauthorized: invalid or missing Bearer token",
					"type":    "authentication_error",
				},
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}
