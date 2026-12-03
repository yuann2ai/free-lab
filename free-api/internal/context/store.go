package context

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"freeapi/internal/models"

	_ "modernc.org/sqlite"
)

// Store manages SQLite persistence for conversations and messages.
type Store struct {
	db *sql.DB
}

// NewStore opens or creates the SQLite database at dbPath and runs schema migrations.
func NewStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Enable foreign keys
	if _, err := db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS conversations (
	id TEXT PRIMARY KEY,
	title TEXT,
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	conversation_id TEXT NOT NULL,
	role TEXT NOT NULL,
	content TEXT NOT NULL,
	provider TEXT,
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
	FOREIGN KEY(conversation_id) REFERENCES conversations(id) ON DELETE CASCADE
);`
	_, err := s.db.Exec(schema)
	return err
}

func newShortID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CreateConversation inserts a new conversation with an 8-char hex ID.
func (s *Store) CreateConversation(title string) (string, error) {
	id, err := newShortID()
	if err != nil {
		return "", err
	}
	title = strings.TrimSpace(title)
	if len([]rune(title)) > 50 {
		title = string([]rune(title)[:50])
	}
	_, err = s.db.Exec(
		`INSERT INTO conversations (id, title) VALUES (?, ?)`,
		id, title,
	)
	if err != nil {
		return "", err
	}
	return id, nil
}

// EnsureConversation creates the conversation if it does not already exist.
func (s *Store) EnsureConversation(id, title string) (string, error) {
	if id == "" {
		return s.CreateConversation(title)
	}
	var exists int
	err := s.db.QueryRow(`SELECT COUNT(1) FROM conversations WHERE id = ?`, id).Scan(&exists)
	if err != nil {
		return "", err
	}
	if exists > 0 {
		return id, nil
	}
	title = strings.TrimSpace(title)
	if len([]rune(title)) > 50 {
		title = string([]rune(title)[:50])
	}
	_, err = s.db.Exec(`INSERT INTO conversations (id, title) VALUES (?, ?)`, id, title)
	if err != nil {
		return "", err
	}
	return id, nil
}

// AddMessage appends a message to a conversation and updates its updated_at timestamp.
func (s *Store) AddMessage(convID, role, content, provider string) error {
	_, err := s.db.Exec(
		`INSERT INTO messages (conversation_id, role, content, provider) VALUES (?, ?, ?, ?)`,
		convID, role, content, provider,
	)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`UPDATE conversations SET updated_at = ? WHERE id = ?`,
		time.Now().UTC(), convID,
	)
	return err
}

// GetRecentMessages returns up to limit most recent messages in chronological order.
func (s *Store) GetRecentMessages(convID string, limit int) ([]models.Message, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`
		SELECT id, conversation_id, role, content, COALESCE(provider, ''), created_at
		FROM (
			SELECT id, conversation_id, role, content, provider, created_at
			FROM messages
			WHERE conversation_id = ?
			ORDER BY id DESC
			LIMIT ?
		) sub
		ORDER BY id ASC`, convID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []models.Message
	for rows.Next() {
		var m models.Message
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Provider, &m.CreatedAt); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// ListConversations returns conversations ordered by most recently updated.
func (s *Store) ListConversations(limit int) ([]models.Conversation, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`
		SELECT id, COALESCE(title, ''), created_at, updated_at
		FROM conversations
		ORDER BY updated_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Conversation
	for rows.Next() {
		var c models.Conversation
		if err := rows.Scan(&c.ID, &c.Title, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// LatestConversationID returns the most recently updated conversation ID, if any.
func (s *Store) LatestConversationID() (string, error) {
	var id string
	err := s.db.QueryRow(`SELECT id FROM conversations ORDER BY updated_at DESC LIMIT 1`).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, nil
}

// DeleteConversation removes a conversation and its messages.
func (s *Store) DeleteConversation(id string) error {
	_, err := s.db.Exec(`DELETE FROM conversations WHERE id = ?`, id)
	return err
}

// ClearConversations removes all conversations and messages.
func (s *Store) ClearConversations() error {
	_, err := s.db.Exec(`DELETE FROM conversations`)
	return err
}
