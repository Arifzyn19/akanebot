package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/akane-bot/akane/internal/application/audit"
)

// AuditStore persists audit entries. The table is append-only; retention is a
// separate, explicit delete so an audit trail is never silently truncated.
type AuditStore struct {
	pool *pgxpool.Pool
}

func NewAuditStore(pool *pgxpool.Pool) *AuditStore { return &AuditStore{pool: pool} }

// Record inserts one entry. occurred_at is UTC.
func (s *AuditStore) Record(ctx context.Context, e audit.Entry) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO audit_logs (actor, action, resource, outcome, detail, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		e.Actor, string(e.Action), e.Resource, e.Outcome, e.Detail, e.At.UTC())
	if err != nil {
		return fmt.Errorf("record audit: %w", err)
	}
	return nil
}

// PurgeBefore deletes entries older than cutoff (retention). It returns the
// number removed so the caller can log it.
func (s *AuditStore) PurgeBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM audit_logs WHERE occurred_at < $1`, cutoff.UTC())
	if err != nil {
		return 0, fmt.Errorf("purge audit: %w", err)
	}
	return tag.RowsAffected(), nil
}

// Count returns the total number of entries (diagnostics/tests).
func (s *AuditStore) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count audit: %w", err)
	}
	return n, nil
}
