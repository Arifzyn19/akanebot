package main

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"time"

	"github.com/akane-bot/akane/internal/application/commands"
	"github.com/akane-bot/akane/internal/application/eventshub"
	"github.com/akane-bot/akane/internal/application/groups"
	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/application/sessions"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/domain/group"
	"github.com/akane-bot/akane/internal/infrastructure/postgres"
	"github.com/akane-bot/akane/internal/version"
	"github.com/akane-bot/akane/internal/whatsapp"
	"github.com/jackc/pgx/v5/pgxpool"
)

// eventHandler is the dispatcher sink: optional metadata persistence, then
// command dispatch and reply. Recorder and commands may be nil (disabled).
type eventHandler struct {
	recorder  *postgres.MessageRecorder
	commands  *commands.Service
	messaging *messaging.Service
	groups    *groups.Notifier
	hub       *eventshub.Hub
	content   bool
	log       *slog.Logger
}

func (h eventHandler) Handle(ctx context.Context, ev event.Event) error {
	if h.recorder != nil && ev.Kind == event.KindMessage && ev.Message != nil {
		if err := h.recorder.Record(ctx, postgres.MessageMetadata{
			SessionID:   ev.SessionID,
			MessageID:   ev.Message.ID,
			Direction:   "inbound",
			ChatJID:     ev.Message.Chat,
			SenderJID:   ev.Message.Sender,
			MessageType: string(ev.Message.Type),
			OccurredAt:  ev.OccurredAt,
		}); err != nil {
			return err
		}
	}

	if h.commands != nil && h.messaging != nil && ev.Kind == event.KindMessage && ev.Message != nil {
		res, err := h.commands.Handle(ctx, ev.SessionID, *ev.Message)
		if err != nil {
			return err
		}
		if res.Handled && res.Text != "" {
			// Quote the message the command answers so the chat shows the context.
			if _, err := h.messaging.SendTextQuoted(ctx, ev.SessionID, ev.Message.Chat, res.Text, whatsapp.Quote{
				ID: ev.Message.ID, Chat: ev.Message.Chat, Sender: ev.Message.Sender,
			}); err != nil {
				h.log.Warn("command reply failed", "command", res.Command, "session", ev.SessionID, "error", err)
			}
		}
	}

	if h.groups != nil {
		if err := h.groups.Handle(ctx, ev); err != nil {
			h.log.Warn("group notice failed", "session", ev.SessionID, "error", err)
		}
	}
	publishEvent(h.hub, ev, h.content)

	h.log.Debug("event", "kind", ev.Kind, "session", ev.SessionID)
	return nil
}

// sessionSender resolves the outbound sender for a session. It satisfies
// messaging.Source.
type sessionSender struct {
	mgr *sessions.Manager
}

func (s sessionSender) Sender(sessionID string) (messaging.Sender, bool) {
	c, ok := s.mgr.Client(sessionID)
	if !ok {
		return nil, false
	}
	return c, true
}

// commandReplier adapts the messaging service to the command reply capability.
type commandReplier struct {
	svc *messaging.Service
}

func (r commandReplier) Reply(ctx context.Context, sessionID, chat, text string) error {
	_, err := r.svc.SendText(ctx, sessionID, chat, text, "")
	return err
}

// ReplyQuoted quotes the message the command answers; the service falls back
// to a plain send when the transport cannot quote.
func (r commandReplier) ReplyQuoted(ctx context.Context, sessionID, chat, text, quoteID, quoteSender string) error {
	_, err := r.svc.SendTextQuoted(ctx, sessionID, chat, text, whatsapp.Quote{
		ID: quoteID, Chat: chat, Sender: quoteSender,
	})
	return err
}

// clientResolver is the narrow session accessor group commands need.
type clientResolver interface {
	Client(id string) (whatsapp.Client, bool)
}

// sessionGroups adapts the per-session adapter to the command group capability.
// Only the narrow GroupClient methods are reachable; transport internals are not.
type sessionGroups struct {
	mgr clientResolver
}

