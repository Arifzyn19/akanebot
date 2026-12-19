package automation

import (
	"context"
	"sort"
	"sync"
	"time"
)

// MemStore is an in-memory Store for tests and single-process deployments
// without persistence needs. It is safe for concurrent use.
type MemStore struct {
	mu      sync.Mutex
	jobs    map[string]Job
	seq     int
	enqueue int
	claim   int
}

func NewMemStore() *MemStore { return &MemStore{jobs: map[string]Job{}} }

func (m *MemStore) Enqueue(_ context.Context, job Job) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if job.IdempotencyKey != "" {
		for _, existing := range m.jobs {
			if existing.IdempotencyKey == job.IdempotencyKey && !existing.State.Terminal() {
				return existing.ID, ErrDuplicate
			}
		}
	}
	m.seq++
	m.enqueue++
	if job.ID == "" {
		job.ID = "job-" + itoa(m.seq)
	}
	job.CreatedAt = job.RunAt
	job.UpdatedAt = job.RunAt
	m.jobs[job.ID] = job
	return job.ID, nil
}

func (m *MemStore) Claim(_ context.Context, _ string, now time.Time) (Job, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.claim++
	var best *Job
	for id, job := range m.jobs {
		if job.State != StatePending || job.RunAt.After(now) {
			continue
		}
		candidate := job
		if best == nil || candidate.RunAt.Before(best.RunAt) || (candidate.RunAt.Equal(best.RunAt) && id < best.ID) {
			best = &candidate
		}
	}
	if best == nil {
		return Job{}, false, nil
	}
	job := *best
	job.State = StateRunning
	job.Attempts++
	job.UpdatedAt = now
	m.jobs[job.ID] = job
	return job, true, nil
}

func (m *MemStore) Complete(_ context.Context, id string, state State, lastError string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	job.State = state
	job.LastError = lastError
	job.UpdatedAt = at
	job.FinishedAt = at
	m.jobs[id] = job
	return nil
}

func (m *MemStore) Reschedule(_ context.Context, id string, runAt time.Time, lastError string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return ErrNotFound
	}
	job.State = StatePending
	job.RunAt = runAt
	job.LastError = lastError
	job.UpdatedAt = runAt
	m.jobs[id] = job
	return nil
}

func (m *MemStore) Get(_ context.Context, id string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	return job, nil
}

func (m *MemStore) List(_ context.Context, state State, limit int) ([]Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Job, 0, len(m.jobs))
	for _, job := range m.jobs {
		if state == "" || job.State == state {
			out = append(out, job)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemStore) Cancel(_ context.Context, id string, at time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return false, ErrNotFound
	}
	if job.State.Terminal() {
		return false, nil
	}
	job.State = StateCanceled
	job.UpdatedAt = at
	job.FinishedAt = at
	m.jobs[id] = job
	return true, nil
}

// RecoverRunners returns jobs stuck in running (crash) to pending.
func (m *MemStore) RecoverRunners(_ context.Context, at time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, job := range m.jobs {
		if job.State != StateRunning {
			continue
		}
		job.State = StatePending
		job.RunAt = at
		job.LastError = "recovered after restart"
		job.UpdatedAt = at
		m.jobs[id] = job
		n++
	}
	return n, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
