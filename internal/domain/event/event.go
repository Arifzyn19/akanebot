// Package event defines transport-neutral domain events.
//
// These DTOs are the only event shapes application code should depend on;
// the whatsapp adapter maps its own types into them.
package event

import "time"

// Kind identifies which payload is set.
type Kind string

const (
	KindMessage    Kind = "message"
	KindReceipt    Kind = "receipt"
	KindGroup      Kind = "group"
	KindConnection Kind = "connection"
)

// Event is one normalized occurrence for one session.
type Event struct {
	Kind       Kind
	SessionID  string
	OccurredAt time.Time

	Message    *Message
	Receipt    *Receipt
	Group      *Group
	Connection *Connection
}

// MessageType limits what content is carried.
type MessageType string

const (
	MessageText     MessageType = "text"
	MessageImage    MessageType = "image"
	MessageVideo    MessageType = "video"
	MessageAudio    MessageType = "audio"
	MessageDocument MessageType = "document"
	MessageOther    MessageType = "other"
)

// Message is an inbound message summary; media bytes are never included.
type Message struct {
	ID        string
	Chat      string
	Sender    string
	IsGroup   bool
	IsFromMe  bool
	Timestamp time.Time
	Type      MessageType
	Text      string
	// QuotedID is the message this one replies to, if any.
	QuotedID string
}

// ReceiptType mirrors delivery states without leaking library enums.
type ReceiptType string

const (
	ReceiptDelivered ReceiptType = "delivered"
	ReceiptRead      ReceiptType = "read"
	ReceiptPlayed    ReceiptType = "played"
	ReceiptError     ReceiptType = "error"
	ReceiptOther     ReceiptType = "other"
)

// Receipt acknowledges messages previously sent or received.
type Receipt struct {
	MessageIDs []string
	Chat       string
	Sender     string
	Timestamp  time.Time
	Type       ReceiptType
}

// GroupType classifies membership and metadata changes.
type GroupType string

const (
	GroupJoin   GroupType = "join"
	GroupLeave  GroupType = "leave"
	GroupUpdate GroupType = "update"
)

// Group is a membership or metadata change for a group chat.
// Participants are the members who joined or left (empty for metadata edits).
type Group struct {
	JID          string
	Type         GroupType
	Sender       string
	Participants []string
	Timestamp    time.Time
}

// Connection reports session state changes.
type Connection struct {
	State  string
	JID    string
	Reason string
}
