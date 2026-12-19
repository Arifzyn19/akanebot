package commands

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/domain/event"
)

func builtinHarness(t *testing.T) (*Service, *Registry) {
	t.Helper()
	diag := fakeDiag{st: Status{
		Version: "dev", Build: "test", Uptime: 90 * time.Second,
		Sessions: 3, Connected: 2, DBOK: true, Queued: 1, Processed: 7, Failed: 0, Dropped: 2,
	}}
	reg := NewRegistry()
	if err := RegisterBuiltins(reg, diag); err != nil {
		t.Fatal(err)
	}
	roles := NewRoles([]string{"owner@s"}, nil)
	return New(reg, roles, nil, &fakeReplier{}, diag, Config{}, testLogger()), reg
}

func TestPing(t *testing.T) {
	svc, _ := builtinHarness(t)
	msg := event.Message{ID: "1", Chat: "c", Sender: "u", Type: event.MessageText, Text: "!ping", Timestamp: time.Now()}
	res, _ := svc.Handle(context.Background(), "s", msg)
	if !strings.HasPrefix(res.Text, "pong") {
		t.Fatalf("ping = %q", res.Text)
	}
}

func TestStatus(t *testing.T) {
	svc, _ := builtinHarness(t)
	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "u", "!status"))
	for _, want := range []string{"sessions: 3 (2 connected)", "uptime: 1m30s", "status: ok"} {
		if !strings.Contains(res.Text, want) {
			t.Fatalf("status %q missing %q", res.Text, want)
		}
	}
}

func TestDiagOwnerOnly(t *testing.T) {
	svc, _ := builtinHarness(t)
	if res, _ := svc.Handle(context.Background(), "s", textMsg("c", "u", "!diag")); res.Text == "" || strings.Contains(res.Text, "version: dev") {
		t.Fatalf("user saw diag: %q", res.Text)
	}

	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "owner@s", "!diag"))
	for _, want := range []string{"version: dev (test)", "events: queued=1 processed=7 failed=0 dropped=2", "goroutines:"} {
		if !strings.Contains(res.Text, want) {
			t.Fatalf("diag %q missing %q", res.Text, want)
		}
	}
}
