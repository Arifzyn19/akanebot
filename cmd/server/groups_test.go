package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/akane-bot/akane/internal/application/groups"
	"github.com/akane-bot/akane/internal/application/messaging"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/domain/group"
	"github.com/akane-bot/akane/internal/whatsapp"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// fakeGroupClient implements whatsapp.Client plus GroupClient.
type fakeGroupClient struct {
	info    whatsapp.GroupInfo
	infoErr error
	updates []whatsapp.ParticipantAction
	left    bool
}

func (f *fakeGroupClient) Connect(context.Context) error { return nil }
func (f *fakeGroupClient) Disconnect()                   {}
func (f *fakeGroupClient) Close()                        {}
func (f *fakeGroupClient) Status() whatsapp.Status {
	return whatsapp.Status{State: whatsapp.StateConnected, JID: "bot@s"}
}
func (f *fakeGroupClient) JID() string                            { return "bot@s" }
func (f *fakeGroupClient) Events() <-chan whatsapp.Event          { return nil }
func (f *fakeGroupClient) Pairing() <-chan whatsapp.PairingUpdate { return nil }

func (f *fakeGroupClient) PairPhone(context.Context, string) (string, error) { return "", nil }
func (f *fakeGroupClient) SendText(context.Context, string, string) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, nil
}
func (f *fakeGroupClient) SendMedia(context.Context, string, whatsapp.Media) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, nil
}
func (f *fakeGroupClient) GetGroupInfo(context.Context, string) (whatsapp.GroupInfo, error) {
	return f.info, f.infoErr
}
func (f *fakeGroupClient) ListGroups(context.Context) ([]whatsapp.GroupInfo, error) {
	if f.infoErr != nil {
		return nil, f.infoErr
	}
	return []whatsapp.GroupInfo{f.info}, nil
}
func (f *fakeGroupClient) UpdateGroupParticipants(_ context.Context, _ string, participants []string, action whatsapp.ParticipantAction) error {
	if len(participants) == 0 {
		return errors.New("no participants")
	}
	f.updates = append(f.updates, action)
	return nil
}
func (f *fakeGroupClient) LeaveGroup(context.Context, string) error {
	f.left = true
	return nil
}

func TestSessionGroupsInfoMarksSelfAdmin(t *testing.T) {
	cl := &fakeGroupClient{info: whatsapp.GroupInfo{
		JID: "1@g.us", Subject: "g",
		Participants: []whatsapp.GroupParticipant{
			{JID: "bot@s", IsAdmin: true},
			{JID: "owner@s", IsSuperAdmin: true},
		},
	}}
	g := sessionGroups{mgr: &fakeManagerWithClient{cl: cl}}

	info, err := g.Info(context.Background(), "s1", "1@g.us")
	if err != nil {
		t.Fatal(err)
	}
	if !info.SelfAdmin || info.SelfJID != "bot@s" || len(info.Participants) != 2 {
		t.Fatalf("info = %+v", info)
	}
	if _, ok := group.ParticipantIn(info.Participants, "owner@s"); !ok {
		t.Fatal("owner missing")
	}
}

func TestSessionGroupsUnavailable(t *testing.T) {
	g := sessionGroups{mgr: &fakeManagerWithClient{}}
	if _, err := g.Info(context.Background(), "ghost", "1@g.us"); err == nil {
		t.Fatal("missing session accepted")
	}

	// A client without group methods is rejected, not panicked on.
	plain := &plainClient{}
	g = sessionGroups{mgr: &fakeManagerWithClient{cl: plain}}
	if err := g.Update(context.Background(), "s1", "1@g.us", group.ActionRemove, []string{"x@s"}); err == nil {
		t.Fatal("non-group client accepted")
	}
}

func TestSessionGroupsModerationAndLeave(t *testing.T) {
	cl := &fakeGroupClient{info: whatsapp.GroupInfo{JID: "1@g.us"}}
	g := sessionGroups{mgr: &fakeManagerWithClient{cl: cl}}

	if err := g.Update(context.Background(), "s1", "1@g.us", group.ActionPromote, []string{"a@s"}); err != nil {
		t.Fatal(err)
	}
	if len(cl.updates) != 1 || cl.updates[0] != whatsapp.ParticipantPromote {
		t.Fatalf("updates = %v", cl.updates)
	}
	if err := g.Leave(context.Background(), "s1", "1@g.us"); err != nil || !cl.left {
		t.Fatalf("leave err=%v left=%t", err, cl.left)
	}
}

func TestEventHandlerGroupNotice(t *testing.T) {
	sender := &recordingSender{}
	msg := messaging.New(sender, messaging.DefaultConfig(), quietLog())
	notifier := groups.NewNotifier(groups.Config{Welcome: "welcome {user}"}, msg, quietLog())

	h := eventHandler{messaging: msg, groups: notifier, log: quietLog()}
	ev := event.Event{
		Kind: event.KindGroup, SessionID: "s1",
		Group: &event.Group{JID: "1@g.us", Type: event.GroupJoin, Participants: []string{"a@s"}},
	}
	if err := h.Handle(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || !contains(sender.sent[0], "welcome a@s") {
		t.Fatalf("sent = %q", sender.sent)
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

type fakeManagerWithClient struct {
	cl whatsapp.Client
}

func (f *fakeManagerWithClient) Client(string) (whatsapp.Client, bool) {
	if f.cl == nil {
		return nil, false
	}
	return f.cl, true
}

// plainClient implements only whatsapp.Client, not GroupClient.
type plainClient struct{}

func (plainClient) Connect(context.Context) error          { return nil }
func (plainClient) Disconnect()                            {}
func (plainClient) Close()                                 {}
func (plainClient) Status() whatsapp.Status                { return whatsapp.Status{} }
func (plainClient) JID() string                            { return "bot@s" }
func (plainClient) Events() <-chan whatsapp.Event          { return nil }
func (plainClient) Pairing() <-chan whatsapp.PairingUpdate { return nil }

func (plainClient) PairPhone(context.Context, string) (string, error) { return "", nil }
func (plainClient) SendText(context.Context, string, string) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, nil
}
func (plainClient) SendMedia(context.Context, string, whatsapp.Media) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, nil
}
