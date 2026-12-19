package main

import (
	"context"
	"log/slog"
	"runtime"
	"time"

	"github.com/akane-bot/akane/internal/application/commands"
	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/application/sessions"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/infrastructure/postgres"
	"github.com/akane-bot/akane/internal/version"
	"github.com/jackc/pgx/v5/pgxpool"
)

// eventHandler is the dispatcher sink: optional metadata persistence, then
// command dispatch and reply. Recorder and commands may be nil (disabled).
type eventHandler struct {
	recorder  *postgres.MessageRecorder
	commands  *commands.Service
	messaging *messaging.Service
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
			if _, err := h.messaging.SendText(ctx, ev.SessionID, ev.Message.Chat, res.Text, ""); err != nil {
				h.log.Warn("command reply failed", "command", res.Command, "session", ev.SessionID, "error", err)
			}
		}
	}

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
