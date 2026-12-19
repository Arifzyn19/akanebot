// Package audit records privileged operations as structured, redacted events.
// An audit entry names who acted, on what, with what outcome; it never carries
// message bodies, secrets or credentials.
package audit

import (
	"context"
	"log/slog"
	"time"
)

// Action is a closed set of privileged operations.
type Action string

const (
	ActionSessionCreate     Action = "session.create"
	ActionSessionConnect    Action = "session.connect"
	ActionSessionDisconnect Action = "session.disconnect"
	ActionSessionDelete     Action = "session.delete"
	ActionMessageSend       Action = "message.send"
	ActionPluginEnable      Action = "plugin.enable"
	ActionPluginDisable     Action = "plugin.disable"
	ActionPluginReload      Action = "plugin.reload"
	ActionKeyCreate         Action = "api_key.create"
	ActionKeyRevoke         Action = "api_key.revoke"
	ActionSettingsPatch     Action = "settings.patch"
	ActionJobSchedule       Action = "job.schedule"
	ActionJobCancel         Action = "job.cancel"
)

// AllActions is the known action set, used for validation and docs.
var AllActions = []Action{
	ActionSessionCreate, ActionSessionConnect, ActionSessionDisconnect, ActionSessionDelete,
	ActionMessageSend, ActionPluginEnable, ActionPluginDisable, ActionPluginReload,
	ActionKeyCreate, ActionKeyRevoke, ActionSettingsPatch, ActionJobSchedule, ActionJobCancel,
}

// Entry is one audit record. Actor is an API key ID, "command:<sender>" or
// "startup"; Resource is an ID or JID; Detail holds short, non-sensitive
// context (counts, states) and is bounded.
type Entry struct {
	At       time.Time
	Actor    string
	Action   Action
	Resource string
	Outcome  string // ok | denied | error
	Detail   string
}

// Sink stores entries. Implementations must be safe for concurrent use.
type Sink interface {
	Record(ctx context.Context, e Entry) error
}

// Logger is the audit service: it stamps, bounds and fans out to a durable
// sink plus the structured log. Failures to persist are logged, never returned
// to the caller: an audit outage must not take the operation down, but it is
// always visible.
type Logger struct {
	sink Sink
	log  *slog.Logger
	now  func() time.Time
}

// MaxDetail bounds the free-form detail field.
const MaxDetail = 256

func New(sink Sink, log *slog.Logger) *Logger {
	if log == nil {
		log = slog.Default()
	}
	return &Logger{sink: sink, log: log, now: time.Now}
}

// Log records one entry. Empty actor becomes "unknown"; long detail is cut.
func (l *Logger) Log(ctx context.Context, e Entry) {
	if e.At.IsZero() {
		e.At = l.now().UTC()
	}
	if e.Actor == "" {
		e.Actor = "unknown"
	}
	if e.Outcome == "" {
		e.Outcome = "ok"
	}
	if len(e.Detail) > MaxDetail {
		e.Detail = e.Detail[:MaxDetail]
	}
	l.log.Info("audit", "action", e.Action, "actor", e.Actor, "resource", e.Resource, "outcome", e.Outcome)
	if l.sink != nil {
		if err := l.sink.Record(ctx, e); err != nil {
			l.log.Warn("audit record not persisted", "action", e.Action, "error", err)
		}
	}
}

// Nop is a Logger without a sink, for tests.
func Nop() *Logger { return New(nil, slog.Default()) }
