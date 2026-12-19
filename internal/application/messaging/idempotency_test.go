package messaging

import (
	"context"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/whatsapp"
)

func TestIdempotencyExpiry(t *testing.T) {
	c := newIdempotency(8, time.Minute)
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }

	calls := 0
	fn := func(context.Context) (Result, error) {
		calls++
		return Result{MessageID: "m"}, nil
	}

	if _, err := c.do(context.Background(), "k", fn); err != nil {
		t.Fatal(err)
	}
	if _, err := c.do(context.Background(), "k", fn); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 within TTL", calls)
	}

	now = now.Add(2 * time.Minute)
	if _, err := c.do(context.Background(), "k", fn); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2 after TTL", calls)
	}
}

func TestIdempotencyBounded(t *testing.T) {
	c := newIdempotency(2, time.Hour)
	fn := func(context.Context) (Result, error) { return Result{}, nil }
	for _, k := range []string{"a", "b", "c", "d"} {
		if _, err := c.do(context.Background(), k, fn); err != nil {
			t.Fatal(err)
		}
	}
	if got := c.len(); got > 2 {
		t.Fatalf("entries = %d, want <= 2", got)
	}
}

func TestMediaLimits(t *testing.T) {
	l := DefaultMediaLimits()

	if err := l.Validate(whatsapp.Media{Kind: whatsapp.MediaImage, Data: []byte{1}, MIME: "image/jpeg"}); err != nil {
		t.Fatalf("valid image rejected: %v", err)
	}
	if err := l.Validate(whatsapp.Media{Kind: whatsapp.MediaImage, Data: []byte{1}, MIME: "application/pdf"}); err == nil {
		t.Fatal("cross-kind MIME accepted")
	}
	if err := l.Validate(whatsapp.Media{Kind: whatsapp.MediaDocument, Data: []byte{1}, MIME: "application/pdf", FileName: `..\x.pdf`}); err == nil {
		t.Fatal("path traversal in file name accepted")
	}
	if err := l.Validate(whatsapp.Media{Kind: whatsapp.MediaAudio, Data: []byte{1}, MIME: "audio/ogg"}); err != nil {
		t.Fatalf("valid audio rejected: %v", err)
	}
}
