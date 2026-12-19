package whatsapp

import (
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

// normalizeMessage extracts metadata and text only. Media bytes never leave the adapter.
func normalizeMessage(evt *events.Message) IncomingMessage {
	m := IncomingMessage{
		ID:        evt.Info.ID,
		Chat:      evt.Info.Chat.String(),
		Sender:    evt.Info.Sender.String(),
		IsGroup:   evt.Info.IsGroup,
		IsFromMe:  evt.Info.IsFromMe,
		Timestamp: evt.Info.Timestamp,
		Type:      MessageOther,
	}
	if text := extractText(evt.Message); text != "" {
		m.Type = MessageText
		m.Text = text
	}
	return m
}

func extractText(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	if c := msg.GetConversation(); c != "" {
		return c
	}
	if e := msg.GetExtendedTextMessage(); e != nil {
		return e.GetText()
	}
	// Unwrap ephemeral wrappers one level; deeper nesting is treated as other.
	if e := msg.GetEphemeralMessage(); e != nil {
		return extractText(e.GetMessage())
	}
	return ""
}
