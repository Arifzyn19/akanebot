package automation

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// testConfig is fast and deterministic: no real sleeping, short poll.
func testConfig() Config {
	cfg := DefaultConfig()
	cfg.Workers = 2
	cfg.PollInterval = 5 * time.Millisecond
	cfg.RetryBase = 5 * time.Millisecond
	cfg.RetryMax = 20 * time.Millisecond
	cfg.JobTimeout = time.Second
	cfg.SessionRate = 1000
	cfg.SessionBurst = 1000
	cfg.sleep = func(ctx context.Context, d time.Duration) error {
		select {
		case <-time.After(d):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return cfg
}

func startScheduler(t *testing.T, store Store, cfg Config) *Scheduler {
	t.Helper()
	s := New(store, cfg, testLog())
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	return s
}

func waitState(t *testing.T, store Store, id string, want State) Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job, err := store.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if job.State == want {
			return job
		}
		time.Sleep(2 * time.Millisecond)
	}
	job, _ := store.Get(context.Background(), id)
	t.Fatalf("job %s state = %s, want %s", id, job.State, want)
	return Job{}
}

func TestDuplicateEnqueue(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())

	var runs atomic.Int32
	if err := s.Register("noop", func(context.Context, Job) error {
		runs.Add(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	job := Job{Kind: "noop", PayloadVersion: 1, Payload: []byte(`{}`), IdempotencyKey: "once"}
	first, err := s.Enqueue(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Enqueue(context.Background(), job)
	if !errors.Is(err, ErrDuplicate) {
		t.Fatalf("second enqueue = %v, want ErrDuplicate", err)
	}
	if second != first {
		t.Fatalf("duplicate returned %q, want existing %q", second, first)
	}

	waitState(t, store, first, StateDone)
	if got := runs.Load(); got != 1 {
		t.Fatalf("executor ran %d times, want 1", got)
	}

	// The key is free again once the job is terminal.
	if _, err := s.Enqueue(context.Background(), job); err != nil {
		t.Fatalf("enqueue after completion = %v", err)
	}
}

func TestUnknownKindRejected(t *testing.T) {
	s := New(NewMemStore(), testConfig(), testLog())
	if _, err := s.Enqueue(context.Background(), Job{Kind: "nope"}); !errors.Is(err, ErrUnknownKind) {
		t.Fatalf("enqueue = %v, want ErrUnknownKind", err)
	}
	if err := s.Register("x", nil); err == nil {
		t.Fatal("nil executor accepted")
	}
	exec := func(context.Context, Job) error { return nil }
	if err := s.Register("x", exec); err != nil {
		t.Fatal(err)
	}
	if err := s.Register("x", exec); err == nil {
		t.Fatal("duplicate registration accepted")
	}
}

func TestRetryThenSuccess(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())

	var attempts atomic.Int32
	if err := s.Register("flaky", func(context.Context, Job) error {
		if attempts.Add(1) < 3 {
			return Transient(errors.New("upstream busy"))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	id, err := s.Enqueue(context.Background(), Job{Kind: "flaky", MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	job := waitState(t, store, id, StateDone)
	if job.Attempts != 3 {
		t.Fatalf("attempts = %d, want 3", job.Attempts)
	}
}

func TestRetryExhaustion(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())

	if err := s.Register("always", func(context.Context, Job) error {
		return Transient(errors.New("down"))
	}); err != nil {
		t.Fatal(err)
	}

	id, err := s.Enqueue(context.Background(), Job{Kind: "always", MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	job := waitState(t, store, id, StateFailed)
	if job.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", job.Attempts)
	}
	if job.LastError == "" {
		t.Fatal("failed job has no error for inspection")
	}
}

func TestPermanentFailureNoRetry(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())

	var runs atomic.Int32
	if err := s.Register("bad", func(context.Context, Job) error {
		runs.Add(1)
		return Permanent(errors.New("invalid payload"))
	}); err != nil {
		t.Fatal(err)
	}
	id, err := s.Enqueue(context.Background(), Job{Kind: "bad", MaxAttempts: 5})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, store, id, StateFailed)
	if got := runs.Load(); got != 1 {
		t.Fatalf("runs = %d, want 1 (permanent errors are not retried)", got)
	}
}

func TestPanicContained(t *testing.T) {
	store := NewMemStore()
	s := startScheduler(t, store, testConfig())

	if err := s.Register("boom", func(context.Context, Job) error { panic("kaboom") }); err != nil {
		t.Fatal(err)
	}
	id, err := s.Enqueue(context.Background(), Job{Kind: "boom", MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, store, id, StateFailed)
}

func TestCancelPendingAndRunning(t *testing.T) {
	store := NewMemStore()
	cfg := testConfig()
	cfg.Workers = 1
	s := startScheduler(t, store, cfg)

	release := make(chan struct{})
	started := make(chan struct{}, 2)
	if err := s.Register("block", func(ctx context.Context, _ Job) error {
		started <- struct{}{}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}); err != nil {
		t.Fatal(err)
	}

	runningID, err := s.Enqueue(context.Background(), Job{Kind: "block"})
	if err != nil {
		t.Fatal(err)
	}
	<-started

	pendingID, err := s.Enqueue(context.Background(), Job{Kind: "block", RunAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := s.Cancel(context.Background(), pendingID); err != nil || !ok {
		t.Fatalf("cancel pending = %t %v", ok, err)
	}
	if ok, err := s.Cancel(context.Background(), runningID); err != nil || !ok {
		t.Fatalf("cancel running = %t %v", ok, err)
	}
	waitState(t, store, runningID, StateCanceled)

	// Canceling a terminal job is a no-op, not an error.
	if ok, err := s.Cancel(context.Background(), runningID); err != nil || ok {
		t.Fatalf("cancel terminal = %t %v", ok, err)
	}
	close(release)
}

func TestShutdownRequeuesInflight(t *testing.T) {
	store := NewMemStore()
	cfg := testConfig()
	cfg.Workers = 1
	s := New(store, cfg, testLog())
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	if err := s.Register("block", func(ctx context.Context, _ Job) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	id, err := s.Enqueue(context.Background(), Job{Kind: "block"})
	if err != nil {
		t.Fatal(err)
	}
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := store.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if job.State != StatePending {
		t.Fatalf("state after shutdown = %s, want pending (not lost)", job.State)
	}
}

func TestCrashRecovery(t *testing.T) {
	store := NewMemStore()
	ctx := context.Background()
	// Simulate a process that died while running a job.
	if _, err := store.Enqueue(ctx, Job{ID: "orphan", Kind: "noop", State: StatePending, RunAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Claim(ctx, "dead", time.Now()); err != nil || !ok {
		t.Fatalf("claim = %t %v", ok, err)
	}

	s := startScheduler(t, store, testConfig())
	var ran atomic.Bool
	if err := s.Register("noop", func(context.Context, Job) error { ran.Store(true); return nil }); err != nil {
		t.Fatal(err)
	}
	s.Notify()
	waitState(t, store, "orphan", StateDone)
	if !ran.Load() {
		t.Fatal("recovered job did not run")
	}
	if job, _ := store.Get(ctx, "orphan"); job.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2 (claimed twice)", job.Attempts)
	}
}

func TestPerSessionConcurrency(t *testing.T) {
	store := NewMemStore()
	cfg := testConfig()
	cfg.Workers = 4
	cfg.PerSession = 1
	s := startScheduler(t, store, cfg)

	var (
		current atomic.Int32
		peak    atomic.Int32
	)
	release := make(chan struct{})
	if err := s.Register("track", func(context.Context, Job) error {
		n := current.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		<-release
		current.Add(-1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 4)
	for i := range ids {
		id, err := s.Enqueue(context.Background(), Job{Kind: "track", SessionID: "s1"})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	time.Sleep(50 * time.Millisecond)
	if got := peak.Load(); got > 1 {
		t.Fatalf("peak concurrency for one session = %d, want 1", got)
	}
	close(release)
	for _, id := range ids {
		waitState(t, store, id, StateDone)
	}
}

func TestPayloadVersioning(t *testing.T) {
	type data struct {
		Chat string `json:"chat"`
		Text string `json:"text"`
	}
	raw, err := EncodePayload(2, data{Chat: "1@s", Text: "hi"})
	if err != nil {
		t.Fatal(err)
	}

	var got data
	if err := ValidatePayload(raw, 2, &got); err != nil {
		t.Fatal(err)
	}
	if got.Chat != "1@s" || got.Text != "hi" {
		t.Fatalf("decoded = %+v", got)
	}

	if err := ValidatePayload(raw, 1, &got); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("wrong version = %v", err)
	}
	if err := ValidatePayload([]byte(`not-json`), 2, &got); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("bad json = %v", err)
	}
	if err := ValidatePayload([]byte(`{"version":2,"data":{"chat":"1@s","text":"hi","extra":1}}`), 2, &got); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("unknown field = %v", err)
	}
	if err := ValidatePayload([]byte(`{"version":2}`), 2, &got); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("missing data = %v", err)
	}
}

func TestListValidation(t *testing.T) {
	s := New(NewMemStore(), testConfig(), testLog())
	if _, err := s.List(context.Background(), "bogus", 10); err == nil {
		t.Fatal("unknown state accepted")
	}
	jobs, err := s.List(context.Background(), "", 10)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("list = %v %v", jobs, err)
	}
}

func TestBackoffDelay(t *testing.T) {
	base, max := time.Second, 10*time.Second
	for _, tc := range []struct {
		attempt int
		want    time.Duration
	}{
		{1, time.Second}, {2, 2 * time.Second}, {3, 4 * time.Second},
		{4, 8 * time.Second}, {5, 10 * time.Second}, {10, 10 * time.Second},
	} {
		if got := backoffDelay(base, max, tc.attempt); got != tc.want {
			t.Fatalf("attempt %d = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestRateLimitPerSession(t *testing.T) {
	store := NewMemStore()
	cfg := testConfig()
	cfg.Workers = 4
	cfg.PerSession = 4
	cfg.SessionRate = 1 // one job per second sustained, burst 1
	cfg.SessionBurst = 1
	cfg.sleep = func(ctx context.Context, d time.Duration) error {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s := startScheduler(t, store, cfg)

	var starts []time.Time
	var mu sync.Mutex
	if err := s.Register("tick", func(context.Context, Job) error {
		mu.Lock()
		starts = append(starts, time.Now())
		mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 3)
	for i := range ids {
		id, err := s.Enqueue(context.Background(), Job{Kind: "tick", SessionID: "s1"})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	for _, id := range ids {
		waitState(t, store, id, StateDone)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(starts) != 3 {
		t.Fatalf("starts = %d", len(starts))
	}
	// With rate 1/s burst 1, the third start cannot happen before ~2s. The
	// second must be at least ~0.9s after the first (allow scheduling slack).
	if gap := starts[1].Sub(starts[0]); gap < 900*time.Millisecond {
		t.Fatalf("second start after %v, want >= ~1s (rate limited)", gap)
	}
}
