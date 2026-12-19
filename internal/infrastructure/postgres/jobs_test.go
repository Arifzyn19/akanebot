package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/application/automation"
)

func newJobStore(t *testing.T) *JobStore {
	t.Helper()
	dsn := testDSN(t)
	ctx := context.Background()
	exec(t, dsn, `DROP SCHEMA IF EXISTS akane CASCADE`)
	if _, err := Migrate(ctx, dsn, "akane"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	searchDSN, err := WithSearchPath(dsn, "akane")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, searchDSN, 4, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return NewJobStore(pool)
}

func testJob(id string) automation.Job {
	return automation.Job{
		ID:             id,
		Kind:           "send_text",
		PayloadVersion: 1,
		Payload:        []byte(`{"version":1,"data":{"chat":"1@s","text":"hi"}}`),
		MaxAttempts:    3,
		RunAt:          time.Now().UTC().Add(-time.Second),
		SessionID:      "s1",
	}
}

func TestJobStoreLifecycle(t *testing.T) {
	store := newJobStore(t)
	ctx := context.Background()

	id, err := store.Enqueue(ctx, testJob("j1"))
	if err != nil || id != "j1" {
		t.Fatalf("enqueue = %q %v", id, err)
	}

	job, ok, err := store.Claim(ctx, "w0", time.Now().UTC())
	if err != nil || !ok {
		t.Fatalf("claim = %t %v", ok, err)
	}
	if job.ID != "j1" || job.State != automation.StateRunning || job.Attempts != 1 {
		t.Fatalf("claimed = %+v", job)
	}
	if job.SessionID != "s1" || string(job.Payload) == "" {
		t.Fatalf("payload fields lost: %+v", job)
	}

	// Nothing else is due.
	if _, ok, err := store.Claim(ctx, "w1", time.Now().UTC()); err != nil || ok {
		t.Fatalf("second claim = %t %v", ok, err)
	}

	if err := store.Complete(ctx, "j1", automation.StateDone, "", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	done, err := store.Get(ctx, "j1")
	if err != nil || done.State != automation.StateDone || done.FinishedAt.IsZero() {
		t.Fatalf("get = %+v %v", done, err)
	}
	if _, err := store.Get(ctx, "missing"); !errors.Is(err, automation.ErrNotFound) {
		t.Fatalf("missing = %v", err)
	}
}

func TestJobStoreRescheduleAndRetry(t *testing.T) {
	store := newJobStore(t)
	ctx := context.Background()
	if _, err := store.Enqueue(ctx, testJob("j1")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Claim(ctx, "w0", time.Now().UTC()); err != nil || !ok {
		t.Fatalf("claim = %t %v", ok, err)
	}
	if err := store.Reschedule(ctx, "j1", time.Now().UTC().Add(-time.Millisecond), "transient"); err != nil {
		t.Fatal(err)
	}
	job, ok, err := store.Claim(ctx, "w0", time.Now().UTC())
	if err != nil || !ok || job.Attempts != 2 {
		t.Fatalf("reclaim = %+v %t %v", job, ok, err)
	}
	if job.LastError != "transient" {
		t.Fatalf("last_error = %q", job.LastError)
	}
}

func TestJobStoreIdempotency(t *testing.T) {
	store := newJobStore(t)
	ctx := context.Background()

	first := testJob("j1")
	first.IdempotencyKey = "api:send:42"
	if _, err := store.Enqueue(ctx, first); err != nil {
		t.Fatal(err)
	}

	second := testJob("j2")
	second.IdempotencyKey = "api:send:42"
	id, err := store.Enqueue(ctx, second)
	if !errors.Is(err, automation.ErrDuplicate) {
		t.Fatalf("duplicate = %v, want ErrDuplicate", err)
	}
	if id != "j1" {
		t.Fatalf("duplicate id = %q, want j1", id)
	}

	// Finishing the first frees the key.
	if _, ok, err := store.Claim(ctx, "w0", time.Now().UTC()); err != nil || !ok {
		t.Fatalf("claim = %t %v", ok, err)
	}
	if err := store.Complete(ctx, "j1", automation.StateDone, "", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if id, err := store.Enqueue(ctx, second); err != nil || id != "j2" {
		t.Fatalf("enqueue after completion = %q %v", id, err)
	}
}

func TestJobStoreConcurrentClaim(t *testing.T) {
	store := newJobStore(t)
	ctx := context.Background()
	for _, id := range []string{"j1", "j2", "j3"} {
		if _, err := store.Enqueue(ctx, testJob(id)); err != nil {
			t.Fatal(err)
		}
	}

	type result struct {
		id string
		ok bool
	}
	results := make(chan result, 6)
	for i := 0; i < 6; i++ { // more claimers than jobs
		go func() {
			job, ok, err := store.Claim(ctx, "w", time.Now().UTC())
			if err != nil {
				results <- result{id: "err:" + err.Error()}
				return
			}
			results <- result{id: job.ID, ok: ok}
		}()
	}
	seen := map[string]bool{}
	for i := 0; i < 6; i++ {
		res := <-results
		if !res.ok {
			continue
		}
		if seen[res.id] {
			t.Fatalf("job %s claimed twice", res.id)
		}
		seen[res.id] = true
	}
	if len(seen) != 3 {
		t.Fatalf("claimed %d distinct jobs, want 3", len(seen))
	}
}

func TestJobStoreCancelAndRecovery(t *testing.T) {
	store := newJobStore(t)
	ctx := context.Background()

	if _, err := store.Enqueue(ctx, testJob("j1")); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.Cancel(ctx, "j1", time.Now().UTC()); err != nil || !ok {
		t.Fatalf("cancel = %t %v", ok, err)
	}
	if ok, err := store.Cancel(ctx, "j1", time.Now().UTC()); err != nil || ok {
		t.Fatalf("second cancel = %t %v", ok, err)
	}

	// A job stuck in running (crashed process) is recovered.
	if _, err := store.Enqueue(ctx, testJob("j2")); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Claim(ctx, "w0", time.Now().UTC()); err != nil || !ok {
		t.Fatalf("claim = %t %v", ok, err)
	}
	n, err := store.RecoverRunners(ctx, time.Now().UTC())
	if err != nil || n != 1 {
		t.Fatalf("recover = %d %v", n, err)
	}
	job, err := store.Get(ctx, "j2")
	if err != nil || job.State != automation.StatePending {
		t.Fatalf("recovered = %+v %v", job, err)
	}

	list, err := store.List(ctx, automation.StateCanceled, 10)
	if err != nil || len(list) != 1 || list[0].ID != "j1" {
		t.Fatalf("list canceled = %v %v", list, err)
	}
}
