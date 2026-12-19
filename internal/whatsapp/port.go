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
	EventReceipt EventType = "receipt"
	EventGroup   EventType = "group"
)

// Event is the normalized output consumed by application code.
type Event struct {
	Type       EventType
	OccurredAt time.Time
	Status     *Status
	Message    *IncomingMessage
	Receipt    *Receipt
	Group      *GroupEvent
}

// ReceiptType is a transport-neutral acknowledgment state.
type ReceiptType string

const (
	ReceiptDelivered ReceiptType = "delivered"
	ReceiptRead      ReceiptType = "read"
	ReceiptPlayed    ReceiptType = "played"
	ReceiptError     ReceiptType = "error"
	ReceiptOther     ReceiptType = "other"
)

// Receipt acknowledges one or more messages.
type Receipt struct {
	MessageIDs []string
	Chat       string
	Sender     string
	Timestamp  time.Time
	Type       ReceiptType
}

// GroupType classifies group activity.
type GroupType string

const (
	GroupJoin   GroupType = "join"
	GroupLeave  GroupType = "leave"
	GroupUpdate GroupType = "update"
)

// GroupEvent is a membership or metadata change.
type GroupEvent struct {
	JID          string
	Type         GroupType
	Sender       string
	Participants []string
	Timestamp    time.Time
}

// MediaKind is the outbound attachment category.
type MediaKind string

const (
	MediaImage    MediaKind = "image"
	MediaVideo    MediaKind = "video"
	MediaAudio    MediaKind = "audio"
	MediaDocument MediaKind = "document"
)

// Media is an outbound attachment. Validation (MIME, size) happens in the
// messaging service, not here.
type Media struct {
	Kind     MediaKind
	Data     []byte
	MIME     string
	FileName string
	Caption  string
}

// SendResult identifies an accepted outbound message.
type SendResult struct {
	ID        string
	Timestamp time.Time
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
	// Quoted is the message this one replies to, when present.
	Quoted *Quote
}

// PairingUpdate carries a QR code only to the authorized local flow.
// Code must never be logged or persisted.
type PairingUpdate struct {
	Code string
	Done bool
	Err  error
}

// Client is one WhatsApp device session. Implementations are safe for concurrent
// status reads and sends.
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
	// PairPhone requests an 8-digit pairing code for a phone number instead of
	// a QR scan. It must be called while Connect is running on an unpaired
	// client; the code is a credential and must not be logged.
	PairPhone(ctx context.Context, phone string) (string, error)

	// SendText sends a plain text message to chat (a canonical JID).
	SendText(ctx context.Context, chat, text string) (SendResult, error)
	// SendMedia uploads and sends one attachment.
	SendMedia(ctx context.Context, chat string, media Media) (SendResult, error)
}

// Quote identifies the message a reply quotes. Chat is the chat the original
// was sent in; Sender is its author (needed for group context).
type Quote struct {
	ID     string
	Chat   string
	Sender string
}

// QuotedSender is an optional Client capability: send text as a reply that
// quotes another message. Not every transport supports quoting, so callers
// type-assert instead of requiring it in Client.
type QuotedSender interface {
	SendTextQuoted(ctx context.Context, chat, text string, quote Quote) (SendResult, error)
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
