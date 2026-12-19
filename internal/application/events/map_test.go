package events

import (
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/whatsapp"
)

func TestFromWhatsAppConnection(t *testing.T) {
	ev, ok := FromWhatsApp("s1", whatsapp.Event{
		Type: whatsapp.EventState,
		Status: &whatsapp.Status{
			State: whatsapp.StateConnected, JID: "1555@s.whatsapp.net",
		},
	})
	if !ok {
		t.Fatal("connection event dropped")
	}
	if ev.Kind != event.KindConnection || ev.SessionID != "s1" {
		t.Fatalf("unexpected: %+v", ev)
	}
	if ev.Connection.State != "connected" || ev.Connection.JID != "1555@s.whatsapp.net" {
		t.Fatalf("connection = %+v", ev.Connection)
	}
	if ev.OccurredAt.IsZero() {
		t.Fatal("OccurredAt not set")
	}
}

func TestFromWhatsAppMessage(t *testing.T) {
	ev, ok := FromWhatsApp("s1", whatsapp.Event{
		Type: whatsapp.EventMessage,
		Message: &whatsapp.IncomingMessage{
			ID: "M1", Chat: "c", Sender: "u", IsGroup: true,
			Type: whatsapp.MessageText, Text: "hi", Timestamp: time.Unix(5, 0),
		},
	})
	if !ok || ev.Kind != event.KindMessage {
		t.Fatalf("unexpected: %+v ok=%v", ev, ok)
	}
	m := ev.Message
	if m.ID != "M1" || m.Type != event.MessageText || m.Text != "hi" || !m.IsGroup {
		t.Fatalf("message = %+v", m)
	}
}

func TestFromWhatsAppReceiptAndGroup(t *testing.T) {
	rec, ok := FromWhatsApp("s", whatsapp.Event{
		Type:    whatsapp.EventReceipt,
		Receipt: &whatsapp.Receipt{MessageIDs: []string{"a"}, Type: whatsapp.ReceiptRead},
	})
	if !ok || rec.Receipt.Type != event.ReceiptRead || len(rec.Receipt.MessageIDs) != 1 {
		t.Fatalf("receipt = %+v ok=%v", rec, ok)
	}

	grp, ok := FromWhatsApp("s", whatsapp.Event{
		Type:  whatsapp.EventGroup,
		Group: &whatsapp.GroupEvent{JID: "g", Type: whatsapp.GroupLeave},
	})
	if !ok || grp.Group.Type != event.GroupLeave {
		t.Fatalf("group = %+v ok=%v", grp, ok)
	}
}

func TestFromWhatsAppDropsMalformed(t *testing.T) {
	for _, ev := range []whatsapp.Event{
		{Type: whatsapp.EventState},
		{Type: whatsapp.EventMessage},
		{Type: whatsapp.EventReceipt},
		{Type: whatsapp.EventGroup},
		{Type: "unknown"},
	} {
		if _, ok := FromWhatsApp("s", ev); ok {
			t.Fatalf("malformed event accepted: %+v", ev)
		}
	}
}

func TestDedupeKey(t *testing.T) {
	key := DedupeKey(event.Event{
		Kind: event.KindMessage, SessionID: "s",
		Message: &event.Message{ID: "M1"},
	})
	if key != "s|message|M1" {
		t.Fatalf("key = %q", key)
	}
	if DedupeKey(event.Event{Kind: event.KindConnection}) != "" {
		t.Fatal("connection events must not be deduped")
	}
}
