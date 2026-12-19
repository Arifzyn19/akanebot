package sessions

import (
	"time"

	"github.com/akane-bot/akane/internal/whatsapp"
)

// Options tunes manager behavior. Zero values are replaced by defaults.
type Options struct {
	Backoff BackoffConfig
	// EventBuffer is the per-subscriber channel capacity.
	EventBuffer int
}

// DefaultOptions is the conservative policy: few retries, exponential backoff.
func DefaultOptions() Options {
	return Options{
		Backoff: BackoffConfig{
			Base:        time.Second,
			Max:         time.Minute,
			MaxAttempts: 10,
			Jitter:      0.2,
		},
		EventBuffer: 16,
	}
}

func (o Options) withDefaults() Options {
	d := DefaultOptions()
	if o.Backoff.Base <= 0 {
		o.Backoff = d.Backoff
	}
	if o.EventBuffer <= 0 {
		o.EventBuffer = d.EventBuffer
	}
	return o
}

// Info is the API-safe view of a session. It never contains QR payloads,
// device keys or other secret material.
type Info struct {
	ID        string
	DeviceJID string
	State     whatsapp.State
	Since     time.Time
	Reason    string
}

// RoutedEvent tags an adapter event with the session it came from.
type RoutedEvent struct {
	SessionID string
	Event     whatsapp.Event
}
