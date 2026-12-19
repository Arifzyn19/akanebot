package commands

import (
	"context"
	"strings"
	"testing"
)

type fakeLister struct {
	fakeDiag
	list []SessionInfo
}

func (f fakeLister) Sessions() []SessionInfo { return f.list }

func TestSessionsOwnerOnly(t *testing.T) {
	reg := NewRegistry()
	if err := RegisterOwner(reg); err != nil {
		t.Fatal(err)
	}
	diag := fakeLister{
		list: []SessionInfo{{ID: "s1", State: "connected", JID: "1@s"}, {ID: "s2", State: "disconnected"}},
	}
	svc := New(reg, NewRoles([]string{"owner@s"}, nil), nil, &fakeReplier{}, diag, Config{}, testLogger())

	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "u", "!sessions"))
	if strings.Contains(res.Text, "s1") {
		t.Fatalf("non-owner saw sessions: %q", res.Text)
	}

	res, _ = svc.Handle(context.Background(), "s", textMsg("c", "owner@s", "!sessions"))
	for _, want := range []string{"2 session(s)", "s1: connected (1@s)", "s2: disconnected"} {
		if !strings.Contains(res.Text, want) {
			t.Fatalf("sessions %q missing %q", res.Text, want)
		}
	}
}

func TestSessionsWithoutLister(t *testing.T) {
	reg := NewRegistry()
	if err := RegisterOwner(reg); err != nil {
		t.Fatal(err)
	}
	svc := New(reg, NewRoles([]string{"owner@s"}, nil), nil, nil, fakeDiag{}, Config{}, testLogger())
	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "owner@s", "!sessions"))
	if !strings.Contains(res.Text, "unavailable") {
		t.Fatalf("text = %q", res.Text)
	}
}
