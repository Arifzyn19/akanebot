package whatsapp

import (
	"context"
	"errors"
	"net"
	"time"
)

// State is the transport-neutral connection state.
type State string

const (
	StateDisconnected State = "disconnected"
	StateConnecting   State = "connecting"
	StatePairing      State = "pairing"
	StateConnected    State = "connected"
	StateLoggedOut    State = "logged_out"
)

// Status is the current lifecycle snapshot. JID is empty until paired.
type Status struct {
	State  State
	JID    string
	Since  time.Time
	Reason string // failure classification, never raw library errors
}

// EventType labels normalized events.
type EventType string

const (
	EventState   EventType = "state"
	EventMessage EventType = "message"
)

// Event is the normalized output consumed by application code.
type Event struct {
	Type       EventType
	OccurredAt time.Time
	Status     *Status
	Message    *IncomingMessage
}

// MessageType limits what content leaves the adapter.
type MessageType string

const (
	MessageText  MessageType = "text"
	MessageOther MessageType = "other"
)

// IncomingMessage is a text/other message summary without media payloads.
type IncomingMessage struct {
	ID        string
	Chat      string
	Sender    string
	IsGroup   bool
	IsFromMe  bool
	Timestamp time.Time
	Type      MessageType
	Text      string
}

// PairingUpdate carries a QR code only to the authorized local flow.
// Code must never be logged or persisted.
type PairingUpdate struct {
	Code string
	Done bool
	Err  error
}

// Client is one WhatsApp device session. Implementations are safe for concurrent status reads.
type Client interface {
	// Connect blocks until connected or failed. Unpaired devices enter pairing first.
	Connect(ctx context.Context) error
	Disconnect()
	Close()
	Status() Status
	JID() string
	Events() <-chan Event
	// Pairing delivers QR updates during pairing; the channel closes when pairing ends.
	Pairing() <-chan PairingUpdate
}

// Failure classifies connect errors. Only FailureTransient is safe to retry automatically.
type Failure string

const (
	FailureNone      Failure = ""
	FailureTransient Failure = "transient"
	FailurePermanent Failure = "permanent"
)

// Classify is deliberately conservative: unknown errors are permanent.
func Classify(err error) Failure {
	if err == nil {
		return FailureNone
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return FailureTransient
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return FailureTransient
	}
	return FailurePermanent
}

// SafeReason maps an error to a log/API-safe classification string.
func SafeReason(err error) string {
	if err == nil {
		return ""
	}
	switch Classify(err) {
	case FailureTransient:
		return "transient connection failure"
	default:
		return "connection failed"
	}
}
