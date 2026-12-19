package automation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Config tunes the worker pool.
type Config struct {
	// Workers is the global concurrency bound.
	Workers int
	// PerSession caps concurrent jobs for one session.
	PerSession int
	// PollInterval bounds scheduler latency for future jobs.
	PollInterval time.Duration
	// RetryBase and RetryMax bound exponential backoff.
	RetryBase time.Duration
	RetryMax  time.Duration
	// JobTimeout bounds one execution.
	JobTimeout time.Duration
	// SessionRate is sustained jobs per second per session; SessionBurst is
	// the token bucket size. A job's session is its SessionID (or "global").
	SessionRate  float64
	SessionBurst int

	sleep func(ctx context.Context, d time.Duration) error
	now   func() time.Time
}

func DefaultConfig() Config {
	return Config{
		Workers:      4,
		PerSession:   1,
		PollInterval: time.Second,
		RetryBase:    2 * time.Second,
		RetryMax:     5 * time.Minute,
		JobTimeout:   30 * time.Second,
		SessionRate:  2,
		SessionBurst: 4,
		sleep:        sleepCtx,
		now:          time.Now,
	}
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if c.Workers <= 0 {
		c.Workers = d.Workers
	}
	if c.PerSession <= 0 {
		c.PerSession = d.PerSession
	}
	if c.PollInterval <= 0 {
		c.PollInterval = d.PollInterval
	}
	if c.RetryBase <= 0 {
		c.RetryBase = d.RetryBase
	}
	if c.RetryMax <= 0 {
		c.RetryMax = d.RetryMax
	}
	if c.JobTimeout <= 0 {
		c.JobTimeout = d.JobTimeout
	}
	if c.SessionRate <= 0 {
		c.SessionRate = d.SessionRate
	}
	if c.SessionBurst <= 0 {
		c.SessionBurst = d.SessionBurst
	}
	if c.sleep == nil {
		c.sleep = sleepCtx
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stats is a snapshot of worker counters.
type Stats struct {
	Running   int
	Processed uint64
	Succeeded uint64
	Failed    uint64
	Retried   uint64
	Canceled  uint64
}

// Scheduler owns the durable job lifecycle: a bounded worker pool claims due
// jobs from the Store, enforces per-session concurrency and rate limits,
// classifies failures, retries with backoff and recovers orphaned runs.
type Scheduler struct {
	store     Store
	cfg       Config
	log       *slog.Logger
	executors map[string]Executor

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	wake   chan struct{}
	closed bool

	mu          sync.Mutex
	err         error
	running     int
	limits      map[string]*sessionLimit
	inflight    map[string]context.CancelFunc
	stopLinking func() bool

	processed atomicCounter
	succeeded atomicCounter
	failed    atomicCounter
	retried   atomicCounter
	canceled  atomicCounter
}

type sessionLimit struct {
	limiter *rate.Limiter
	sem     chan struct{}
}

// New builds a scheduler; Start begins workers.
func New(store Store, cfg Config, log *slog.Logger) *Scheduler {
	if log == nil {
		log = slog.Default()
	}
	cfg = cfg.withDefaults()
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		store:     store,
		cfg:       cfg,
		log:       log,
		executors: map[string]Executor{},
		ctx:       ctx,
		cancel:    cancel,
		wake:      make(chan struct{}, 1),
		limits:    map[string]*sessionLimit{},
		inflight:  map[string]context.CancelFunc{},
	}
}

// Register binds a job kind to an executor. Registering twice is an error.
func (s *Scheduler) Register(kind string, exec Executor) error {
	if kind == "" || exec == nil {
		return errors.New("automation: kind and executor are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.executors[kind]; exists {
		return fmt.Errorf("automation: kind %q already registered", kind)
	}
	s.executors[kind] = exec
	return nil
}

// Kinds returns the registered kinds, sorted.
func (s *Scheduler) Kinds() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.executors))
	for k := range s.executors {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Scheduler) executor(kind string) (Executor, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	exec, ok := s.executors[kind]
	return exec, ok
}

