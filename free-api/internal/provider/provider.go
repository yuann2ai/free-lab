package provider

import (
	"context"
	"freeapi/internal/models"
)

type ProviderType string

const (
	TypeCLI ProviderType = "cli"
	TypeAPI ProviderType = "api"
)

// Provider defines the unified interface for both CLI wrappers and HTTP API clients.
type Provider interface {
	Name() string
	Type() ProviderType
	Model() string
	IsAvailable() bool
	Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error)
}
