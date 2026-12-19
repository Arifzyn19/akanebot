package events

import (
	"time"

	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/whatsapp"
)

// FromWhatsApp maps one adapter event to a domain event.
// The bool is false for events with no domain representation.
func FromWhatsApp(sessionID string, ev whatsapp.Event) (event.Event, bool) {
	out := event.Event{SessionID: sessionID, OccurredAt: ev.OccurredAt}
	if out.OccurredAt.IsZero() {
		out.OccurredAt = time.Now()
	}

	switch ev.Type {
	case whatsapp.EventState:
		if ev.Status == nil {
			return event.Event{}, false
		}
		out.Kind = event.KindConnection
		out.Connection = &event.Connection{
			State:  string(ev.Status.State),
			JID:    ev.Status.JID,
			Reason: ev.Status.Reason,
		}
	case whatsapp.EventMessage:
		if ev.Message == nil {
			return event.Event{}, false
		}
		out.Kind = event.KindMessage
		out.Message = &event.Message{
			ID:        ev.Message.ID,
			Chat:      ev.Message.Chat,
			Sender:    ev.Message.Sender,
			IsGroup:   ev.Message.IsGroup,
			IsFromMe:  ev.Message.IsFromMe,
			Timestamp: ev.Message.Timestamp,
			Type:      messageType(ev.Message.Type),
			Text:      ev.Message.Text,
			QuotedID:  quotedID(ev.Message.Quoted),
		}
	case whatsapp.EventReceipt:
		if ev.Receipt == nil {
			return event.Event{}, false
		}
		out.Kind = event.KindReceipt
		out.Receipt = &event.Receipt{
			MessageIDs: append([]string(nil), ev.Receipt.MessageIDs...),
			Chat:       ev.Receipt.Chat,
			Sender:     ev.Receipt.Sender,
			Timestamp:  ev.Receipt.Timestamp,
			Type:       receiptType(ev.Receipt.Type),
		}
	case whatsapp.EventGroup:
		if ev.Group == nil {
			return event.Event{}, false
		}
		out.Kind = event.KindGroup
		out.Group = &event.Group{
			JID:          ev.Group.JID,
			Type:         groupType(ev.Group.Type),
			Sender:       ev.Group.Sender,
			Participants: append([]string(nil), ev.Group.Participants...),
			Timestamp:    ev.Group.Timestamp,
		}
	default:
		return event.Event{}, false
	}
	return out, true
}

func messageType(t whatsapp.MessageType) event.MessageType {
	switch t {
	case whatsapp.MessageText:
		return event.MessageText
	default:
		return event.MessageOther
	}
}

func receiptType(t whatsapp.ReceiptType) event.ReceiptType {
	switch t {
	case whatsapp.ReceiptDelivered:
		return event.ReceiptDelivered
	case whatsapp.ReceiptRead:
		return event.ReceiptRead
	case whatsapp.ReceiptPlayed:
		return event.ReceiptPlayed
	case whatsapp.ReceiptError:
		return event.ReceiptError
	default:
		return event.ReceiptOther
	}
}

func groupType(t whatsapp.GroupType) event.GroupType {
	switch t {
	case whatsapp.GroupJoin:
		return event.GroupJoin
	case whatsapp.GroupLeave:
		return event.GroupLeave
	default:
		return event.GroupUpdate
	}
}

// DedupeKey identifies a redeliverable event. Empty means "do not dedupe".
func DedupeKey(ev event.Event) string {
	if ev.Kind == event.KindMessage && ev.Message != nil && ev.Message.ID != "" {
		return ev.SessionID + "|message|" + ev.Message.ID
	}
	return ""
}

// quotedID flattens the optional quote for the domain event.
func quotedID(q *whatsapp.Quote) string {
	if q == nil {
		return ""
	}
	return q.ID
}
