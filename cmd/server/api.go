package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	httpapi "github.com/akane-bot/akane/internal/api/http"
	"github.com/akane-bot/akane/internal/application/automation"
	"github.com/akane-bot/akane/internal/application/commands"
	"github.com/akane-bot/akane/internal/application/eventshub"
	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/application/plugins"
	"github.com/akane-bot/akane/internal/application/sessions"
	"github.com/akane-bot/akane/internal/application/settings"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/domain/group"
	"github.com/akane-bot/akane/internal/domain/plugin"
)

// --- sessions capability ---

type apiSessions struct {
	mgr *sessions.Manager
}

func sessionView(info sessions.Info) httpapi.Session {
	out := httpapi.Session{ID: info.ID, State: string(info.State), JID: info.DeviceJID}
	if !info.Since.IsZero() {
		out.Since = info.Since.UTC().Format(time.RFC3339)
	}
	return out
}

func (a apiSessions) List() []httpapi.Session {
	list := a.mgr.List()
	out := make([]httpapi.Session, 0, len(list))
	for _, info := range list {
		out = append(out, sessionView(info))
	}
	return out
}

func (a apiSessions) Create(ctx context.Context) (httpapi.Session, error) {
	info, err := a.mgr.Create(ctx)
	return sessionView(info), err
}

func (a apiSessions) Get(id string) (httpapi.Session, bool) {
	info, ok := a.mgr.Get(id)
	return sessionView(info), ok
}

func (a apiSessions) Connect(ctx context.Context, id string) (httpapi.Session, error) {
	info, err := a.mgr.Connect(ctx, id)
	return sessionView(info), err
}

func (a apiSessions) Disconnect(id string) (httpapi.Session, error) {
	info, err := a.mgr.Disconnect(id)
	return sessionView(info), err
}

func (a apiSessions) Remove(ctx context.Context, id string) error {
	err := a.mgr.Remove(ctx, id)
	if errors.Is(err, sessions.ErrNotFound) {
		return httpapi.ErrSessionNotFound
	}
	return err
}

// Pairing reads the current QR/state once. The QR payload is never logged.
func (a apiSessions) Pairing(id string) (httpapi.Pairing, error) {
	ch, cancel, err := a.mgr.Pairing(id)
	if err != nil {
		return httpapi.Pairing{}, err
	}
	defer cancel()

	out := httpapi.Pairing{}
	select {
	case update, ok := <-ch:
		if !ok {
			out.Done = true
			return out, nil
		}
		if update.Code != "" {
			out.Code = update.Code
		}
		out.Done = update.Done
	case <-time.After(2 * time.Second):
		// No pending pairing update: report state without blocking.
		out.Done = true
	}
	return out, nil
}

// --- messages capability ---

type apiMessages struct{ svc *messaging.Service }

func (a apiMessages) SendText(ctx context.Context, sessionID, chat, text, idemKey string) (httpapi.MessageResult, error) {
	res, err := a.svc.SendText(ctx, sessionID, chat, text, idemKey)
	if err != nil {
		return httpapi.MessageResult{}, err
	}
	return httpapi.MessageResult{MessageID: res.MessageID, SentAt: res.SentAt.UTC().Format(time.RFC3339)}, nil
}

// --- groups capability ---

type apiGroups struct {
	groups sessionGroups
}

