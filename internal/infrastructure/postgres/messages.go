package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MessageMetadata is the only message information allowed to be persisted.
// Bodies, media and keys are intentionally absent.
type MessageMetadata struct {
	SessionID   string
	MessageID   string
	Direction   string // inbound | outbound
	ChatJID     string
	SenderJID   string
	MessageType string
	OccurredAt  time.Time
}

// MessageRecorder stores metadata; disabled by default in configuration.
type MessageRecorder struct {
	pool *pgxpool.Pool
}

func NewMessageRecorder(pool *pgxpool.Pool) *MessageRecorder {
	return &MessageRecorder{pool: pool}
}

// Record is idempotent per (session, direction, message ID).
func (r *MessageRecorder) Record(ctx context.Context, md MessageMetadata) error {
	if md.Direction != "inbound" && md.Direction != "outbound" {
		return fmt.Errorf("invalid direction %q", md.Direction)
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO message_metadata
			(session_id, message_id, direction, chat_jid, sender_jid, message_type, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (session_id, direction, message_id) DO NOTHING`,
		md.SessionID, md.MessageID, md.Direction, md.ChatJID, md.SenderJID, md.MessageType, md.OccurredAt)
	if err != nil {
		return fmt.Errorf("record message metadata: %w", err)
	}
	return nil
}
