// Package logging builds the structured logger used by all components and
// the redaction helpers that keep personal identifiers out of logs.
package logging

import (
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
	return slog.New(h), nil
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
