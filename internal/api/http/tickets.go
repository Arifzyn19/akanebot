package httpapi

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
)

// Ticket errors.
var (
	ErrTicketTopics  = errors.New("topics must be a non-empty allow-listed subset")
	ErrTicketInvalid = errors.New("ticket is invalid or expired")
)

// Mint issues a one-time ticket for the requested topics. The caller must
// already hold events:read. Expired tickets are swept lazily so the map cannot
// grow without bound.
func (t *Tickets) Mint(topics []string) (Ticket, error) {
	if len(topics) == 0 || len(topics) > 8 {
		return Ticket{}, ErrTicketTopics
	}
	seen := map[string]bool{}
	for _, topic := range topics {
		if !validTopic(topic) || seen[topic] {
			return Ticket{}, ErrTicketTopics
		}
		seen[topic] = true
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return Ticket{}, errors.New("ticket: no randomness available")
	}
	value := base64.RawURLEncoding.EncodeToString(buf)

	t.lock.Lock()
	defer t.lock.Unlock()
	t.sweepLocked()
	expires := t.now().Add(t.ttl)
	t.entries[value] = ticketEntry{topics: append([]string(nil), topics...), expiresAt: expires}
	return Ticket{Value: value, ExpiresAt: expires, Topics: topics}, nil
}

// Redeem consumes a ticket exactly once. Expired or unknown tickets fail
// identically.
func (t *Tickets) Redeem(value string) (Ticket, error) {
	t.lock.Lock()
	defer t.lock.Unlock()
	entry, ok := t.entries[value]
	if !ok {
		return Ticket{}, ErrTicketInvalid
	}
	delete(t.entries, value)
	if !t.now().Before(entry.expiresAt) {
		return Ticket{}, ErrTicketInvalid
	}
	return Ticket{Value: value, ExpiresAt: entry.expiresAt, Topics: entry.topics}, nil
}

// Sweep removes expired tickets.
func (t *Tickets) Sweep() {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.sweepLocked()
}

func (t *Tickets) sweepLocked() {
	now := t.now()
	for k, v := range t.entries {
		if !now.Before(v.expiresAt) {
			delete(t.entries, k)
		}
	}
}
