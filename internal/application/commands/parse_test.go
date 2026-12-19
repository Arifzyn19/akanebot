package commands

import (
	"errors"
	"testing"

	"github.com/akane-bot/akane/internal/domain/command"
)

func TestParseBasics(t *testing.T) {
	cases := []struct {
		body string
		name string
		args []string
	}{
		{"!ping", "ping", nil},
		{"!say hello world", "say", []string{"hello", "world"}},
		{"!say   spaced   out  ", "say", []string{"spaced", "out"}},
		{`!say "hello world"`, "say", []string{"hello world"}},
		{`!say 'single quoted'`, "say", []string{"single quoted"}},
		{`!say "a\"b"`, "say", []string{`a"b`}},
		{`!say a\ b`, "say", []string{"a b"}},
		{`!say ""`, "say", []string{""}},
		{"!PING", "ping", nil},
		{"!  ping", "ping", nil},
	}
	for _, tc := range cases {
		got, err := Parse("!", tc.body)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.body, err)
		}
		if got.Name != tc.name {
			t.Fatalf("Parse(%q).Name = %q, want %q", tc.body, got.Name, tc.name)
		}
		if len(got.Args) != len(tc.args) {
			t.Fatalf("Parse(%q).Args = %q, want %q", tc.body, got.Args, tc.args)
		}
		for i := range tc.args {
			if got.Args[i] != tc.args[i] {
				t.Fatalf("Parse(%q).Args = %q, want %q", tc.body, got.Args, tc.args)
			}
		}
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		body string
		want error
	}{
		{"hello", command.ErrNotCommand},
		{"!", command.ErrEmptyCommand},
		{"!   ", command.ErrEmptyCommand},
		{`!say "unterminated`, command.ErrUnterminatedQuote},
		{`!say trailing\`, command.ErrBadEscape},
	}
	for _, tc := range cases {
		if _, err := Parse("!", tc.body); !errors.Is(err, tc.want) {
			t.Fatalf("Parse(%q) err = %v, want %v", tc.body, err, tc.want)
		}
	}
}

func TestParseCustomPrefix(t *testing.T) {
	if _, err := Parse("?", "?ping"); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse("?", "!ping"); !errors.Is(err, command.ErrNotCommand) {
		t.Fatalf("prefix mismatch = %v", err)
	}
	if got, err := Parse("", "!ping"); err != nil || got.Name != "ping" {
		t.Fatalf("default prefix: %+v %v", got, err)
	}
}

func TestUsageError(t *testing.T) {
	err := Usage("say <text>")
	if !errors.Is(err, command.ErrUsage) {
		t.Fatal("usage error not classified as ErrUsage")
	}
	if usage, ok := UsageOf(err); !ok || usage != "say <text>" {
		t.Fatalf("UsageOf = %q, %t", usage, ok)
	}
	if _, ok := UsageOf(errors.New("boom")); ok {
		t.Fatal("plain error reported as usage error")
	}
}
