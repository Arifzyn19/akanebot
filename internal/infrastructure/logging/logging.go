// Package logging builds the structured logger used by all components and
// the redaction helpers that keep personal identifiers out of logs.
package logging

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// New returns a slog logger writing JSON or text to stderr.
// Callers must pass already-validated config values.
func New(level, format string) (*slog.Logger, error) {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		return nil, fmt.Errorf("unsupported log level %q", level)
	}

	opts := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler
	switch format {
	case "json":
		h = slog.NewJSONHandler(os.Stderr, opts)
	case "text":
		h = slog.NewTextHandler(os.Stderr, opts)
	default:
		return nil, fmt.Errorf("unsupported log format %q", format)
	}
	// Redaction is a property of the handler, not of each call site: any
	// current or future logger inherits it.
	return slog.New(redactHandler{h}), nil
}

// redactHandler masks values under sensitive attribute keys before they reach
// the output. Session IDs are WhatsApp JIDs, so they are masked like any JID.
type redactHandler struct{ slog.Handler }

// sensitiveKeys is closed on purpose: add a key only with a test.
var sensitiveKeys = map[string]bool{
	"session": true, "sender": true, "chat": true, "jid": true, "group": true,
	"key": true, "secret": true, "token": true, "ticket": true, "qr": true,
	"text": true, "authorization": true,
}

func (h redactHandler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(redactAttr(a))
		return true
	})
	return h.Handler.Handle(ctx, out)
}

func (h redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = redactAttr(a)
	}
	return redactHandler{h.Handler.WithAttrs(out)}
}

func (h redactHandler) WithGroup(name string) slog.Handler {
	return redactHandler{h.Handler.WithGroup(name)}
}

func redactAttr(a slog.Attr) slog.Attr {
	if !sensitiveKeys[a.Key] {
		return a
	}
	switch v := a.Value.Any().(type) {
	case string:
		if strings.Contains(v, "@") {
			return slog.String(a.Key, MaskJID(v))
		}
		return slog.String(a.Key, MaskSecret(v))
	case error:
		return slog.String(a.Key, "[redacted]")
	default:
		return slog.String(a.Key, "[redacted]")
	}
}

// MaskJID keeps the shape of a WhatsApp JID (so operators can correlate) but
// hides the phone number or group ID: "62812...@s.whatsapp.net" -> "6***@s.whatsapp.net".
// Empty or unrecognized values become "[redacted]".
func MaskJID(jid string) string {
	at := strings.LastIndexByte(jid, '@')
	if at <= 0 || at == len(jid)-1 {
		if jid == "" {
			return ""
		}
		return "[redacted]"
	}
	user, server := jid[:at], jid[at+1:]
	if len(user) == 0 {
		return "[redacted]@" + server
	}
	return user[:1] + "***@" + server
}

// MaskSecret shows nothing but a fixed marker and, when non-empty, the length
// class: secrets must not be partially reconstructable from logs.
func MaskSecret(secret string) string {
	if secret == "" {
		return ""
	}
	return "[redacted]"
}