// Enqueue validates the kind is registered and stores the job. The returned ID
// is the existing job's ID when the idempotency key is already live.
func (s *Scheduler) Enqueue(ctx context.Context, job Job) (string, error) {
	if _, ok := s.executor(job.Kind); !ok {
		return "", ErrUnknownKind
	}
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = 3
	}
	if job.RunAt.IsZero() {
		job.RunAt = s.cfg.now()
	}
	job.RunAt = job.RunAt.UTC()
	job.State = StatePending
	if job.ID == "" {
		job.ID = newJobID()
	}
	id, err := s.store.Enqueue(ctx, job)
	// A duplicate idempotency key returns the existing job's ID with
	// ErrDuplicate; callers decide whether that is an error.
	if err != nil && !errors.Is(err, ErrDuplicate) {
		return "", err
	}
	s.Notify()
	return id, err
}

// Notify wakes the worker loop; used when new or due jobs may exist.
func (s *Scheduler) Notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Start recovers orphaned runs and launches the worker pool.
func (s *Scheduler) Start(ctx context.Context) error {
	n, err := s.store.RecoverRunners(ctx, s.cfg.now().UTC())
	if err != nil {
		return fmt.Errorf("automation: recover runners: %w", err)
	}
	if n > 0 {
		s.log.Warn("requeued jobs left running by a previous process", "count", n)
	}
	// Workers stop when either the caller's context or Shutdown's cancel
	// fires; context.AfterFunc links the two without leaking a goroutine.
	workerCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	s.mu.Lock()
	s.stopLinking = stop
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		<-workerCtx.Done()
	}()
	for i := 0; i < s.cfg.Workers; i++ {
		s.wg.Add(1)
		go s.worker(workerCtx, fmt.Sprintf("w%d", i))
	}
	return nil
}

// Shutdown stops claiming, cancels in-flight jobs and waits for workers.
func (s *Scheduler) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	s.cancel()
	s.mu.Lock()
	if s.stopLinking != nil {
		s.stopLinking()
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Err returns the first fatal worker error (store failures).
func (s *Scheduler) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func (s *Scheduler) setErr(err error) {
	s.mu.Lock()
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
	s.cancel()
}

// Stats snapshots counters.
func (s *Scheduler) Stats() Stats {
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	return Stats{
		Running:   running,
		Processed: s.processed.load(),
		Succeeded: s.succeeded.load(),
		Failed:    s.failed.load(),
		Retried:   s.retried.load(),
		Canceled:  s.canceled.load(),
	}
}

func (s *Scheduler) worker(ctx context.Context, name string) {
	defer s.wg.Done()
	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
		for {
			if ctx.Err() != nil {
				return
			}
			job, ok, err := s.store.Claim(ctx, name, s.cfg.now().UTC())
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				s.log.Error("job claim failed", "worker", name, "error", err)
				s.setErr(err)
				return
			}
			if !ok {
				break
			}
			s.run(ctx, job)
		}
	}
}

