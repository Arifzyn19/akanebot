// Package automation implements durable, idempotent jobs with bounded
// workers, retry classification and per-session limits (Phase 09).
//
// Jobs are stored in PostgreSQL (UTC timestamps) and survive restarts. A job
// kind is a validated, versioned payload handled by a registered executor.
// There is no shell, eval or bulk-messaging primitive: the only built-in kinds
// send one operator-authored message or run one registered command.
package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// State is a job's lifecycle position.
type State string

const (
	StatePending  State = "pending"
	StateRunning  State = "running"
	StateDone     State = "done"
	StateFailed   State = "failed"
	StateCanceled State = "canceled"
)

// Terminal reports whether no further transition can happen.
func (s State) Terminal() bool {
	return s == StateDone || s == StateFailed || s == StateCanceled
}

var (
	ErrNotFound       = errors.New("job not found")
	ErrDuplicate      = errors.New("duplicate idempotency key")
	ErrInvalidPayload = errors.New("invalid job payload")
	ErrUnknownKind    = errors.New("unknown job kind")
	ErrCanceled       = errors.New("job canceled")
	ErrClosed         = errors.New("automation closed")
	ErrNotDue         = errors.New("job not due")
)

// Job is one durable unit of work.
type Job struct {
	ID             string
	Kind           string
	PayloadVersion int
	Payload        json.RawMessage
	State          State
	Attempts       int
	MaxAttempts    int
	RunAt          time.Time
	IdempotencyKey string
	SessionID      string
	LastError      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	FinishedAt     time.Time
}

// Executor runs one job payload. It must be safe to cancel via ctx and must
// return a classified error (see Transient/Permanent) so retries are bounded
// and only retried when appropriate.
type Executor func(ctx context.Context, job Job) error

// TransientError marks a failure worth retrying.
type TransientError struct{ Err error }

func (e TransientError) Error() string { return e.Err.Error() }
func (e TransientError) Unwrap() error { return e.Err }

// PermanentError marks a failure that must not be retried.
type PermanentError struct{ Err error }

func (e PermanentError) Error() string { return e.Err.Error() }
func (e PermanentError) Unwrap() error { return e.Err }

// Transient wraps err as retryable.
func Transient(err error) error { return TransientError{Err: err} }

// Permanent wraps err as non-retryable.
func Permanent(err error) error { return PermanentError{Err: err} }

// retryable classifies: wrapped errors decide; context cancellation is
// permanent (the job is being stopped, not failing); anything else is assumed
// transient so a flaky dependency gets bounded retries, never infinite ones.
func retryable(err error) bool {
	var perm PermanentError
	if errors.As(err, &perm) {
		return false
	}
	var tr TransientError
	if errors.As(err, &tr) {
		return true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return true
}

// Store is the persistence boundary. Implementations must be safe for use by
// several workers; timestamps are UTC.
type Store interface {
	// Enqueue inserts a job. A live (pending/running) job with the same
	// idempotency key returns ErrDuplicate and the existing job ID.
	Enqueue(ctx context.Context, job Job) (string, error)
	// Claim atomically takes the next due pending job for one worker. ok is
	// false when nothing is due.
	Claim(ctx context.Context, worker string, now time.Time) (Job, bool, error)
	// Complete sets a terminal state.
	Complete(ctx context.Context, id string, state State, lastError string, at time.Time) error
	// Reschedule returns a claimed job to pending at runAt with one more attempt.
	Reschedule(ctx context.Context, id string, runAt time.Time, lastError string) error
	// Get returns one job.
	Get(ctx context.Context, id string) (Job, error)
	// List returns jobs filtered by state (empty = all), newest first.
	List(ctx context.Context, state State, limit int) ([]Job, error)
	// Cancel marks a pending/running job canceled. Reports false when the job
	// is already terminal.
	Cancel(ctx context.Context, id string, at time.Time) (bool, error)
	// RecoverRunners resets jobs left running by a crashed process.
	RecoverRunners(ctx context.Context, at time.Time) (int, error)
}

// Payload is a self-describing, versioned job body.
type Payload struct {
	Version int             `json:"version"`
	Data    json.RawMessage `json:"data"`
}

// ValidatePayload checks a payload envelope against a kind's expected version
// and decodes the data into dst.
func ValidatePayload(raw json.RawMessage, wantVersion int, dst any) error {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if p.Version != wantVersion {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalidPayload, p.Version)
	}
	if len(p.Data) == 0 {
		return fmt.Errorf("%w: missing data", ErrInvalidPayload)
	}
	if dst == nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(p.Data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	return nil
}

// EncodePayload builds a versioned envelope.
func EncodePayload(version int, data any) (json.RawMessage, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Payload{Version: version, Data: raw})
}
