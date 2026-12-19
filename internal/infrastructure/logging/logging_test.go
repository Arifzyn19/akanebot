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
