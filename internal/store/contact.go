package store

import (
	"context"
	"time"
)

type ContactMessage struct {
	ID        int64
	Name      string
	Email     string
	Message   string
	CreatedAt time.Time
}

func (s *Store) CreateContactMessage(ctx context.Context, m ContactMessage) error {
	return s.change(ctx, `INSERT INTO contact_messages (name, email, message) VALUES ($1, $2, $3)`, m.Name, m.Email, m.Message)
}

// ContactMessages are the newest ones, newest first.
func (s *Store) ContactMessages(ctx context.Context, limit int) ([]ContactMessage, error) {
	return many[ContactMessage](ctx, s, `
		SELECT id, name, email, message, created_at FROM contact_messages ORDER BY id DESC LIMIT $1`, limit)
}

func (s *Store) DeleteContactMessage(ctx context.Context, id int64) error {
	return s.change(ctx, `DELETE FROM contact_messages WHERE id = $1`, id)
}
