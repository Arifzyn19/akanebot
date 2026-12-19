// Package eventshub fans domain events out to WebSocket subscribers with
// bounded queues and a slow-client policy (ADR 0004). It never blocks the
// dispatcher.
package eventshub

import (
	"sync"
)

// Topic is an allow-listed event category a client may subscribe to.
type Topic string

const (
	TopicMessage    Topic = "message"
	TopicReceipt    Topic = "receipt"
	TopicGroup      Topic = "group"
	TopicConnection Topic = "connection"
)

// AllTopics is the closed subscription set.
var AllTopics = []Topic{TopicMessage, TopicReceipt, TopicGroup, TopicConnection}

func ValidTopic(t Topic) bool {
	for _, known := range AllTopics {
		if t == known {
			return true
		}
	}
	return false
}

// Envelope is the wire shape sent to clients.
type Envelope struct {
	ID         string `json:"id"`
	Type       Topic  `json:"type"`
	SessionID  string `json:"session_id"`
	OccurredAt string `json:"occurred_at"`
	Data       any    `json:"data"`
	Version    string `json:"version"`
}

// Config bounds one subscriber.
type Config struct {
	Queue    int
	MaxTopic int
	// MaxDrops before the subscriber is disconnected.
	MaxDrops int
}

func (c Config) withDefaults() Config {
	if c.Queue <= 0 {
		c.Queue = 64
	}
	if c.MaxTopic <= 0 {
		c.MaxTopic = len(AllTopics)
	}
	if c.MaxDrops <= 0 {
		c.MaxDrops = 20
	}
	return c
}

// Subscription is one client's bounded queue.
type Subscription struct {
	topics map[Topic]bool
	ch     chan Envelope
	hub    *Hub

	dropped int // owned by Publish under hub lock
	closed  bool
}

// Events is the receive side; it closes when the subscription ends.
func (s *Subscription) Events() <-chan Envelope { return s.ch }

// Topics returns the subscribed set.
func (s *Subscription) Topics() []Topic {
	out := make([]Topic, 0, len(s.topics))
	for t := range s.topics {
		out = append(out, t)
	}
	return out
}

// Hub tracks subscriptions. Publish is safe from the dispatcher goroutine and
// never blocks on a slow client.
type Hub struct {
	cfg Config

	mu     sync.Mutex
	subs   map[*Subscription]struct{}
	closed bool
}

func New(cfg Config) *Hub {
	return &Hub{cfg: cfg.withDefaults(), subs: map[*Subscription]struct{}{}}
}

// Subscribe registers a client. Topics must be an allow-listed, non-empty
// subset within MaxTopic.
func (h *Hub) Subscribe(topics []Topic) (*Subscription, error) {
	if len(topics) == 0 {
		return nil, ErrNoTopics
	}
	if len(topics) > h.cfg.MaxTopic {
		return nil, ErrTooManyTopics
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, ErrClosed
	}
	sub := &Subscription{topics: make(map[Topic]bool, len(topics)), ch: make(chan Envelope, h.cfg.Queue), hub: h}
	for _, t := range topics {
		if !ValidTopic(t) {
			return nil, ErrUnknownTopic
		}
		if sub.topics[t] {
			return nil, ErrDuplicateTopic
		}
		sub.topics[t] = true
	}
	h.subs[sub] = struct{}{}
	return sub, nil
}

// Unsubscribe removes the subscription and closes its channel exactly once.
func (h *Hub) Unsubscribe(s *Subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeLocked(s)
}

func (h *Hub) removeLocked(s *Subscription) {
	if s.closed {
		return
	}
	s.closed = true
	delete(h.subs, s)
	close(s.ch)
}

// Publish drops an envelope into each interested queue. Full or slow clients
// lose the event; after MaxDrops the subscription is closed.
func (h *Hub) Publish(env Envelope) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !s.topics[env.Type] {
			continue
		}
		select {
		case s.ch <- env:
			s.dropped = 0
		default:
			s.dropped++
			if s.dropped >= h.cfg.MaxDrops {
				h.removeLocked(s)
			}
		}
	}
}

// Count returns the live subscriber count.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Close ends every subscription; used at shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		h.removeLocked(s)
	}
}
