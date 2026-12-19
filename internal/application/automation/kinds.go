package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Job kinds. Each kind owns a payload version; changing a payload's shape
// requires a new version and a migration path, never silent reuse.
const (
	KindSendText = "send_text"

	// sendTextVersion is the current send_text payload version.
	sendTextVersion = 1

	// MaxTextRunes mirrors the messaging/API text limit.
	MaxTextRunes = 4096

	// MaxIdempotencyKey bounds caller-supplied keys.
	MaxIdempotencyKey = 128
)

// SendTextData is the validated send_text payload. It stores what to send,
// which is already operator-authored; it never stores delivered content.
type SendTextData struct {
	SessionID string `json:"session_id"`
	Chat      string `json:"chat"`
	Text      string `json:"text"`
}

// Sender sends one text message. cmd/server adapts messaging.Service; the
// interface stays local so automation does not depend on the messaging package
// (which would create an import cycle through the WhatsApp store).
type Sender interface {
	SendText(ctx context.Context, sessionID, chat, text, idemKey string) error
}

// ValidateSendText checks a send_text payload before it is enqueued and again
// before it runs (the store is not trusted).
func ValidateSendText(data SendTextData) error {
	if strings.TrimSpace(data.SessionID) == "" {
		return errors.New("session_id is required")
	}
	if strings.TrimSpace(data.Chat) == "" {
		return errors.New("chat is required")
	}
	if strings.TrimSpace(data.Text) == "" {
		return errors.New("text is required")
	}
	if utf8.RuneCountInString(data.Text) > MaxTextRunes {
		return fmt.Errorf("text exceeds %d characters", MaxTextRunes)
	}
	return nil
}

// RegisterSendText binds the send_text kind to sender.
func RegisterSendText(s *Scheduler, sender Sender) error {
	if sender == nil {
		return errors.New("automation: nil sender")
	}
	return s.Register(KindSendText, func(ctx context.Context, job Job) error {
		var data SendTextData
		if err := ValidatePayload(job.Payload, sendTextVersion, &data); err != nil {
			return Permanent(err)
		}
		if err := ValidateSendText(data); err != nil {
			return Permanent(err)
		}
		// The job ID makes replays after a lost response idempotent within the
		// messaging service's idempotency window.
		if err := sender.SendText(ctx, data.SessionID, data.Chat, data.Text, "job:"+job.ID); err != nil {
			// Messaging already retried; the durable job adds bounded attempts.
			return Transient(err)
		}
		return nil
	})
}

// ScheduleInput is a validated scheduling request from a command or the API.
type ScheduleInput struct {
	SessionID      string
	Chat           string
	Text           string
	RunAt          time.Time
	IdempotencyKey string
	MaxAttempts    int
}

// Service is the application-layer facade used by commands and the API. It
// validates payloads, builds jobs and delegates to the scheduler.
type Service struct {
	sched *Scheduler
	now   func() time.Time
}

func NewService(sched *Scheduler) *Service {
	return &Service{sched: sched, now: time.Now}
}

// Schedule validates input and enqueues a send_text job. Duplicate live
// idempotency keys return the existing job ID with ErrDuplicate.
func (s *Service) Schedule(ctx context.Context, in ScheduleInput) (string, error) {
	runAt := in.RunAt
	if runAt.IsZero() {
		return "", errors.New("run_at is required")
	}
	runAt = runAt.UTC()
	// A minute of clock skew keeps "run now" requests usable across hosts
	// without letting callers backdate work.
	if runAt.Before(s.now().UTC().Add(-time.Minute)) {
		return "", errors.New("run_at must be in the future")
	}
	if len(in.IdempotencyKey) > MaxIdempotencyKey {
		return "", fmt.Errorf("idempotency key exceeds %d bytes", MaxIdempotencyKey)
	}

	data := SendTextData{SessionID: in.SessionID, Chat: in.Chat, Text: in.Text}
	if err := ValidateSendText(data); err != nil {
		return "", err
	}
	payload, err := EncodePayload(sendTextVersion, data)
	if err != nil {
		return "", err
	}
	key := in.IdempotencyKey
	if key == "" {
		// Derived keys make an accidental double-submit of the same message at
		// the same time idempotent without caller effort.
		key = fmt.Sprintf("auto:%s:%s:%d", in.SessionID, shortHash(in.Text), runAt.Unix())
	}
	attempts := in.MaxAttempts
	if attempts <= 0 {
		attempts = 3
	}
	return s.sched.Enqueue(ctx, Job{
		Kind: KindSendText, PayloadVersion: sendTextVersion, Payload: payload,
		RunAt: runAt, SessionID: in.SessionID, MaxAttempts: attempts, IdempotencyKey: key,
	})
}

// Cancel cancels a job.
func (s *Service) Cancel(ctx context.Context, id string) (bool, error) {
	return s.sched.Cancel(ctx, id)
}

// Get returns one job.
func (s *Service) Get(ctx context.Context, id string) (Job, error) { return s.sched.Get(ctx, id) }

// List returns jobs in a state (empty = all).
func (s *Service) List(ctx context.Context, state State, limit int) ([]Job, error) {
	return s.sched.List(ctx, state, limit)
}

// Status renders one job for a chat reply.
func (s *Service) Status(ctx context.Context, id string) (string, error) {
	job, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}
	out := fmt.Sprintf("job %s: %s (attempt %d/%d)", job.ID, job.State, job.Attempts, job.MaxAttempts)
	if !job.RunAt.IsZero() {
		out += " at " + job.RunAt.UTC().Format(time.RFC3339)
	}
	if job.LastError != "" {
		out += "\nlast error: " + job.LastError
	}
	return out, nil
}

// ParseWhen accepts RFC3339 or a "+duration" offset; results are UTC. This is
// the documented timezone behavior: input offsets are honored, storage is UTC,
// and bare times are never guessed in a local zone.
func ParseWhen(value string, now time.Time) (time.Time, error) {
	if strings.HasPrefix(value, "+") {
		d, err := time.ParseDuration(value[1:])
		if err != nil || d <= 0 {
			return time.Time{}, errors.New("invalid duration")
		}
		if d > 365*24*time.Hour {
			return time.Time{}, errors.New("duration must be at most one year")
		}
		return now.UTC().Add(d), nil
	}
	ts, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, errors.New("time must be RFC3339 (e.g. 2026-01-02T15:04:05Z) or +duration")
	}
	if !ts.After(now) {
		return time.Time{}, errors.New("time must be in the future")
	}
	return ts.UTC(), nil
}

// shortHash is a stable, non-cryptographic key fragment for idempotency keys.
func shortHash(s string) string {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return fmt.Sprintf("%08x", h)
}
