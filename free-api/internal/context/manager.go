package context

import (
	"fmt"
	"strings"

	"freeapi/internal/models"
)

// Manager builds sliding-window conversation contexts for both API and CLI providers.
type Manager struct {
	store      *Store
	maxMessage int
}

// NewManager creates a Manager backed by Store with the given sliding window size.
func NewManager(store *Store, maxMessages int) *Manager {
	if maxMessages <= 0 {
		maxMessages = 20
	}
	if maxMessages > 100 {
		maxMessages = 100
	}
	return &Manager{store: store, maxMessage: maxMessages}
}

// BuildMessages loads recent history for convID and appends the current user prompt.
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

// FormatForCLI serializes message history into a single prompt string for CLI providers.
func FormatForCLI(systemPrompt string, history []models.Message, latestPrompt string) string {
	var b strings.Builder

	if strings.TrimSpace(systemPrompt) != "" {
		fmt.Fprintf(&b, "[System]: %s\n\n", strings.TrimSpace(systemPrompt))
	}

	var past []models.Message
	for _, msg := range history {
		if msg.Role == "system" {
			continue
		}
		past = append(past, msg)
	}
	// Exclude the trailing user message if it matches latestPrompt (already appended)
	if len(past) > 0 && past[len(past)-1].Role == "user" && past[len(past)-1].Content == latestPrompt {
		past = past[:len(past)-1]
	}

	if len(past) > 0 {
		b.WriteString("[Conversation History]:\n")
		for _, msg := range past {
			roleLabel := "User"
			if msg.Role == "assistant" {
				roleLabel = "Assistant"
			}
			fmt.Fprintf(&b, "%s: %s\n", roleLabel, msg.Content)
		}
		b.WriteString("\n[Current Request]:\n")
		fmt.Fprintf(&b, "User: %s", latestPrompt)
		return b.String()
	}

	if b.Len() > 0 {
		fmt.Fprintf(&b, "User: %s", latestPrompt)
		return b.String()
	}
	return latestPrompt
}
