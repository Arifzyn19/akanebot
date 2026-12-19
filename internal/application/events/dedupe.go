package events

import (
	"sync"
	"time"
)

// Deduper remembers recently seen keys with a TTL and a hard size bound.
// It is used to drop redelivered inbound messages.
type Deduper struct {
	mu    sync.Mutex
	ttl   time.Duration
	max   int
	seen  map[string]time.Time
	order []string
	now   func() time.Time
}

func NewDeduper(max int, ttl time.Duration) *Deduper {
	if max <= 0 {
		max = 1024
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &Deduper{ttl: ttl, max: max, seen: make(map[string]time.Time), now: time.Now}
}

// Seen records key and reports whether it was already present (and unexpired).
func (d *Deduper) Seen(key string) bool {
	if key == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	now := d.now()
	if at, ok := d.seen[key]; ok && now.Sub(at) < d.ttl {
		return true
	}
	d.seen[key] = now
	d.order = append(d.order, key)
	d.evictLocked()
	return false
}

// Len returns the number of tracked keys.
func (d *Deduper) Len() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.seen)
}

// evictLocked enforces the hard cap by dropping the oldest keys, regardless of
// TTL: memory boundedness wins over keeping a key a little longer.
func (d *Deduper) evictLocked() {
	for len(d.seen) > d.max && len(d.order) > 0 {
		oldest := d.order[0]
		d.order = d.order[1:]
		delete(d.seen, oldest)
	}
	// Drop stale queue references for already-evicted keys.
	if len(d.order) > 2*d.max {
		d.order = d.order[len(d.order)-d.max:]
	}
}