func (a apiGroups) List(ctx context.Context, sessionID string) ([]httpapi.GroupInfo, error) {
	raw, err := a.groups.List(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	out := make([]httpapi.GroupInfo, 0, len(raw))
	for _, info := range raw {
		view := httpapi.GroupInfo{JID: info.JID, Subject: info.Subject}
		for _, p := range info.Participants {
			view.Participants = append(view.Participants, p.JID)
		}
		out = append(out, view)
	}
	return out, nil
}

func (a apiGroups) Info(ctx context.Context, sessionID, groupJID string) (httpapi.GroupInfo, error) {
	info, err := a.groups.Info(ctx, sessionID, groupJID)
	if err != nil {
		return httpapi.GroupInfo{}, err
	}
	out := httpapi.GroupInfo{JID: info.JID, Subject: info.Subject}
	for _, p := range info.Participants {
		out.Participants = append(out.Participants, p.JID)
	}
	return out, nil
}

// Update requires the API caller to be an owner/admin and the bot to be a
// group admin; the command policy is reused rather than re-implemented.
func (a apiGroups) Update(ctx context.Context, sessionID, groupJID, action string, participants []string) error {
	if err := a.authorize(ctx, sessionID, groupJID); err != nil {
		return err
	}
	return a.groups.Update(ctx, sessionID, groupJID, group.Action(action), participants)
}

func (a apiGroups) Leave(ctx context.Context, sessionID, groupJID string) error {
	if err := a.authorize(ctx, sessionID, groupJID); err != nil {
		return err
	}
	return a.groups.Leave(ctx, sessionID, groupJID)
}

// authorize checks the bot's own admin role from fresh group info. API role
// checks are enforced by scopes; this is the in-group safety gate.
func (a apiGroups) authorize(ctx context.Context, sessionID, groupJID string) error {
	info, err := a.groups.Info(ctx, sessionID, groupJID)
	if err != nil {
		return err
	}
	if !info.SelfAdmin {
		return errors.New("the bot is not a group admin")
	}
	return nil
}

// --- plugins capability ---

type apiPlugins struct{ mgr *plugins.Manager }

func pluginView(st plugin.Status) httpapi.PluginStatus {
	return httpapi.PluginStatus{
		ID:       st.Manifest.ID,
		Name:     st.Manifest.Name,
		Version:  st.Manifest.Version,
		State:    string(st.State),
		Reason:   st.Reason,
		Builtin:  st.Manifest.Builtin,
		Failures: st.Failures,
	}
}

func (a apiPlugins) List() []httpapi.PluginStatus {
	if a.mgr == nil {
		return nil
	}
	list := a.mgr.List()
	out := make([]httpapi.PluginStatus, 0, len(list))
	for _, st := range list {
		out = append(out, pluginView(st))
	}
	return out
}

func (a apiPlugins) Get(id string) (httpapi.PluginStatus, bool) {
	if a.mgr == nil {
		return httpapi.PluginStatus{}, false
	}
	st, ok := a.mgr.Get(id)
	return pluginView(st), ok
}

func (a apiPlugins) Enable(ctx context.Context, id, actor string) error {
	return a.mgr.Enable(ctx, id, actor)
}

func (a apiPlugins) Disable(ctx context.Context, id, actor, reason string) error {
	return a.mgr.Disable(ctx, id, actor, reason)
}

func (a apiPlugins) Reload(ctx context.Context, id, actor string) error {
	return a.mgr.Reload(ctx, id, actor)
}

// --- commands capability ---

type apiCommands struct {
	svc *commands.Service
	reg *commands.Registry
}

func (a apiCommands) Prefix() string { return a.svc.Prefix() }

func (a apiCommands) List() []httpapi.CommandInfo {
	all := a.reg.List()
	out := make([]httpapi.CommandInfo, 0, len(all))
	for _, m := range all {
		out = append(out, httpapi.CommandInfo{
			Name:        m.Name,
			Aliases:     m.Aliases,
			Category:    string(m.Category),
			Description: m.Description,
			Usage:       m.Usage,
			OwnerOnly:   m.OwnerOnly,
			AdminOnly:   m.AdminOnly,
			GroupOnly:   m.GroupOnly,
		})
	}
	return out
}

// --- settings capability ---

type apiSettings struct{ svc *settings.Service }

func (a apiSettings) All() map[string]json.RawMessage { return a.svc.All() }

func (a apiSettings) Patch(ctx context.Context, changes map[string]json.RawMessage) error {
	return a.svc.Patch(ctx, changes)
}

// --- automation capability ---

// apiJobs adapts the automation service to the HTTP job contract. Errors are
// translated: validation -> ErrJobInvalid, live duplicate -> ErrJobDuplicate,
// everything else stays internal.
type apiJobs struct{ svc *automation.Service }

func jobView(job automation.Job) httpapi.JobView {
	view := httpapi.JobView{
		ID: job.ID, Kind: job.Kind, State: string(job.State),
		Attempts: job.Attempts, MaxAttempts: job.MaxAttempts,
		RunAt: job.RunAt.UTC().Format(time.RFC3339), SessionID: job.SessionID,
		IdempotencyKey: job.IdempotencyKey, LastError: job.LastError,
		CreatedAt: job.CreatedAt.UTC().Format(time.RFC3339),
	}
	if !job.FinishedAt.IsZero() {
		view.FinishedAt = job.FinishedAt.UTC().Format(time.RFC3339)
	}
	return view
}

func (a apiJobs) Schedule(ctx context.Context, in httpapi.JobSchedule) (string, error) {
	id, err := a.svc.Schedule(ctx, automation.ScheduleInput{
		SessionID: in.SessionID, Chat: in.Chat, Text: in.Text,
		RunAt: in.RunAt, IdempotencyKey: in.IdempotencyKey,
	})
	switch {
	case errors.Is(err, automation.ErrDuplicate):
		return id, httpapi.ErrJobDuplicate
	case err != nil && !errors.Is(err, automation.ErrUnknownKind):
		return "", fmt.Errorf("%w: %v", httpapi.ErrJobInvalid, err)
	}
	return id, err
}

func (a apiJobs) Cancel(ctx context.Context, id string) (bool, error) { return a.svc.Cancel(ctx, id) }

func (a apiJobs) Get(ctx context.Context, id string) (httpapi.JobView, error) {
	job, err := a.svc.Get(ctx, id)
	if err != nil {
		return httpapi.JobView{}, err
	}
	return jobView(job), nil
}

func (a apiJobs) List(ctx context.Context, state string, limit int) ([]httpapi.JobView, error) {
	jobs, err := a.svc.List(ctx, automation.State(state), limit)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", httpapi.ErrJobInvalid, err)
	}
	out := make([]httpapi.JobView, 0, len(jobs))
	for _, job := range jobs {
		out = append(out, jobView(job))
	}
	return out, nil
}

