package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// TestNoSensitiveValuesInStructuredLogs is the redaction contract: whatever a
// component logs through the helpers must not contain the raw identifier or
// secret.
func TestNoSensitiveValuesInStructuredLogs(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	jid := "6281234567890@s.whatsapp.net"
	group := "120363041234567890@g.us"
	secret := "supersecretapikeyvalue"

	log.Info("test", "sender", MaskJID(jid), "group", MaskJID(group), "key", MaskSecret(secret))
	out := buf.String()

	for _, raw := range []string{"6281234567890", "120363041234567890", secret} {
		if strings.Contains(out, raw) {
			t.Fatalf("log leaked %q: %s", raw, out)
		}
	}
	if !strings.Contains(out, "@s.whatsapp.net") || !strings.Contains(out, "@g.us") {
		t.Fatalf("server part should survive for correlation: %s", out)
	}
}

func TestMaskJID(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"6281234567890@s.whatsapp.net", "6***@s.whatsapp.net"},
		{"120363041234567890@g.us", "1***@g.us"},
		{"no-at-sign", "[redacted]"},
		{"@s.whatsapp.net", "[redacted]"},
		{"user@", "[redacted]"},
	} {
		if got := MaskJID(tc.in); got != tc.want {
			t.Fatalf("MaskJID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMaskSecret(t *testing.T) {
	if got := MaskSecret(""); got != "" {
		t.Fatalf("empty = %q", got)
	}
	if got := MaskSecret("abc"); got != "[redacted]" {
		t.Fatalf("got %q", got)
	}
}

// TestHandlerRedactsSensitiveKeys is the closed-key contract: every key in
// sensitiveKeys, at the top level and via With, is masked in real output.
func TestHandlerRedactsSensitiveKeys(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(redactHandler{slog.NewJSONHandler(&buf, nil)}).
		With("session", "6281234567890@s.whatsapp.net")

	log.Info("event", "sender", "6289999999999@s.whatsapp.net", "text", "hello world",
		"secret", "supersecret", "kind", "message", "count", 3)

	out := buf.String()
	for _, raw := range []string{"6281234567890", "6289999999999", "hello world", "supersecret"} {
		if strings.Contains(out, raw) {
			t.Fatalf("log leaked %q: %s", raw, out)
		}
	}
	// Non-sensitive fields stay intact for operators.
	if !strings.Contains(out, `"kind":"message"`) || !strings.Contains(out, `"count":3`) {
		t.Fatalf("non-sensitive fields were altered: %s", out)
	}
}

func TestNewRedactsByDefault(t *testing.T) {
	log, err := New("info", "json")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := log.Handler().(redactHandler); !ok {
		t.Fatalf("New returned %T, want the redacting handler", log.Handler())
	}
}
