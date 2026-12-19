package main

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/application/commands"
	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/domain/command"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/whatsapp"
)

type recordingSender struct {
	mu    sync.Mutex
	sent  []string
	chats []string
}

func (r *recordingSender) SendText(_ context.Context, chat, text string) (whatsapp.SendResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, text)
	r.chats = append(r.chats, chat)
	return whatsapp.SendResult{ID: "1", Timestamp: time.Now()}, nil
}

func (r *recordingSender) SendMedia(_ context.Context, _ string, _ whatsapp.Media) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, nil
}

func newEventHandler(t *testing.T, sender *recordingSender) eventHandler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	reg := commands.NewRegistry()
	if err := reg.Register(command.Metadata{Name: "hello"}, func(*commands.Context) (string, error) {
		return "hi back", nil
	}); err != nil {
		t.Fatal(err)
	}

	cfg := messaging.DefaultConfig()
	cfg.MaxAttempts = 1
	msg := messaging.New(sender, cfg, log)
	cmd := commands.New(reg, nil, nil, commandReplier{svc: msg}, nil, commands.Config{Prefix: "!"}, log)

	return eventHandler{commands: cmd, messaging: msg, log: log}
}

func msgEvent(text string) event.Event {
	return event.Event{
		Kind:      event.KindMessage,
		SessionID: "s1",
		Message: &event.Message{
			ID: "M1", Chat: "chat@s.whatsapp.net", Sender: "u@s.whatsapp.net",
			Type: event.MessageText, Text: text,
		},
	}
}

func TestEventHandlerRepliesToCommand(t *testing.T) {
	sender := &recordingSender{}
	h := newEventHandler(t, sender)

	if err := h.Handle(context.Background(), msgEvent("!hello")); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || sender.sent[0] != "hi back" {
		t.Fatalf("sent = %q", sender.sent)
	}
	if sender.chats[0] != "chat@s.whatsapp.net" {
		t.Fatalf("chat = %q", sender.chats[0])
	}
}

func TestEventHandlerIgnoresChatter(t *testing.T) {
	sender := &recordingSender{}
	h := newEventHandler(t, sender)

	for _, ev := range []event.Event{
		msgEvent("just talking"),
		{Kind: event.KindMessage, SessionID: "s1", Message: &event.Message{ID: "M2", Chat: "c", Type: event.MessageImage}},
		{Kind: event.KindConnection, SessionID: "s1"},
	} {
		if err := h.Handle(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	if len(sender.sent) != 0 {
		t.Fatalf("unexpected replies: %q", sender.sent)
	}
}

func TestEventHandlerWithoutCommands(t *testing.T) {
	sender := &recordingSender{}
	h := eventHandler{messaging: messaging.New(sender, messaging.DefaultConfig(), slog.New(slog.NewTextHandler(io.Discard, nil))), log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := h.Handle(context.Background(), msgEvent("!hello")); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 0 {
		t.Fatalf("replied with commands disabled: %q", sender.sent)
	}
}
