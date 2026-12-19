package whatsapp

import (
	"context"
	"errors"
	"fmt"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var (
	ErrEmptyChat  = errors.New("empty chat JID")
	ErrEmptyText  = errors.New("empty message text")
	ErrEmptyMedia = errors.New("empty media payload")
	ErrBadJID     = errors.New("invalid chat JID")
)

// SendText sends a plain text message.
func (a *Adapter) SendText(ctx context.Context, chat, text string) (SendResult, error) {
	if text == "" {
		return SendResult{}, ErrEmptyText
	}
	jid, err := parseChatJID(chat)
	if err != nil {
		return SendResult{}, err
	}
	resp, err := a.cli.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
	if err != nil {
		return SendResult{}, fmt.Errorf("send text: %w", err)
	}
	return sendResult(resp), nil
}

// SendTextQuoted sends text as a reply quoting another message. The quoted
// stanza id, chat and author go in ContextInfo; WhatsApp renders the bubble.
func (a *Adapter) SendTextQuoted(ctx context.Context, chat, text string, quote Quote) (SendResult, error) {
	if text == "" {
		return SendResult{}, ErrEmptyText
	}
	if quote.ID == "" {
		return a.SendText(ctx, chat, text)
	}
	jid, err := parseChatJID(chat)
	if err != nil {
		return SendResult{}, err
	}
	ctxInfo := &waE2E.ContextInfo{StanzaID: proto.String(quote.ID)}
	if quote.Sender != "" {
		if sender, err := parseChatJID(quote.Sender); err == nil {
			ctxInfo.Participant = proto.String(sender.String())
		}
	}
	// QuotedMessage must be present (even empty) for a reply to render.
	ctxInfo.QuotedMessage = &waE2E.Message{Conversation: proto.String("")}
	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: ctxInfo,
		},
	}
	resp, err := a.cli.SendMessage(ctx, jid, msg)
	if err != nil {
		return SendResult{}, fmt.Errorf("send quoted text: %w", err)
	}
	return sendResult(resp), nil
}

// SendMedia uploads media and sends it as the matching message kind.
// MIME and size policy belongs to the caller; this only maps the payload.
func (a *Adapter) SendMedia(ctx context.Context, chat string, media Media) (SendResult, error) {
	if len(media.Data) == 0 {
		return SendResult{}, ErrEmptyMedia
	}
	jid, err := parseChatJID(chat)
	if err != nil {
		return SendResult{}, err
	}

	uploadType, err := uploadTypeFor(media.Kind)
	if err != nil {
		return SendResult{}, err
	}
	up, err := a.cli.Upload(ctx, media.Data, uploadType)
	if err != nil {
		return SendResult{}, fmt.Errorf("upload media: %w", err)
	}

	msg, err := mediaMessage(media, up)
	if err != nil {
		return SendResult{}, err
	}
	resp, err := a.cli.SendMessage(ctx, jid, msg)
	if err != nil {
		return SendResult{}, fmt.Errorf("send media: %w", err)
	}
	return sendResult(resp), nil
}

func sendResult(resp whatsmeow.SendResponse) SendResult {
	return SendResult{ID: string(resp.ID), Timestamp: resp.Timestamp}
}

func parseChatJID(chat string) (types.JID, error) {
	if chat == "" {
		return types.JID{}, ErrEmptyChat
	}
	jid, err := types.ParseJID(chat)
	if err != nil {
		return types.JID{}, fmt.Errorf("%w: %v", ErrBadJID, err)
	}
	return jid, nil
}

func uploadTypeFor(kind MediaKind) (whatsmeow.MediaType, error) {
	switch kind {
	case MediaImage:
		return whatsmeow.MediaImage, nil
	case MediaVideo:
		return whatsmeow.MediaVideo, nil
	case MediaAudio:
		return whatsmeow.MediaAudio, nil
	case MediaDocument:
		return whatsmeow.MediaDocument, nil
	default:
		return "", fmt.Errorf("unsupported media kind %q", kind)
	}
}

func mediaMessage(media Media, up whatsmeow.UploadResponse) (*waE2E.Message, error) {
	mime := proto.String(media.MIME)
	length := proto.Uint64(up.FileLength)
	base := func() (url, directPath *string, mediaKey, sha, encSha []byte) {
		return proto.String(up.URL), proto.String(up.DirectPath), up.MediaKey, up.FileSHA256, up.FileEncSHA256
	}

	switch media.Kind {
	case MediaImage:
		url, dp, key, sha, enc := base()
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			URL: url, DirectPath: dp, MediaKey: key, FileSHA256: sha, FileEncSHA256: enc,
			FileLength: length, Mimetype: mime, Caption: proto.String(media.Caption),
		}}, nil
	case MediaVideo:
		url, dp, key, sha, enc := base()
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
			URL: url, DirectPath: dp, MediaKey: key, FileSHA256: sha, FileEncSHA256: enc,
			FileLength: length, Mimetype: mime, Caption: proto.String(media.Caption),
		}}, nil
	case MediaAudio:
		url, dp, key, sha, enc := base()
		return &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
			URL: url, DirectPath: dp, MediaKey: key, FileSHA256: sha, FileEncSHA256: enc,
			FileLength: length, Mimetype: mime,
		}}, nil
	case MediaDocument:
		url, dp, key, sha, enc := base()
		return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
			URL: url, DirectPath: dp, MediaKey: key, FileSHA256: sha, FileEncSHA256: enc,
			FileLength: length, Mimetype: mime,
			FileName: proto.String(media.FileName), Caption: proto.String(media.Caption),
		}}, nil
	default:
		return nil, fmt.Errorf("unsupported media kind %q", media.Kind)
	}
}