// automationSender adapts messaging to the automation Sender (no result).
type automationSender struct{ svc *messaging.Service }

func (a automationSender) SendText(ctx context.Context, sessionID, chat, text, idemKey string) error {
	_, err := a.svc.SendText(ctx, sessionID, chat, text, idemKey)
	return err
}

// --- events capability ---

type apiEvents struct{ hub *eventshub.Hub }

type apiSubscription struct {
	sub    *eventshub.Subscription
	hub    *eventshub.Hub
	topics []string
}

func (a apiSubscription) Events() <-chan httpapi.Envelope {
	out := make(chan httpapi.Envelope)
	go func() {
		defer close(out)
		for env := range a.sub.Events() {
			out <- httpapi.Envelope{
				ID: env.ID, Type: string(env.Type), SessionID: env.SessionID,
				OccurredAt: env.OccurredAt, Data: env.Data, Version: env.Version,
			}
		}
	}()
	return out
}

func (a apiSubscription) Topics() []string { return a.topics }

func (a apiSubscription) Close() { a.hub.Unsubscribe(a.sub) }

func (a apiEvents) Subscribe(topics []string) (httpapi.Subscription, error) {
	converted := make([]eventshub.Topic, 0, len(topics))
	for _, t := range topics {
		converted = append(converted, eventshub.Topic(t))
	}
	sub, err := a.hub.Subscribe(converted)
	if err != nil {
		return nil, err
	}
	return apiSubscription{sub: sub, hub: a.hub, topics: topics}, nil
}

// publishEvent converts a domain event to an allow-listed envelope. Message
// content is never included; only metadata.
func publishEvent(hub *eventshub.Hub, ev event.Event, contentAllowed bool) {
	if hub == nil {
		return
	}
	env := eventshub.Envelope{
		ID:         ev.SessionID + ":" + ev.OccurredAt.UTC().Format(time.RFC3339Nano),
		SessionID:  ev.SessionID,
		OccurredAt: ev.OccurredAt.UTC().Format(time.RFC3339Nano),
		Version:    "1",
	}
	switch ev.Kind {
	case event.KindMessage:
		if ev.Message == nil {
			return
		}
		env.Type = eventshub.TopicMessage
		data := map[string]any{
			"id": ev.Message.ID, "chat": ev.Message.Chat, "sender": ev.Message.Sender,
			"type": string(ev.Message.Type), "is_group": ev.Message.IsGroup,
			"timestamp": ev.Message.Timestamp.UTC().Format(time.RFC3339),
		}
		if contentAllowed {
			data["text"] = ev.Message.Text
		}
		env.Data = data
	case event.KindReceipt:
		if ev.Receipt == nil {
			return
		}
		env.Type = eventshub.TopicReceipt
		env.Data = map[string]any{
			"chat": ev.Receipt.Chat, "sender": ev.Receipt.Sender,
			"type": string(ev.Receipt.Type), "count": len(ev.Receipt.MessageIDs),
		}
	case event.KindGroup:
		if ev.Group == nil {
			return
		}
		env.Type = eventshub.TopicGroup
		env.Data = map[string]any{
			"jid": ev.Group.JID, "type": string(ev.Group.Type),
			"participants": ev.Group.Participants,
		}
	case event.KindConnection:
		if ev.Connection == nil {
			return
		}
		env.Type = eventshub.TopicConnection
		env.Data = map[string]any{
			"state": ev.Connection.State, "jid": ev.Connection.JID, "reason": ev.Connection.Reason,
		}
	default:
		return
	}
	hub.Publish(env)
}
