package messaging

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/akane-bot/akane/internal/whatsapp"
)

type mapSource map[string]Sender

func (m mapSource) Sender(sessionID string) (Sender, bool) {
	s, ok := m[sessionID]
	return s, ok
}

func TestSendForRoutesPerSession(t *testing.T) {
	a, b := &fakeSender{}, &fakeSender{}
	svc := NewMulti(mapSource{"a": a, "b": b}, testConfig(), testLog())

	if _, err := svc.SendText(context.Background(), "a", "1@s.whatsapp.net", "hi", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SendText(context.Background(), "b", "1@s.whatsapp.net", "hi", ""); err != nil {
		t.Fatal(err)
	}
	if a.callCount() != 1 || b.callCount() != 1 {
		t.Fatalf("calls = %d/%d, want 1/1", a.callCount(), b.callCount())
	}
}

func TestSendForUnknownSession(t *testing.T) {
	svc := NewMulti(mapSource{}, testConfig(), testLog())
	_, err := svc.SendText(context.Background(), "ghost", "1@s.whatsapp.net", "hi", "")
	if !errors.Is(err, ErrSendFailed) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "1@s.whatsapp.net") {
		t.Fatalf("error leaks chat: %v", err)
	}
}

func TestSendMediaRoutesPerSession(t *testing.T) {
	a := &fakeSender{}
	svc := NewMulti(mapSource{"a": a}, testConfig(), testLog())
	media := whatsapp.Media{Kind: whatsapp.MediaImage, Data: []byte{1}, MIME: "image/png"}
	if _, err := svc.SendMedia(context.Background(), "a", "1@s.whatsapp.net", media, ""); err != nil {
		t.Fatal(err)
	}
	if a.callCount() != 1 {
		t.Fatalf("calls = %d", a.callCount())
	}
}
