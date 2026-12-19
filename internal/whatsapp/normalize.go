package whatsapp

import (
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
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
	if ci := contextInfo(evt.Message); ci != nil && ci.GetStanzaID() != "" {
		m.Quoted = &Quote{
			ID:     ci.GetStanzaID(),
			Chat:   m.Chat,
			Sender: ci.GetParticipant(),
		}
	}
	return m
}

// contextInfo returns the ContextInfo of a text-ish message, unwrapping
// ephemeral and view-once envelopes one level at a time.
func contextInfo(msg *waE2E.Message) *waE2E.ContextInfo {
	if msg == nil {
		return nil
	}
	switch {
	case msg.GetExtendedTextMessage() != nil:
		return msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetContextInfo()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetContextInfo()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetContextInfo()
	case msg.GetConversation() != "":
		return nil
	case msg.GetEphemeralMessage() != nil:
		return contextInfo(msg.GetEphemeralMessage().GetMessage())
	case msg.GetViewOnceMessage() != nil:
		return contextInfo(msg.GetViewOnceMessage().GetMessage())
	}
	return nil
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

// normalizeReceipt maps a whatsmeow receipt to the neutral shape.
func normalizeReceipt(evt *events.Receipt) Receipt {
	ids := make([]string, 0, len(evt.MessageIDs))
	for _, id := range evt.MessageIDs {
		ids = append(ids, string(id))
	}
	r := Receipt{
		MessageIDs: ids,
		Chat:       evt.Chat.String(),
		Sender:     evt.Sender.String(),
		Timestamp:  evt.Timestamp,
	}
	switch evt.Type {
	case types.ReceiptTypeDelivered:
		r.Type = ReceiptDelivered
	case types.ReceiptTypeRead:
		r.Type = ReceiptRead
	case types.ReceiptTypePlayed:
		r.Type = ReceiptPlayed
	case types.ReceiptTypeServerError:
		r.Type = ReceiptError
	default:
		r.Type = ReceiptOther
	}
	return r
}

// normalizeGroupInfo collapses a metadata change into join/leave/update.
func normalizeGroupInfo(evt *events.GroupInfo) GroupEvent {
	g := GroupEvent{JID: evt.JID.String(), Type: GroupUpdate, Timestamp: evt.Timestamp}
	if evt.Sender != nil {
		g.Sender = evt.Sender.String()
	}
	switch {
	case len(evt.Join) > 0:
		g.Type = GroupJoin
		for _, j := range evt.Join {
			g.Participants = append(g.Participants, j.String())
		}
	case len(evt.Leave) > 0:
		g.Type = GroupLeave
		for _, j := range evt.Leave {
			g.Participants = append(g.Participants, j.String())
		}
	}
	return g
}