func (g sessionGroups) client(sessionID string) (whatsapp.GroupClient, string, error) {
	c, ok := g.mgr.Client(sessionID)
	if !ok {
		return nil, "", fmt.Errorf("session %s is not available", sessionID)
	}
	gc, ok := c.(whatsapp.GroupClient)
	if !ok {
		return nil, "", fmt.Errorf("session %s does not support group operations", sessionID)
	}
	return gc, c.JID(), nil
}

func (g sessionGroups) List(ctx context.Context, sessionID string) ([]group.Info, error) {
	gc, selfJID, err := g.client(sessionID)
	if err != nil {
		return nil, err
	}
	raw, err := gc.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]group.Info, 0, len(raw))
	for _, info := range raw {
		view := group.Info{JID: info.JID, Subject: info.Subject, SelfJID: selfJID}
		for _, p := range info.Participants {
			view.Participants = append(view.Participants, group.Participant{JID: p.JID, IsAdmin: p.IsAdmin, IsSuperAdmin: p.IsSuperAdmin})
			if p.JID == selfJID && (p.IsAdmin || p.IsSuperAdmin) {
				view.SelfAdmin = true
			}
		}
		out = append(out, view)
	}
	return out, nil
}

func (g sessionGroups) Info(ctx context.Context, sessionID, chat string) (group.Info, error) {
	gc, selfJID, err := g.client(sessionID)
	if err != nil {
		return group.Info{}, err
	}
	raw, err := gc.GetGroupInfo(ctx, chat)
	if err != nil {
		return group.Info{}, err
	}

	info := group.Info{JID: raw.JID, Subject: raw.Subject, SelfJID: selfJID}
	info.Participants = make([]group.Participant, 0, len(raw.Participants))
	for _, p := range raw.Participants {
		info.Participants = append(info.Participants, group.Participant{
			JID: p.JID, IsAdmin: p.IsAdmin, IsSuperAdmin: p.IsSuperAdmin,
		})
		if p.JID == selfJID && (p.IsAdmin || p.IsSuperAdmin) {
			info.SelfAdmin = true
		}
	}
	return info, nil
}

func (g sessionGroups) Update(ctx context.Context, sessionID, chat string, action group.Action, participants []string) error {
	gc, _, err := g.client(sessionID)
	if err != nil {
		return err
	}
	return gc.UpdateGroupParticipants(ctx, chat, participants, whatsapp.ParticipantAction(action))
}

func (g sessionGroups) Leave(ctx context.Context, sessionID, chat string) error {
	gc, _, err := g.client(sessionID)
	if err != nil {
		return err
	}
	return gc.LeaveGroup(ctx, chat)
}

// runtimeDiagnostics exposes read-only status to commands.
type runtimeDiagnostics struct {
	started time.Time
	manager *sessions.Manager
	pool    *pgxpool.Pool
	stats   func() statusStats
}

// statusStats avoids importing the dispatcher type here; the closure maps it.
type statusStats struct {
	Queued    int
	Processed uint64
	Failed    uint64
	Rejected  uint64
}

func (d runtimeDiagnostics) Sessions() []commands.SessionInfo {
	list := d.manager.List()
	out := make([]commands.SessionInfo, 0, len(list))
	for _, in := range list {
		out = append(out, commands.SessionInfo{ID: in.ID, State: string(in.State), JID: in.DeviceJID})
	}
	return out
}

func (d runtimeDiagnostics) Snapshot() commands.Status {
	sessions, connected := d.manager.Counts()

	dbOK := false
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := d.pool.Ping(ctx); err == nil {
		dbOK = true
	}

	st := commands.Status{
		Version:   version.String(),
		Build:     version.Commit,
		Uptime:    time.Since(d.started),
		Sessions:  sessions,
		Connected: connected,
		DBOK:      dbOK,
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	st.Goroutines = runtime.NumGoroutine()
	st.HeapBytes = mem.HeapAlloc
	if d.stats != nil {
		s := d.stats()
		st.Queued, st.Processed, st.Failed, st.Dropped = s.Queued, s.Processed, s.Failed, s.Rejected
	}
	return st
}
