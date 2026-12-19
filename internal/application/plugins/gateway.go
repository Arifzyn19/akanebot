package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/domain/plugin"
)

// ErrCapabilityDenied is returned when a plugin calls a host capability it was
// not granted. It is never softened: callers must see the denial.
var ErrCapabilityDenied = errors.New("plugin capability denied")

// MessageSender is the narrow outbound capability exposed to plugins.
type MessageSender interface {
	SendText(ctx context.Context, sessionID, chat, text, idemKey string) (messaging.Result, error)
}

// Gateway exposes capability-scoped host calls. Every call re-checks grants;
// nothing else from the host is reachable.
type Gateway struct {
	grants plugin.Grants
	sender MessageSender
	log    *slog.Logger
}

func NewGateway(grants plugin.Grants, sender MessageSender, log *slog.Logger) *Gateway {
	if log == nil {
		log = slog.Default()
	}
	return &Gateway{grants: grants, sender: sender, log: log}
}

// SendText forwards a plugin-initiated message when message.send is granted.
func (g *Gateway) SendText(ctx context.Context, sessionID, chat, text string) error {
	if !g.grants.Has(plugin.PermMessageSend) {
		return fmt.Errorf("%w: message.send", ErrCapabilityDenied)
	}
	if g.sender == nil {
		return fmt.Errorf("%w: no sender", ErrCapabilityDenied)
	}
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(chat) == "" {
		return fmt.Errorf("invalid target")
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("text must not be blank")
	}
	if n := utf8.RuneCountInString(text); n > 4096 {
		return fmt.Errorf("text must be 1-4096 characters")
	}
	_, err := g.sender.SendText(ctx, sessionID, chat, text, "")
	return err
}
