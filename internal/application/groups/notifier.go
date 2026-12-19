// Package groups reacts to group membership events with optional welcome and
// goodbye notices. It never moderates; moderation is a command.
package groups

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/domain/event"
)

// MaxListed bounds how many participants one notice names.
const MaxListed = 5

// Config holds operator-supplied templates. An empty template disables the
// notice. Placeholders: {user} (comma-separated participants), {group} (group JID).
type Config struct {
	Welcome string
	Goodbye string
}

// Notifier sends group membership notices through the messaging service, so
// per-session rate limits and retries still apply.
type Notifier struct {
	cfg Config
	msg *messaging.Service
	log *slog.Logger
}

func NewNotifier(cfg Config, msg *messaging.Service, log *slog.Logger) *Notifier {
	if log == nil {
		log = slog.Default()
	}
	return &Notifier{cfg: cfg, msg: msg, log: log}
}

// Handle processes one event. Non-group events and empty member lists are
// ignored. Errors are returned for the dispatcher to log; they never panic.
func (n *Notifier) Handle(ctx context.Context, ev event.Event) error {
	if ev.Kind != event.KindGroup || ev.Group == nil || len(ev.Group.Participants) == 0 {
		return nil
	}
	var tmpl string
	switch ev.Group.Type {
	case event.GroupJoin:
		tmpl = n.cfg.Welcome
	case event.GroupLeave:
		tmpl = n.cfg.Goodbye
	}
	if strings.TrimSpace(tmpl) == "" {
		return nil
	}

	users := ev.Group.Participants
	listed := users
	if len(listed) > MaxListed {
		listed = listed[:MaxListed]
	}
	text := strings.NewReplacer(
		"{user}", strings.Join(listed, ", "),
		"{group}", ev.Group.JID,
	).Replace(tmpl)
	if extra := len(users) - len(listed); extra > 0 {
		text += fmt.Sprintf(" (+%d more)", extra)
	}

	if _, err := n.msg.SendText(ctx, ev.SessionID, ev.Group.JID, text, ""); err != nil {
		n.log.Warn("group notice failed", "group", ev.Group.JID, "session", ev.SessionID, "error", err)
		return nil
	}
	return nil
}