// run executes one claimed job under per-session limits, then records the
// outcome. A retryable failure is rescheduled with exponential backoff; an
// exhausted job is failed for inspection.
func (s *Scheduler) run(parent context.Context, job Job) {
	limit := s.sessionLimit(job.SessionID)
	if err := limit.limiter.Wait(parent); err != nil {
		// Shutting down: put the job back untouched.
		_ = s.store.Reschedule(context.Background(), job.ID, s.cfg.now().UTC(), "interrupted")
		return
	}
	select {
	case limit.sem <- struct{}{}:
	case <-parent.Done():
		_ = s.store.Reschedule(context.Background(), job.ID, s.cfg.now().UTC(), "interrupted")
		return
	}
	defer func() { <-limit.sem }()

	ctx, cancel := context.WithTimeout(parent, s.cfg.JobTimeout)
	s.mu.Lock()
	s.running++
	s.inflight[job.ID] = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.running--
		delete(s.inflight, job.ID)
		s.mu.Unlock()
	}()

	exec, ok := s.executor(job.Kind)
	if !ok {
		// The kind vanished (registration is static, so this is a bug or a
		// downgrade): fail permanently, do not retry forever.
		s.finish(job, StateFailed, "unknown job kind", nil)
		return
	}

	s.processed.inc()
	err := safeExec(ctx, exec, job)
	if err == nil {
		s.succeeded.inc()
		s.finish(job, StateDone, "", nil)
		return
	}
	if parent.Err() != nil {
		// Shutdown/cancel: leave the job pending for the next process.
		_ = s.store.Reschedule(context.Background(), job.ID, s.cfg.now().UTC(), "interrupted")
		return
	}

	// Claim already counted this attempt.
	attempts := job.Attempts
	if !retryable(err) {
		s.failed.inc()
		s.finish(job, StateFailed, err.Error(), nil)
		return
	}
	if attempts >= job.MaxAttempts {
		s.failed.inc()
		s.finish(job, StateFailed, fmt.Sprintf("retries exhausted: %v", err), nil)
		return
	}

	delay := backoffDelay(s.cfg.RetryBase, s.cfg.RetryMax, attempts)
	s.retried.inc()
	if rerr := s.store.Reschedule(context.Background(), job.ID, s.cfg.now().UTC().Add(delay), err.Error()); rerr != nil {
		s.log.Error("job reschedule failed", "job", job.ID, "error", rerr)
		s.setErr(rerr)
	}
	s.Notify()
	s.log.Warn("job failed; retrying", "job", job.ID, "kind", job.Kind, "attempt", attempts, "delay", delay)
}

// finish records a terminal state; a store failure is fatal for the worker.
func (s *Scheduler) finish(job Job, state State, lastError string, _ error) {
	if err := s.store.Complete(context.Background(), job.ID, state, lastError, s.cfg.now().UTC()); err != nil {
		s.log.Error("job completion failed", "job", job.ID, "error", err)
		s.setErr(err)
	}
}

// safeExec contains executor panics: a bad job must not kill the worker.
func safeExec(ctx context.Context, exec Executor, job Job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = Permanent(fmt.Errorf("executor panic: %v", r))
		}
	}()
	return exec(ctx, job)
}

// Cancel stops a pending or running job.
func (s *Scheduler) Cancel(ctx context.Context, id string) (bool, error) {
	s.mu.Lock()
	cancel := s.inflight[id]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	ok, err := s.store.Cancel(ctx, id, s.cfg.now().UTC())
	if ok {
		s.canceled.inc()
	}
	return ok, err
}

// Get returns one job.
func (s *Scheduler) Get(ctx context.Context, id string) (Job, error) { return s.store.Get(ctx, id) }

// List returns jobs in a state (empty = all), newest first.
func (s *Scheduler) List(ctx context.Context, state State, limit int) ([]Job, error) {
	if state != "" && state != StatePending && state != StateRunning && state != StateDone &&
		state != StateFailed && state != StateCanceled {
		return nil, fmt.Errorf("unknown job state %q", state)
	}
	return s.store.List(ctx, state, limit)
}

// sessionLimit returns the per-session token bucket and semaphore.
func (s *Scheduler) sessionLimit(session string) *sessionLimit {
	if session == "" {
		session = "global"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	limit, ok := s.limits[session]
	if !ok {
		limit = &sessionLimit{
			limiter: rate.NewLimiter(rate.Limit(s.cfg.SessionRate), s.cfg.SessionBurst),
			sem:     make(chan struct{}, s.cfg.PerSession),
		}
		s.limits[session] = limit
	}
	return limit
}

// newJobID is a random 128-bit hex ID; collisions are effectively impossible
// and the primary key would reject one anyway.
func newJobID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("automation: crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b)
}

// backoffDelay is exponential with a cap: base * 2^(attempt-1).
func backoffDelay(base, max time.Duration, attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := base
	for i := 1; i < attempt; i++ {
		d *= 2
		if d >= max {
			return max
		}
	}
	if d > max {
		d = max
	}
	return d
}

// atomicCounter is a tiny wrapper so Stats reads stay consistent.
type atomicCounter struct {
	mu sync.Mutex
	n  uint64
}

func (c *atomicCounter) inc() {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
}

func (c *atomicCounter) load() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}
