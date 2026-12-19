package groups

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/whatsapp"
)

type recorder struct {
	mu    sync.Mutex
	texts []string
	chats []string
}

func (r *recorder) SendText(_ context.Context, chat, text string) (whatsapp.SendResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chats = append(r.chats, chat)
	r.texts = append(r.texts, text)
	return whatsapp.SendResult{}, nil
}

func (r *recorder) SendMedia(context.Context, string, whatsapp.Media) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, nil
}

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func groupEvent(typ event.GroupType, participants ...string) event.Event {
	return event.Event{
		Kind:      event.KindGroup,
		SessionID: "s1",
		Group:     &event.Group{JID: "123@g.us", Type: typ, Participants: participants},
	}
}

func TestWelcomeAndGoodbye(t *testing.T) {
	rec := &recorder{}
	msg := messaging.New(rec, messaging.DefaultConfig(), testLog())
	n := NewNotifier(Config{Welcome: "welcome {user} to {group}", Goodbye: "bye {user}"}, msg, testLog())

	if err := n.Handle(context.Background(), groupEvent(event.GroupJoin, "a@s", "b@s")); err != nil {
		t.Fatal(err)
	}
	if err := n.Handle(context.Background(), groupEvent(event.GroupLeave, "c@s")); err != nil {
		t.Fatal(err)
	}
	if len(rec.texts) != 2 {
		t.Fatalf("texts = %q", rec.texts)
	}
	if !strings.Contains(rec.texts[0], "a@s, b@s") || !strings.Contains(rec.texts[0], "123@g.us") {
		t.Fatalf("welcome = %q", rec.texts[0])
	}
	if rec.texts[1] != "bye c@s" {
		t.Fatalf("goodbye = %q", rec.texts[1])
	}
	if rec.chats[0] != "123@g.us" {
		t.Fatalf("chat = %q", rec.chats[0])
	}
}

func TestNotifierIgnoresAndTruncates(t *testing.T) {
	rec := &recorder{}
	msg := messaging.New(rec, messaging.DefaultConfig(), testLog())
	n := NewNotifier(Config{Welcome: "hi {user}"}, msg, testLog())

	cases := []event.Event{
		{Kind: event.KindMessage},
		{Kind: event.KindGroup},              // nil group
		groupEvent(event.GroupUpdate, "x@s"), // metadata edit
		groupEvent(event.GroupJoin),          // no participants
		groupEvent(event.GroupLeave, "x@s"),  // goodbye disabled
	}
	for _, ev := range cases {
		if err := n.Handle(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	if len(rec.texts) != 0 {
		t.Fatalf("unexpected notices: %q", rec.texts)
	}

	if err := n.Handle(context.Background(), groupEvent(event.GroupJoin, "1", "2", "3", "4", "5", "6", "7")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(rec.texts[0], "(+2 more)") {
		t.Fatalf("truncation missing: %q", rec.texts[0])
	}
}
