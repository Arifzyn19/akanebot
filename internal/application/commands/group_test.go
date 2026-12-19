package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/akane-bot/akane/internal/domain/command"
	"github.com/akane-bot/akane/internal/domain/event"
	"github.com/akane-bot/akane/internal/domain/group"
)

// fakeGroups is a scripted GroupService.
type fakeGroups struct {
	info group.Info
	err  error

	action       group.Action
	participants []string
	left         bool
}

func (f *fakeGroups) Info(context.Context, string, string) (group.Info, error) {
	return f.info, f.err
}

func (f *fakeGroups) Update(_ context.Context, _, _ string, action group.Action, participants []string) error {
	if f.err != nil {
		return f.err
	}
	f.action, f.participants = action, participants
	return nil
}

func (f *fakeGroups) Leave(context.Context, string, string) error {
	f.left = true
	return f.err
}

func groupInfo() group.Info {
	return group.Info{
		JID:     "123@g.us",
		Subject: "Test Group",
		SelfJID: "bot@s",
		Participants: []group.Participant{
			{JID: "bot@s", IsAdmin: true},
			{JID: "owner@s", IsSuperAdmin: true},
			{JID: "admin@s", IsAdmin: true},
			{JID: "member@s"},
		},
	}
}

func groupHarness(t *testing.T, fg *fakeGroups) *harness {
	t.Helper()
	h := newHarness(t, Config{})
	if err := RegisterGroup(h.reg); err != nil {
		t.Fatal(err)
	}
	svc := NewWithGroups(h.reg, h.role, FlagsMap{}, h.rep, fakeDiag{}, fg, Config{}, testLogger())
	h.svc = svc
	return h
}

func groupMsg(sender, text string) event.Message {
	m := textMsg("123@g.us", sender, text)
	m.IsGroup = true
	return m
}

func TestGroupInfoAndAdmins(t *testing.T) {
	fg := &fakeGroups{info: groupInfo()}
	h := groupHarness(t, fg)

	res, _ := h.svc.Handle(context.Background(), "s", groupMsg("member@s", "!ginfo"))
	if !strings.Contains(res.Text, "group: Test Group") || !strings.Contains(res.Text, "members: 4 (3 admins)") || !strings.Contains(res.Text, "bot role: admin") {
		t.Fatalf("ginfo = %q", res.Text)
	}

	res, _ = h.svc.Handle(context.Background(), "s", groupMsg("member@s", "!gadmins"))
	if !strings.Contains(res.Text, "owner@s") || !strings.Contains(res.Text, "admin@s") || strings.Contains(res.Text, "member@s") {
		t.Fatalf("gadmins = %q", res.Text)
	}
}

func TestGroupInfoSanitizesSubject(t *testing.T) {
	info := groupInfo()
	info.Subject = "evil\ninjected line"
	fg := &fakeGroups{info: info}
	h := groupHarness(t, fg)

	res, _ := h.svc.Handle(context.Background(), "s", groupMsg("member@s", "!ginfo"))
	if strings.Contains(res.Text, "\ninjected line") {
		t.Fatalf("subject injected lines: %q", res.Text)
	}
}

func TestGroupCommandsRequireGroup(t *testing.T) {
	h := groupHarness(t, &fakeGroups{info: groupInfo()})
	res, _ := h.svc.Handle(context.Background(), "s", textMsg("dm@s", "owner@s", "!ginfo"))
	if !errors.Is(res.Err, command.ErrGroupOnly) {
		t.Fatalf("err = %v", res.Err)
	}
}

func TestModerationAdminOnly(t *testing.T) {
	fg := &fakeGroups{info: groupInfo()}
	h := groupHarness(t, fg)

	res, _ := h.svc.Handle(context.Background(), "s", groupMsg("member@s", "!kick member@s"))
	if !errors.Is(res.Err, command.ErrPermissionDenied) {
		t.Fatalf("err = %v", res.Err)
	}
	if fg.participants != nil {
		t.Fatal("moderation ran for a non-admin")
	}

	res, _ = h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!kick member@s"))
	if res.Err != nil {
		t.Fatalf("admin moderation failed: %v", res.Err)
	}
	if fg.action != group.ActionRemove || len(fg.participants) != 1 || fg.participants[0] != "member@s" {
		t.Fatalf("action = %s %v", fg.action, fg.participants)
	}
}

func TestModerationGuards(t *testing.T) {
	fg := &fakeGroups{info: groupInfo()}
	h := groupHarness(t, fg)

	// Bot is not a group admin: refused before touching the server.
	notAdmin := groupInfo()
	notAdmin.Participants[0].IsAdmin = false
	fg.info = notAdmin
	res, _ := h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!kick member@s"))
	if res.Err == nil || fg.participants != nil {
		t.Fatalf("non-admin bot moderated: %+v", res)
	}

	fg.info = groupInfo()
	// Cannot target the bot itself.
	res, _ = h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!kick bot@s"))
	if res.Err == nil {
		t.Fatal("self-target accepted")
	}
	// Cannot remove the group owner.
	res, _ = h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!kick owner@s"))
	if res.Err == nil {
		t.Fatal("group owner removal accepted")
	}
	// Argument cap.
	res, _ = h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!kick a b c d e f"))
	if res.Err == nil {
		t.Fatal("oversized ban list accepted")
	}
	// Missing arguments produce usage, not a call.
	res, _ = h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!kick"))
	if res.Err == nil || fg.participants != nil {
		t.Fatalf("empty moderation = %+v", res)
	}
}

func TestLeaveOwnerOnly(t *testing.T) {
	fg := &fakeGroups{info: groupInfo()}
	h := groupHarness(t, fg)

	if _, _ = h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!leave")); fg.left {
		t.Fatal("admin made the bot leave")
	}
	res, _ := h.svc.Handle(context.Background(), "s", groupMsg("owner@s", "!leave"))
	if res.Err != nil || !fg.left {
		t.Fatalf("owner leave = %+v left=%t", res, fg.left)
	}
}

func TestGroupServiceUnavailable(t *testing.T) {
	h := newHarness(t, Config{})
	if err := RegisterGroup(h.reg); err != nil {
		t.Fatal(err)
	}
	res, _ := h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!ginfo"))
	if res.Err == nil || res.Text != "command failed." {
		t.Fatalf("missing group service = %+v", res)
	}
}

func TestGroupServiceErrorIsNotEchoed(t *testing.T) {
	fg := &fakeGroups{info: groupInfo(), err: fmt.Errorf("secret upstream detail")}
	h := groupHarness(t, fg)
	res, _ := h.svc.Handle(context.Background(), "s", groupMsg("admin@s", "!kick member@s"))
	if strings.Contains(res.Text, "secret upstream detail") {
		t.Fatalf("raw error leaked: %q", res.Text)
	}
}
