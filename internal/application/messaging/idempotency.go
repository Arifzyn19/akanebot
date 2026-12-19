package messaging

import (
	"context"
	"sync"
	"time"
)

// idempotency collapses duplicate requests by key: the first caller runs the
// send, concurrent and later callers reuse its result until TTL expiry.
type idempotency struct {
	mu      sync.Mutex
	ttl     time.Duration
	max     int
	entries map[string]*idemEntry
	order   []string
	now     func() time.Time
}

type idemEntry struct {
	done chan struct{}
	res  Result
	err  error

	at      time.Time
	settled bool
}

func newIdempotency(max int, ttl time.Duration) *idempotency {
	return &idempotency{
		ttl:     ttl,
		max:     max,
		entries: make(map[string]*idemEntry),
		now:     time.Now,
	}
}

func (c *idempotency) do(ctx context.Context, key string, fn func(context.Context) (Result, error)) (Result, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok {
		if !e.settled || c.now().Sub(e.at) < c.ttl {
			c.mu.Unlock()
			select {
			case <-e.done:
				return e.res, e.err
			case <-ctx.Done():
				return Result{}, ctx.Err()
			}
		}
		delete(c.entries, key)
	}

	e := &idemEntry{done: make(chan struct{})}
	c.entries[key] = e
	c.order = append(c.order, key)
	c.evictLocked()
	c.mu.Unlock()

	e.res, e.err = fn(ctx)

	c.mu.Lock()
	e.at = c.now()
	e.settled = true
	close(e.done)
	c.mu.Unlock()
	return e.res, e.err
}

func (c *idempotency) evictLocked() {
	for len(c.entries) > c.max && len(c.order) > 0 {
		key := c.order[0]
		c.order = c.order[1:]
		e, ok := c.entries[key]
		if !ok {
			continue
		}
		// Never evict an in-flight entry: it would break waiter dedupe.
		if !e.settled {
			c.order = append(c.order, key)
			// Rotate past in-flight entries; bounded by live entries.
			if len(c.order) > 2*c.max {
				c.order = c.order[len(c.order)-c.max:]
			}
			return
		}
		delete(c.entries, key)
	}
}

func (c *idempotency) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
