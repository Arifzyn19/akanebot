package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/akane-bot/akane/internal/application/automation"
)

// JobStore is the durable automation job store. Claims use
// FOR UPDATE SKIP LOCKED so several workers never take the same job.
type JobStore struct {
	pool *pgxpool.Pool
}

func NewJobStore(pool *pgxpool.Pool) *JobStore { return &JobStore{pool: pool} }

// jobColumns lists the job shape; prefix qualifies it for queries with joins.
func jobColumns(prefix string) string {
	return prefix + `id, ` + prefix + `kind, ` + prefix + `payload_version, ` + prefix + `payload,
	` + prefix + `state, ` + prefix + `attempts, ` + prefix + `max_attempts, ` + prefix + `run_at,
	coalesce(` + prefix + `idempotency_key, ''), coalesce(` + prefix + `session_id, ''),
	coalesce(` + prefix + `last_error, ''), ` + prefix + `created_at, ` + prefix + `updated_at,
	coalesce(` + prefix + `finished_at, 'epoch'::timestamptz)`
}

func scanJob(row pgx.Row) (automation.Job, error) {
	var job automation.Job
	var payload []byte
	err := row.Scan(&job.ID, &job.Kind, &job.PayloadVersion, &payload, &job.State,
		&job.Attempts, &job.MaxAttempts, &job.RunAt, &job.IdempotencyKey, &job.SessionID,
		&job.LastError, &job.CreatedAt, &job.UpdatedAt, &job.FinishedAt)
	if err != nil {
		return automation.Job{}, err
	}
	job.Payload = payload
	if job.FinishedAt.Equal(time.Unix(0, 0).UTC()) {
		job.FinishedAt = time.Time{}
	}
	return job, nil
}

func (s *JobStore) Enqueue(ctx context.Context, job automation.Job) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO jobs (id, kind, payload_version, payload, state, attempts, max_attempts,
			run_at, idempotency_key, session_id)
		VALUES ($1, $2, $3, $4, $5, 0, $6, $7, $8, $9)
		ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL AND state IN ('pending', 'running')
		DO NOTHING
		RETURNING id`,
		job.ID, job.Kind, job.PayloadVersion, []byte(job.Payload), automation.StatePending,
		job.MaxAttempts, job.RunAt.UTC(), nullString(job.IdempotencyKey), nullString(job.SessionID)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Conflict: return the live job's ID with a classified error.
		err := s.pool.QueryRow(ctx, `
			SELECT id FROM jobs
			WHERE idempotency_key = $1 AND state IN ('pending', 'running')`,
			job.IdempotencyKey).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("resolve duplicate job: %w", err)
		}
		return id, automation.ErrDuplicate
	}
	if err != nil {
		return "", fmt.Errorf("enqueue job: %w", err)
	}
	return id, nil
}

func (s *JobStore) Claim(ctx context.Context, _ string, now time.Time) (automation.Job, bool, error) {
	row := s.pool.QueryRow(ctx, `
		WITH next AS (
			SELECT id FROM jobs
			WHERE state = 'pending' AND run_at <= $1
			ORDER BY run_at
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE jobs SET state = 'running', attempts = attempts + 1, updated_at = $1
		FROM next WHERE jobs.id = next.id
		RETURNING `+jobColumns("jobs."), now.UTC())
	job, err := scanJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return automation.Job{}, false, nil
	}
	if err != nil {
		return automation.Job{}, false, fmt.Errorf("claim job: %w", err)
	}
	return job, true, nil
}

func (s *JobStore) Complete(ctx context.Context, id string, state automation.State, lastError string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs SET state = $2, last_error = NULLIF($3, ''), updated_at = $4, finished_at = $4
		WHERE id = $1 AND state = 'running'`, id, state, lastError, at.UTC())
	if err != nil {
		return fmt.Errorf("complete job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("complete job %s: %w", id, automation.ErrNotFound)
	}
	return nil
}

func (s *JobStore) Reschedule(ctx context.Context, id string, runAt time.Time, lastError string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs SET state = 'pending', run_at = $2, last_error = NULLIF($3, ''), updated_at = now()
		WHERE id = $1 AND state IN ('running', 'pending')`, id, runAt.UTC(), lastError)
	if err != nil {
		return fmt.Errorf("reschedule job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("reschedule job %s: %w", id, automation.ErrNotFound)
	}
	return nil
}

func (s *JobStore) Get(ctx context.Context, id string) (automation.Job, error) {
	job, err := scanJob(s.pool.QueryRow(ctx, `SELECT `+jobColumns("")+` FROM jobs WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return automation.Job{}, automation.ErrNotFound
	}
	if err != nil {
		return automation.Job{}, fmt.Errorf("get job: %w", err)
	}
	return job, nil
}

func (s *JobStore) List(ctx context.Context, state automation.State, limit int) ([]automation.Job, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	query := `SELECT ` + jobColumns("") + ` FROM jobs`
	args := []any{}
	if state != "" {
		query += ` WHERE state = $1`
		args = append(args, state)
	}
	query += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT %d`, limit)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	var out []automation.Job
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scan job: %w", err)
		}
		out = append(out, job)
	}
	return out, rows.Err()
}

func (s *JobStore) Cancel(ctx context.Context, id string, at time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs SET state = 'canceled', updated_at = $2, finished_at = $2
		WHERE id = $1 AND state IN ('pending', 'running')`, id, at.UTC())
	if err != nil {
		return false, fmt.Errorf("cancel job: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// RecoverRunners returns jobs left 'running' by a crashed process to pending.
func (s *JobStore) RecoverRunners(ctx context.Context, at time.Time) (int, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs SET state = 'pending', run_at = $1, last_error = 'recovered after restart', updated_at = $1
		WHERE state = 'running'`, at.UTC())
	if err != nil {
		return 0, fmt.Errorf("recover jobs: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

var _ automation.Store = (*JobStore)(nil)
