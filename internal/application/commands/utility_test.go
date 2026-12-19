package commands

import (
	"context"
	"strings"
	"testing"
)

func utilityHarness(t *testing.T) *Service {
	t.Helper()
	reg := NewRegistry()
	if err := RegisterUtility(reg); err != nil {
		t.Fatal(err)
	}
	return New(reg, nil, nil, &fakeReplier{}, nil, Config{}, testLogger())
}

func TestTimeCommand(t *testing.T) {
	svc := utilityHarness(t)
	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "u", "!time"))
	if !strings.Contains(res.Text, "server time:") || !strings.Contains(res.Text, "unix") {
		t.Fatalf("time = %q", res.Text)
	}

	res, _ = svc.Handle(context.Background(), "s", textMsg("c", "u2", "!time 0"))
	if !strings.Contains(res.Text, "1970-01-01T00:00:00Z") {
		t.Fatalf("epoch = %q", res.Text)
	}

	res, _ = svc.Handle(context.Background(), "s", textMsg("c", "u3", "!time notanumber"))
	if res.Err == nil {
		t.Fatal("bad timestamp accepted")
	}
	res, _ = svc.Handle(context.Background(), "s", textMsg("c", "u4", "!time 1 2"))
	if res.Err == nil {
		t.Fatal("extra args accepted")
	}
}

func TestLenCommand(t *testing.T) {
	svc := utilityHarness(t)
	res, _ := svc.Handle(context.Background(), "s", textMsg("c", "u", "!len héllo"))
	if !strings.Contains(res.Text, "5 characters, 6 bytes") {
		t.Fatalf("len = %q", res.Text)
	}
	res, _ = svc.Handle(context.Background(), "s", textMsg("c", "u2", "!len"))
	if res.Err == nil {
		t.Fatal("missing text accepted")
	}
}
