package commands

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/domain/command"
	"github.com/akane-bot/akane/internal/domain/event"
)

func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fakeReplier struct {
	mu    sync.Mutex
	texts []string
	err   error
}

func (f *fakeReplier) Reply(_ context.Context, _, _, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.texts = append(f.texts, text)
	return nil
}

type fakeDiag struct{ st Status }

func (f fakeDiag) Snapshot() Status { return f.st }

func textMsg(chat, sender, text string) event.Message {
	return event.Message{ID: "M1", Chat: chat, Sender: sender, Text: text, Type: event.MessageText, Timestamp: time.Now()}
}

type harness struct {
	svc  *Service
	reg  *Registry
	rep  *fakeReplier
	role *Roles
}

func newHarness(t *testing.T, cfg Config) *harness {
	t.Helper()
	reg := NewRegistry()
	if err := reg.Register(command.Metadata{
		Name: "echo", Description: "echo text", Usage: "echo <text>", Cooldown: time.Minute,
	}, func(c *Context) (string, error) {
		if len(c.Inv.Args) == 0 {
			return "", Usage("echo <text>")
		}
		return strings.Join(c.Inv.Args, " "), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(command.Metadata{Name: "secret", OwnerOnly: true}, func(*Context) (string, error) {
		return "top secret", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(command.Metadata{Name: "grp", GroupOnly: true}, func(*Context) (string, error) {
		return "group ok", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(command.Metadata{Name: "flagged", Feature: "beta"}, func(*Context) (string, error) {
		return "beta", nil
	}); err != nil {
		t.Fatal(err)
	}

	roles := NewRoles([]string{"owner@s"}, []string{"admin@s"})
	rep := &fakeReplier{}
	svc := New(reg, roles, FlagsMap{}, rep, fakeDiag{st: Status{Sessions: 2, Connected: 1, DBOK: true, Version: "test"}}, cfg, testLogger())
	return &harness{svc: svc, reg: reg, rep: rep, role: roles}
}

func TestNonCommandIgnored(t *testing.T) {
	h := newHarness(t, Config{})
	for _, msg := range []event.Message{
		textMsg("c", "u", "hello there"),
		{ID: "M2", Chat: "c", Sender: "u", Type: event.MessageImage},
		{ID: "M3", Chat: "c", Sender: "u", Text: "!ping", Type: event.MessageText, IsFromMe: true},
		{ID: "M4", Chat: "c", Sender: "u", Text: "   ", Type: event.MessageText},
	} {
		res, err := h.svc.Handle(context.Background(), "s", msg)
		if err != nil {
			t.Fatal(err)
		}
		if res.Handled {
			t.Fatalf("message %+v was handled", msg)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	h := newHarness(t, Config{})
	res, err := h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!nope"))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Handled || !errors.Is(res.Err, command.ErrUnknownCommand) {
		t.Fatalf("res = %+v", res)
	}
	if !strings.Contains(res.Text, "unknown command") {
		t.Fatalf("text = %q", res.Text)
	}
}

func TestEchoWithQuotedArgs(t *testing.T) {
	h := newHarness(t, Config{})
	res, err := h.svc.Handle(context.Background(), "s", textMsg("c", "u", `!echo "hello  world"`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "hello  world" || res.Command != "echo" || !res.Handled {
		t.Fatalf("res = %+v", res)
	}
}

func TestPermissionDenied(t *testing.T) {
	h := newHarness(t, Config{})
	res, err := h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!secret"))
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(res.Err, command.ErrPermissionDenied) {
		t.Fatalf("err = %v", res.Err)
	}
	if res.Text != command.UserMessage(command.ErrPermissionDenied) {
		t.Fatalf("unsafe text = %q", res.Text)
	}

	res, _ = h.svc.Handle(context.Background(), "s", textMsg("c", "owner@s", "!secret"))
	if res.Text != "top secret" {
		t.Fatalf("owner denied: %+v", res)
	}
}

func TestAdminRole(t *testing.T) {
	h := newHarness(t, Config{})
	if got := h.role.Role("s", "admin@s"); got != command.RoleAdmin {
		t.Fatalf("role = %v", got)
	}
	if got := h.role.Role("s", "owner@s"); got != command.RoleOwner {
		t.Fatalf("role = %v", got)
	}
	if got := h.role.Role("s", "someone"); got != command.RoleUser {
		t.Fatalf("role = %v", got)
	}
}

func TestGroupOnly(t *testing.T) {
	h := newHarness(t, Config{})
	res, _ := h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!grp"))
	if !errors.Is(res.Err, command.ErrGroupOnly) {
		t.Fatalf("direct chat = %v", res.Err)
	}

	gm := textMsg("g", "u", "!grp")
	gm.IsGroup = true
	res, _ = h.svc.Handle(context.Background(), "s", gm)
	if res.Text != "group ok" {
		t.Fatalf("group chat = %+v", res)
	}
}

func TestFeatureFlag(t *testing.T) {
	h := newHarness(t, Config{})
	res, _ := h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!flagged"))
	if !errors.Is(res.Err, command.ErrDisabled) {
		t.Fatalf("disabled flag = %v", res.Err)
	}

	reg := h.reg
	rep := &fakeReplier{}
	svc := New(reg, h.role, FlagsMap{"beta": true}, rep, nil, Config{}, testLogger())
	res, _ = svc.Handle(context.Background(), "s", textMsg("c", "u", "!flagged"))
	if res.Text != "beta" {
		t.Fatalf("enabled flag = %+v", res)
	}
}

func TestCooldown(t *testing.T) {
	h := newHarness(t, Config{})
	now := time.Unix(1000, 0)
	h.svc.cd.now = func() time.Time { return now }

	msg := textMsg("c", "u", "!echo hi")
	if res, _ := h.svc.Handle(context.Background(), "s", msg); res.Text != "hi" {
		t.Fatalf("first = %+v", res)
	}
	res, _ := h.svc.Handle(context.Background(), "s", msg)
	if !errors.Is(res.Err, command.ErrCooldown) {
		t.Fatalf("second = %v", res.Err)
	}

	now = now.Add(61 * time.Second)
	if res, _ := h.svc.Handle(context.Background(), "s", msg); res.Text != "hi" {
		t.Fatalf("after cooldown = %+v", res)
	}
}

func TestCooldownIsolation(t *testing.T) {
	h := newHarness(t, Config{})
	if res, _ := h.svc.Handle(context.Background(), "s1", textMsg("chat-a", "u", "!echo hi")); res.Text != "hi" {
		t.Fatalf("chat a = %+v", res)
	}
	res, _ := h.svc.Handle(context.Background(), "s1", textMsg("chat-b", "u", "!echo hi"))
	if res.Text != "hi" {
		t.Fatalf("cooldown leaked across chats: %+v", res)
	}
	res, _ = h.svc.Handle(context.Background(), "s2", textMsg("chat-a", "u", "!echo hi"))
	if res.Text != "hi" {
		t.Fatalf("cooldown leaked across sessions: %+v", res)
	}
}

func TestMiddlewareOrderAndShortCircuit(t *testing.T) {
	var order []string
	probe := func(name string) Middleware {
		return func(_ *Context, next Next) error {
			order = append(order, name)
			return next()
		}
	}
	cfg := Config{Middleware: []Middleware{probe("first"), probe("second")}}

	reg := NewRegistry()
	_ = reg.Register(command.Metadata{Name: "ok"}, func(*Context) (string, error) {
		order = append(order, "handler")
		return "ok", nil
	})
	_ = reg.Register(command.Metadata{Name: "secret", OwnerOnly: true}, func(*Context) (string, error) {
		order = append(order, "handler")
		return "no", nil
	})

	svc := New(reg, NewRoles(nil, nil), nil, nil, nil, cfg, testLogger())

	if _, err := svc.Handle(context.Background(), "s", textMsg("c", "u", "!ok")); err != nil {
		t.Fatal(err)
	}
	want := []string{"first", "second", "handler"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", order, want)
	}

	// A denied command must never reach custom middleware or the handler.
	order = nil
	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "u", "!secret"))
	if !errors.Is(res.Err, command.ErrPermissionDenied) {
		t.Fatalf("err = %v", res.Err)
	}
	if len(order) != 0 {
		t.Fatalf("denied command ran middleware: %v", order)
	}
}

func TestUsageText(t *testing.T) {
	h := newHarness(t, Config{})
	res, _ := h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!echo"))
	if !errors.Is(res.Err, command.ErrUsage) {
		t.Fatalf("err = %v", res.Err)
	}
	if !strings.Contains(res.Text, "usage: echo <text>") {
		t.Fatalf("text = %q", res.Text)
	}
}

func TestArgLimit(t *testing.T) {
	h := newHarness(t, Config{MaxArgs: 2})
	res, _ := h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!echo a b c"))
	if !errors.Is(res.Err, command.ErrUsage) {
		t.Fatalf("err = %v", res.Err)
	}
}

func TestReplyClamp(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register(command.Metadata{Name: "long"}, func(*Context) (string, error) {
		return strings.Repeat("x", 100), nil
	})
	rep := &fakeReplier{}
	svc := New(reg, nil, nil, rep, nil, Config{MaxReplyRunes: 10}, testLogger())

	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "u", "!long"))
	if len(res.Text) != 10 {
		t.Fatalf("len = %d, want 10", len(res.Text))
	}
	if err := res.Err; err != nil {
		t.Fatal(err)
	}
}

func TestHelpListsOnlyVisible(t *testing.T) {
	h := newHarness(t, Config{})
	_ = RegisterBuiltins(h.reg, fakeDiag{})

	res, _ := h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!help"))
	if !strings.Contains(res.Text, "!echo") {
		t.Fatalf("help missing echo: %q", res.Text)
	}
	if strings.Contains(res.Text, "secret") || strings.Contains(res.Text, "diag") {
		t.Fatalf("help leaks privileged commands: %q", res.Text)
	}

	res, _ = h.svc.Handle(context.Background(), "s", textMsg("c", "owner@s", "!help"))
	if !strings.Contains(res.Text, "!diag") {
		t.Fatalf("owner help missing diag: %q", res.Text)
	}

	res, _ = h.svc.Handle(context.Background(), "s", textMsg("c", "u", "!help echo"))
	if !strings.Contains(res.Text, "echo text") || !strings.Contains(res.Text, "!echo <text>") {
		t.Fatalf("help for command = %q", res.Text)
	}
}

func TestHandlerPanicIsContained(t *testing.T) {
	reg := NewRegistry()
	_ = reg.Register(command.Metadata{Name: "boom"}, func(*Context) (string, error) {
		panic("kaboom")
	})
	svc := New(reg, nil, nil, nil, nil, Config{}, testLogger())

	res, err := svc.Handle(context.Background(), "s", textMsg("c", "u", "!boom"))
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(res.Err, command.ErrPanic) {
		t.Fatalf("err = %v", res.Err)
	}
	if strings.Contains(res.Text, "kaboom") {
		t.Fatalf("panic leaked to user: %q", res.Text)
	}

	// The service must still work after a panic.
	if _, err := svc.Handle(context.Background(), "s", textMsg("c", "u", "!boom")); err != nil {
		t.Fatal(err)
	}
}

func TestContextReplyUsesCapability(t *testing.T) {
	reg := NewRegistry()
	rep := &fakeReplier{}
	_ = reg.Register(command.Metadata{Name: "say"}, func(c *Context) (string, error) {
		return "", c.Reply(context.Background(), "direct")
	})
	svc := New(reg, nil, nil, rep, nil, Config{}, testLogger())

	if _, err := svc.Handle(context.Background(), "s1", textMsg("chat1", "u", "!say")); err != nil {
		t.Fatal(err)
	}
	if len(rep.texts) != 1 || rep.texts[0] != "direct" {
		t.Fatalf("replies = %q", rep.texts)
	}
}

// quotedReplier captures quoted replies.
type quotedReplier struct {
	mu     sync.Mutex
	quotes []string
}

func (q *quotedReplier) Reply(context.Context, string, string, string) error { return nil }

func (q *quotedReplier) ReplyQuoted(_ context.Context, _, _, _, quoteID, _ string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.quotes = append(q.quotes, quoteID)
	return nil
}

// TestRepliesQuoteTheTrigger: a command reply quotes the message that invoked
// it when the replier supports quoting.
func TestRepliesQuoteTheTrigger(t *testing.T) {
	h := newHarness(t, Config{})
	qr := &quotedReplier{}
	h.svc.reply = qr

	// The Replier is used by commands that answer directly (c.Reply).
	reply := h.svc.replier("s1", "c", "M1", "u")
	if err := reply(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	qr.mu.Lock()
	defer qr.mu.Unlock()
	if len(qr.quotes) == 0 || qr.quotes[0] != "M1" {
		t.Fatalf("quotes = %v, want the trigger id", qr.quotes)
	}
}
