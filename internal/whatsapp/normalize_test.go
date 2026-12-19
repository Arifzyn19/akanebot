package whatsapp

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func msgInfo(chat, sender string, group bool) types.MessageInfo {
	info := types.MessageInfo{
		ID:        "ABC123",
		Timestamp: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	info.Chat = types.NewJID(chat, types.DefaultUserServer)
	info.Sender = types.NewJID(sender, types.DefaultUserServer)
	info.IsGroup = group
	return info
}

func TestNormalizeConversation(t *testing.T) {
	evt := &events.Message{
		Info:    msgInfo("111", "222", false),
		Message: &waE2E.Message{Conversation: proto.String("hello")},
	}
	got := normalizeMessage(evt)

	if got.Type != MessageText || got.Text != "hello" {
		t.Fatalf("unexpected text normalization: %+v", got)
	}
	if got.ID != "ABC123" || got.Chat == "" || got.Sender == "" {
		t.Fatalf("metadata lost: %+v", got)
	}
	if !got.Timestamp.Equal(evt.Info.Timestamp) {
		t.Fatalf("timestamp = %v", got.Timestamp)
	}
}

func TestNormalizeExtendedText(t *testing.T) {
	evt := &events.Message{
		Info: msgInfo("111", "222", true),
		Message: &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("caption")},
		},
	}
	got := normalizeMessage(evt)
	if got.Type != MessageText || got.Text != "caption" {
		t.Fatalf("unexpected: %+v", got)
	}
	if !got.IsGroup {
		t.Fatal("expected group flag")
	}
}

func TestNormalizeEphemeral(t *testing.T) {
	evt := &events.Message{
		Info: msgInfo("111", "222", false),
		Message: &waE2E.Message{
			EphemeralMessage: &waE2E.FutureProofMessage{
				Message: &waE2E.Message{Conversation: proto.String("ghost")},
			},
		},
	}
	got := normalizeMessage(evt)
	if got.Type != MessageText || got.Text != "ghost" {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestNormalizeMediaIsOtherWithoutPayload(t *testing.T) {
	evt := &events.Message{
		Info: msgInfo("111", "222", false),
		Message: &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{Caption: proto.String("secret-ish")},
		},
	}
	got := normalizeMessage(evt)
	if got.Type != MessageOther {
		t.Fatalf("type = %q, want other", got.Type)
	}
	if got.Text != "" {
		t.Fatalf("media caption leaked into Text: %q", got.Text)
	}
}

// TestNormalizeExtractsQuoted: a reply carries the quoted stanza id and its
// author; a plain message has none.
func TestNormalizeExtractsQuoted(t *testing.T) {
	msg := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("hello"),
		ContextInfo: &waE2E.ContextInfo{
			StanzaID:      proto.String("ORIGINAL-ID"),
			Participant:   proto.String("628111@s.whatsapp.net"),
			QuotedMessage: &waE2E.Message{Conversation: proto.String("earlier")},
		},
	}}
	in := normalizeMessage(&events.Message{
		Info: types.MessageInfo{
			ID: "REPLY-ID",
			MessageSource: types.MessageSource{
				Chat: types.NewJID("628222", types.DefaultUserServer),
			},
		},
		Message: msg,
	})
	if in.Quoted == nil || in.Quoted.ID != "ORIGINAL-ID" {
		t.Fatalf("quoted = %+v", in.Quoted)
	}
	if in.Quoted.Sender != "628111@s.whatsapp.net" {
		t.Fatalf("quoted sender = %q", in.Quoted.Sender)
	}

	plain := normalizeMessage(&events.Message{
		Info:    types.MessageInfo{ID: "P"},
		Message: &waE2E.Message{Conversation: proto.String("hi")},
	})
	if plain.Quoted != nil {
		t.Fatalf("plain message has quote: %+v", plain.Quoted)
	}
}
