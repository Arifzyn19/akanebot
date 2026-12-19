package commands

import (
	"testing"

	"github.com/akane-bot/akane/internal/domain/command"
)

func noopHandler(*Context) (string, error) { return "ok", nil }

func TestRegisterAndLookup(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(command.Metadata{Name: "Help", Aliases: []string{"H"}}, noopHandler); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"help", "HELP", "h"} {
		if _, ok := r.Lookup(key); !ok {
			t.Fatalf("lookup %q failed", key)
		}
	}
	if _, ok := r.Lookup("nope"); ok {
		t.Fatal("unknown name resolved")
	}
}

func TestRegisterRejectsDuplicates(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(command.Metadata{Name: "a"}, noopHandler); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(command.Metadata{Name: "a"}, noopHandler); err == nil {
		t.Fatal("duplicate name accepted")
	}
	if err := r.Register(command.Metadata{Name: "b", Aliases: []string{"a"}}, noopHandler); err == nil {
		t.Fatal("alias colliding with a name accepted")
	}
	if err := r.Register(command.Metadata{Name: ""}, noopHandler); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := r.Register(command.Metadata{Name: "c"}, nil); err == nil {
		t.Fatal("nil handler accepted")
	}
}

func TestListDedupesAndSorts(t *testing.T) {
	r := NewRegistry()
	_ = r.Register(command.Metadata{Name: "b", Aliases: []string{"bb"}, Category: command.CategoryGeneral}, noopHandler)
	_ = r.Register(command.Metadata{Name: "a", Category: command.CategoryAdmin}, noopHandler)

	list := r.List()
	if len(list) != 2 {
		t.Fatalf("list = %d entries, want 2 (aliases must not duplicate)", len(list))
	}
	if list[0].Name != "a" {
		t.Fatalf("first = %q, want a (admin category sorts first)", list[0].Name)
	}
}

func TestVisible(t *testing.T) {
	owner := command.Metadata{Name: "o", OwnerOnly: true}
	admin := command.Metadata{Name: "a", AdminOnly: true}
	plain := command.Metadata{Name: "p"}

	if Visible(owner, command.RoleAdmin) || Visible(owner, command.RoleUser) || !Visible(owner, command.RoleOwner) {
		t.Fatal("owner gating wrong")
	}
	if Visible(admin, command.RoleUser) || !Visible(admin, command.RoleAdmin) || !Visible(admin, command.RoleOwner) {
		t.Fatal("admin gating wrong")
	}
	if !Visible(plain, command.RoleUser) {
		t.Fatal("plain command hidden from user")
	}
}
