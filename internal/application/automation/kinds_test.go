package automation

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSender struct {
	mu    sync.Mutex
	sent  []SendTextData
	idems []string
	err   error
}

func (f *fakeSender) SendText(_ context.Context, sessionID, chat, text, idemKey string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, SendTextData{SessionID: sessionID, Chat: chat, Text: text})
	f.idems = append(f.idems, idemKey)
	return nil
}

func fixedNow() func() time.Time {
	return func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
}

func TestSendTextBuiltin(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())
	sender := &fakeSender{}
	if err := RegisterSendText(s, sender); err != nil {
		t.Fatal(err)
	}

	svc := NewService(s)
	runAt := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	id, err := svc.Schedule(context.Background(), ScheduleInput{
		SessionID: "s1", Chat: "1@s", Text: "hello later", RunAt: runAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	job, _ := store.Get(context.Background(), id)
	if !job.RunAt.Equal(runAt) || job.RunAt.Location() != time.UTC {
		t.Fatalf("run_at = %v, want %v UTC", job.RunAt, runAt)
	}

	// Re-submitting the same message for the same time is idempotent.
	if _, err := svc.Schedule(context.Background(), ScheduleInput{
		SessionID: "s1", Chat: "1@s", Text: "hello later", RunAt: runAt,
	}); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate schedule = %v", err)
	}

	// Force it due, then verify exactly one send with a job-scoped key.
	if err := store.Reschedule(context.Background(), id, time.Now().Add(-time.Second), ""); err != nil {
		t.Fatal(err)
	}
	s.Notify()
	waitState(t, store, id, StateDone)
	if len(sender.sent) != 1 || sender.sent[0].Chat != "1@s" || sender.sent[0].Text != "hello later" {
		t.Fatalf("sent = %+v", sender.sent)
	}
	if sender.idems[0] != "job:"+id {
		t.Fatalf("idempotency key = %q", sender.idems[0])
	}
}

func TestScheduleValidation(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())
	if err := RegisterSendText(s, &fakeSender{}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(s)
	svc.now = fixedNow()
	ctx := context.Background()
	future := svc.now().Add(time.Hour)

	for _, in := range []ScheduleInput{
		{SessionID: "s1", Chat: "1@s", Text: "x"},                                                // no run_at
		{SessionID: "", Chat: "1@s", Text: "x", RunAt: future},                                   // no session
		{SessionID: "s1", Chat: "", Text: "x", RunAt: future},                                    // no chat
		{SessionID: "s1", Chat: "1@s", Text: "  ", RunAt: future},                                // blank text
		{SessionID: "s1", Chat: "1@s", Text: strings.Repeat("x", MaxTextRunes+1), RunAt: future}, // too long
		{SessionID: "s1", Chat: "1@s", Text: "x", RunAt: svc.now().Add(-time.Hour)},              // past
		{SessionID: "s1", Chat: "1@s", Text: "x", RunAt: future, IdempotencyKey: strings.Repeat("k", MaxIdempotencyKey+1)},
	} {
		if _, err := svc.Schedule(ctx, in); err == nil {
			t.Fatalf("input %+v accepted", in)
		}
	}
	if len(store.jobs) != 0 {
		t.Fatalf("invalid schedules persisted %d jobs", len(store.jobs))
	}
}

func TestExecutorRejectsBadPayloadPermanently(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())
	sender := &fakeSender{}
	if err := RegisterSendText(s, sender); err != nil {
		t.Fatal(err)
	}

	// A wrong payload version must fail permanently, not retry.
	id, err := s.Enqueue(context.Background(), Job{
		Kind: KindSendText, PayloadVersion: 99,
		Payload:     []byte(`{"version":99,"data":{"session_id":"s1","chat":"1@s","text":"x"}}`),
		MaxAttempts: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	job := waitState(t, store, id, StateFailed)
	if job.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (permanent)", job.Attempts)
	}
	if len(sender.sent) != 0 {
		t.Fatalf("sent = %v", sender.sent)
	}
}

func TestStatus(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())
	svc := NewService(s)

	job := Job{ID: "j1", Kind: "noop", State: StatePending, RunAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), MaxAttempts: 3}
	if _, err := store.Enqueue(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	status, err := svc.Status(context.Background(), "j1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(status, "pending") || !strings.Contains(status, "0/3") {
		t.Fatalf("status = %q", status)
	}
	if _, err := svc.Status(context.Background(), "missing"); err == nil {
		t.Fatal("missing job had status")
	}
}

func TestParseWhen(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if got, err := ParseWhen("+90m", now); err != nil || !got.Equal(now.Add(90*time.Minute)) {
		t.Fatalf("+90m = %v %v", got, err)
	}
	// An explicit offset is honored and normalized to UTC.
	if got, err := ParseWhen("2026-01-02T12:04:05+08:00", now); err != nil || !got.Equal(now.Add(time.Hour)) || got.Location() != time.UTC {
		t.Fatalf("offset time = %v %v", got, err)
	}
	for _, bad := range []string{"", "+0s", "-1h", "+10000h", "yesterday", "2020-01-01T00:00:00Z"} {
		if _, err := ParseWhen(bad, now); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}
