package plugins

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/domain/plugin"
)

type fakeSender struct {
	calls []string
	err   error
}

func (f *fakeSender) SendText(_ context.Context, sessionID, chat, text, idemKey string) (messaging.Result, error) {
	if f.err != nil {
		return messaging.Result{}, f.err
	}
	f.calls = append(f.calls, sessionID+"|"+chat+"|"+text)
	return messaging.Result{MessageID: "1"}, nil
}

func gatewayLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestGatewayDeniesWithoutGrant(t *testing.T) {
	snd := &fakeSender{}
	g := NewGateway(plugin.Grants{}, snd, gatewayLog())

	err := g.SendText(context.Background(), "s", "c@s.whatsapp.net", "hi")
	if !errors.Is(err, ErrCapabilityDenied) {
		t.Fatalf("err = %v", err)
	}
	if len(snd.calls) != 0 {
		t.Fatalf("message leaked without grant: %v", snd.calls)
	}
}

func TestGatewaySendRequiresMessageSendPermission(t *testing.T) {
	g := NewGateway(plugin.Grants{plugin.PermGroupRead: true}, &fakeSender{}, gatewayLog())
	if err := g.SendText(context.Background(), "s", "c@s.whatsapp.net", "hi"); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatalf("unrelated grant allowed send: %v", err)
	}
}

func TestGatewaySendWithGrant(t *testing.T) {
	snd := &fakeSender{}
	g := NewGateway(plugin.Grants{plugin.PermMessageSend: true}, snd, gatewayLog())

	if err := g.SendText(context.Background(), "s1", "c@s.whatsapp.net", "hello"); err != nil {
		t.Fatal(err)
	}
	if len(snd.calls) != 1 || snd.calls[0] != "s1|c@s.whatsapp.net|hello" {
		t.Fatalf("calls = %v", snd.calls)
	}
}

func TestGatewayValidatesTarget(t *testing.T) {
	g := NewGateway(plugin.Grants{plugin.PermMessageSend: true}, &fakeSender{}, gatewayLog())

	if err := g.SendText(context.Background(), "", "c", "hi"); err == nil {
		t.Fatal("empty session accepted")
	}
	if err := g.SendText(context.Background(), "s", " ", "hi"); err == nil {
		t.Fatal("blank chat accepted")
	}
	if err := g.SendText(context.Background(), "s", "c", "   "); err == nil {
		t.Fatal("blank text accepted")
	}
	if err := g.SendText(context.Background(), "s", "c", strings.Repeat("x", 4097)); err == nil {
		t.Fatal("oversized text accepted")
	}
}

func TestGatewayNoSender(t *testing.T) {
	g := NewGateway(plugin.Grants{plugin.PermMessageSend: true}, nil, gatewayLog())
	if err := g.SendText(context.Background(), "s", "c", "hi"); !errors.Is(err, ErrCapabilityDenied) {
		t.Fatalf("err = %v", err)
	}
}

func TestGrantsOfOnlyDeclared(t *testing.T) {
	g := plugin.GrantsOf(plugin.Manifest{Permissions: []plugin.Permission{plugin.PermGroupRead}})
	if !g.Has(plugin.PermGroupRead) {
		t.Fatal("declared permission missing")
	}
	if g.Has(plugin.PermMessageSend) {
		t.Fatal("undeclared permission granted")
	}
}
