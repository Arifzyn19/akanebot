package whatsapp

import (
	"errors"
	"testing"
)

func TestParseGroupJIDRules(t *testing.T) {
	if _, err := parseGroupJID("123@g.us"); err != nil {
		t.Fatalf("valid group rejected: %v", err)
	}
	if _, err := parseGroupJID("123@s.whatsapp.net"); !errors.Is(err, ErrNotGroup) {
		t.Fatalf("direct chat err = %v, want ErrNotGroup", err)
	}
	if _, err := parseGroupJID("not-a-jid"); err == nil {
		t.Fatal("garbage JID accepted")
	}
}

func TestParseParticipantRules(t *testing.T) {
	if _, err := parseParticipant("628@s.whatsapp.net"); err != nil {
		t.Fatalf("valid participant rejected: %v", err)
	}
	for _, bad := range []string{"", "nope", "@s.whatsapp.net"} {
		if _, err := parseParticipant(bad); err == nil {
			t.Fatalf("participant %q accepted", bad)
		}
	}
}

func TestParticipantChangeMapping(t *testing.T) {
	for action, want := range map[ParticipantAction]string{
		ParticipantAdd:     "add",
		ParticipantRemove:  "remove",
		ParticipantPromote: "promote",
		ParticipantDemote:  "demote",
	} {
		got, err := participantChange(action)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("%s = %q, want %q", action, got, want)
		}
	}
	if _, err := participantChange("ban"); err == nil {
		t.Fatal("unknown action accepted")
	}
}
