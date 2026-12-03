package context

import (
	"strings"

	"saferouter/internal/models"
)

// Manager builds sliding-window []models.Message slices for API and local LLM providers.
type Manager struct {
	store      *Store
	maxMessage int
}

func NewManager(store *Store, maxMessages int) *Manager {
	if maxMessages <= 0 {
		maxMessages = 20
	}
	if maxMessages > 100 {
		maxMessages = 100
	}
	return &Manager{store: store, maxMessage: maxMessages}
}

func (m *Manager) BuildMessages(convID, systemPrompt, userPrompt string) ([]models.Message, error) {
	var out []models.Message
	if strings.TrimSpace(systemPrompt) != "" {
		out = append(out, models.Message{
			Role:    "system",
			Content: systemPrompt,
		})
	}
	if convID != "" && m.store != nil {
		hist, err := m.store.GetRecentMessages(convID, m.maxMessage)
		if err != nil {
			return nil, err
		}
		for _, msg := range hist {
			if msg.Role == "system" && systemPrompt != "" {
				continue
			}
			out = append(out, msg)
		}
	}
	out = append(out, models.Message{
		Role:    "user",
		Content: userPrompt,
	})
	return out, nil
}
