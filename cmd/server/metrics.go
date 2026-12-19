package main

import (
	"time"

	httpapi "github.com/akane-bot/akane/internal/api/http"
	"github.com/akane-bot/akane/internal/application/automation"
	"github.com/akane-bot/akane/internal/application/events"
	"github.com/akane-bot/akane/internal/application/eventshub"
	"github.com/akane-bot/akane/internal/application/plugins"
	"github.com/akane-bot/akane/internal/application/sessions"
)

// serverMetrics assembles aggregate counters for GET /metrics. Every value is
// a count or a state name; nothing here can carry message content or secrets.
type serverMetrics struct {
	started    time.Time
	sessions   *sessions.Manager
	dispatcher func() events.Stats
	jobs       *automation.Scheduler
	plugins    *plugins.Manager
	hub        *eventshub.Hub
}

func (m serverMetrics) Metrics() httpapi.Metrics {
	out := httpapi.Metrics{StartedAt: m.started}
	if m.sessions != nil {
		total, connected := m.sessions.Counts()
		out.Sessions = map[string]int{"total": total, "connected": connected}
	}
	if m.dispatcher != nil {
		st := m.dispatcher()
		out.Dispatcher = httpapi.Counters{
			"queued": uint64(st.Queued), "processed": st.Processed,
			"failed": st.Failed, "rejected": st.Rejected,
		}
	}
	if m.jobs != nil {
		st := m.jobs.Stats()
		out.Jobs = httpapi.Counters{
			"running": uint64(st.Running), "processed": st.Processed,
			"succeeded": st.Succeeded, "failed": st.Failed,
			"retried": st.Retried, "canceled": st.Canceled,
		}
	}
	if m.plugins != nil {
		states := map[string]int{}
		for _, st := range m.plugins.List() {
			states[string(st.State)]++
		}
		out.Plugins = states
	}
	if m.hub != nil {
		out.WebSocketClients = m.hub.Count()
	}
	return out
}
