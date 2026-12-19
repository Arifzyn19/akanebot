package commands

import (
	"sync"
	"time"
)

// cooldown tracks the last accepted invocation per key with a hard size cap.
type cooldown struct {
	mu      sync.Mutex
	max     int
	entries map[string]time.Time
	order   []string
	now     func() time.Time
}

func newCooldown(max int) *cooldown {
	if max <= 0 {
		max = 4096
	}
	return &cooldown{max: max, entries: make(map[string]time.Time), now: time.Now}
}

// Allow reports whether key may run now, and records the attempt when it may.
func (c *cooldown) Allow(key string, d time.Duration) (bool, time.Duration) {
	if d <= 0 {
		return true, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	if at, ok := c.entries[key]; ok {
		if wait := d - now.Sub(at); wait > 0 {
			return false, wait
		}
	}
	c.entries[key] = now
	c.order = append(c.order, key)
	c.evictLocked()
	return true, 0
}

func (c *cooldown) evictLocked() {
	for len(c.entries) > c.max && len(c.order) > 0 {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, oldest)
	}
	if len(c.order) > 2*c.max {
		c.order = c.order[len(c.order)-c.max:]
	}
}

func (c *cooldown) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
