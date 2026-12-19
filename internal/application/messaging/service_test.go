package messaging

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/whatsapp"
)

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func testConfig() Config {
	c := DefaultConfig()
	c.Rate = 1000
	c.Burst = 1000
	c.MaxAttempts = 3
	c.RetryBase = time.Millisecond
	c.RetryMax = 2 * time.Millisecond
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

// fakeSender is a scripted Sender.
type fakeSender struct {
	mu       sync.Mutex
	calls    int
	inFlight int
	maxSeen  int
	fn       func(ctx context.Context, call int) (whatsapp.SendResult, error)
	block    chan struct{}
}

func (f *fakeSender) do(ctx context.Context) (whatsapp.SendResult, error) {
	f.mu.Lock()
	f.calls++
	call := f.calls
	f.inFlight++
	if f.inFlight > f.maxSeen {
		f.maxSeen = f.inFlight
	}
	block := f.block
	fn := f.fn
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		f.inFlight--
		f.mu.Unlock()
	}()

	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return whatsapp.SendResult{}, ctx.Err()
		}
	}
	if fn != nil {
		return fn(ctx, call)
	}
	return whatsapp.SendResult{ID: "ok"}, nil
}

func (f *fakeSender) SendText(ctx context.Context, _, _ string) (whatsapp.SendResult, error) {
	return f.do(ctx)
}

func (f *fakeSender) SendMedia(ctx context.Context, _ string, _ whatsapp.Media) (whatsapp.SendResult, error) {
	return f.do(ctx)
}

func (f *fakeSender) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type netErr struct{}

func (netErr) Error() string   { return "connection reset by peer" }
func (netErr) Timeout() bool   { return false }
func (netErr) Temporary() bool { return true }

func TestSendTextValidation(t *testing.T) {
	svc := New(&fakeSender{}, testConfig(), testLog())
	if _, err := svc.SendText(context.Background(), "s", "", "hi", ""); !errors.Is(err, ErrInvalidChat) {
		t.Fatalf("empty chat = %v", err)
	}
	if _, err := svc.SendText(context.Background(), "s", "1@s.whatsapp.net", "", ""); !errors.Is(err, ErrInvalidText) {
		t.Fatalf("empty text = %v", err)
	}
}

func TestSendMediaValidation(t *testing.T) {
	svc := New(&fakeSender{}, testConfig(), testLog())
	chat := "1@s.whatsapp.net"

	cases := map[string]whatsapp.Media{
		"empty":        {Kind: whatsapp.MediaImage, MIME: "image/png"},
		"bad kind":     {Kind: "sticker", Data: []byte{1}, MIME: "image/png"},
		"bad mime":     {Kind: whatsapp.MediaImage, Data: []byte{1}, MIME: "image/tiff"},
		"missing mime": {Kind: whatsapp.MediaImage, Data: []byte{1}},
		"too big":      {Kind: whatsapp.MediaImage, Data: make([]byte, 5<<20+1), MIME: "image/png"},
		"doc path":     {Kind: whatsapp.MediaDocument, Data: []byte{1}, MIME: "application/pdf", FileName: "../evil.pdf"},
	}
	for name, media := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.SendMedia(context.Background(), "s", chat, media, ""); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	good := whatsapp.Media{Kind: whatsapp.MediaImage, Data: []byte{1}, MIME: "image/png"}
	if _, err := svc.SendMedia(context.Background(), "s", chat, good, ""); err != nil {
		t.Fatalf("valid media rejected: %v", err)
	}
}

func TestRetriesTransientThenSucceeds(t *testing.T) {
	sender := &fakeSender{fn: func(_ context.Context, call int) (whatsapp.SendResult, error) {
		if call < 3 {
			return whatsapp.SendResult{}, netErr{}
		}
		return whatsapp.SendResult{ID: "sent"}, nil
	}}
	svc := New(sender, testConfig(), testLog())

	res, err := svc.SendText(context.Background(), "s", "1@s.whatsapp.net", "hi", "")
	if err != nil {
		t.Fatal(err)
	}
	if res.MessageID != "sent" {
		t.Fatalf("result = %+v", res)
	}
	if got := sender.callCount(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
}

func TestDoesNotRetryPermanentError(t *testing.T) {
	sender := &fakeSender{fn: func(context.Context, int) (whatsapp.SendResult, error) {
		return whatsapp.SendResult{}, errors.New("recipient +6281234567890 blocked you (server stack: secret)")
	}}
	svc := New(sender, testConfig(), testLog())

	_, err := svc.SendText(context.Background(), "s", "1@s.whatsapp.net", "hi", "")
	if !errors.Is(err, ErrSendFailed) {
		t.Fatalf("err = %v, want ErrSendFailed", err)
	}
	if strings.Contains(err.Error(), "6281234567890") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error leaks library detail: %v", err)
	}
	if got := sender.callCount(); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

func TestRetriesExhausted(t *testing.T) {
	sender := &fakeSender{fn: func(context.Context, int) (whatsapp.SendResult, error) {
		return whatsapp.SendResult{}, netErr{}
	}}
	svc := New(sender, testConfig(), testLog())

	if _, err := svc.SendText(context.Background(), "s", "1@s.whatsapp.net", "hi", ""); !errors.Is(err, ErrSendFailed) {
		t.Fatalf("err = %v", err)
	}
	if got := sender.callCount(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
}

func TestIdempotencyDedupesConcurrentSends(t *testing.T) {
	release := make(chan struct{})
	sender := &fakeSender{block: release, fn: func(context.Context, int) (whatsapp.SendResult, error) {
		return whatsapp.SendResult{ID: "once"}, nil
	}}
	svc := New(sender, testConfig(), testLog())

	var wg sync.WaitGroup
	results := make([]Result, 4)
	errs := make([]error, 4)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = svc.SendText(context.Background(), "s", "1@s.whatsapp.net", "hi", "key-1")
		}(i)
	}

	deadline := time.Now().Add(2 * time.Second)
	for sender.callCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(release)
	wg.Wait()

	if got := sender.callCount(); got != 1 {
		t.Fatalf("sender called %d times, want 1", got)
	}
	for i := range results {
		if errs[i] != nil || results[i].MessageID != "once" {
			t.Fatalf("caller %d: %+v %v", i, results[i], errs[i])
		}
	}
}

func TestPerSessionConcurrencyCap(t *testing.T) {
	release := make(chan struct{})
	sender := &fakeSender{block: release}
	cfg := testConfig()
	cfg.MaxConcurrent = 1
	svc := New(sender, cfg, testLog())

	done := make(chan struct{}, 2)
	go func() {
		_, _ = svc.SendText(context.Background(), "s1", "1@s.whatsapp.net", "a", "")
		done <- struct{}{}
	}()
	go func() {
		_, _ = svc.SendText(context.Background(), "s1", "1@s.whatsapp.net", "b", "")
		done <- struct{}{}
	}()

	// Give both a chance to run; only one may reach the sender.
	time.Sleep(20 * time.Millisecond)
	sender.mu.Lock()
	inFlight := sender.inFlight
	sender.mu.Unlock()
	if inFlight != 1 {
		t.Fatalf("in flight = %d, want 1", inFlight)
	}
	close(release)
	<-done
	<-done
}

func TestSessionsAreIsolated(t *testing.T) {
	release := make(chan struct{})
	sender := &fakeSender{block: release}
	cfg := testConfig()
	cfg.MaxConcurrent = 1
	svc := New(sender, cfg, testLog())

	go func() { _, _ = svc.SendText(context.Background(), "busy", "1@s.whatsapp.net", "a", "") }()
	time.Sleep(10 * time.Millisecond)

	// The other session must not queue behind the busy one.
	done := make(chan error, 1)
	go func() {
		_, err := svc.SendText(context.Background(), "free", "1@s.whatsapp.net", "b", "")
		done <- err
	}()

	// Free session is also blocked only by the sender's block channel; release
	// one and verify both complete.
	select {
	case err := <-done:
		t.Fatalf("unexpected early completion: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	if got := sender.callCount(); got != 2 {
		t.Fatalf("both sessions should reach the sender, calls = %d", got)
	}
	close(release)
	<-done
}

func TestSendHonorsContextCancellation(t *testing.T) {
	sender := &fakeSender{block: make(chan struct{})}
	svc := New(sender, testConfig(), testLog())

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := svc.SendText(ctx, "s", "1@s.whatsapp.net", "hi", ""); err == nil {
		t.Fatal("expected context error")
	}
}

func TestBackoffDelay(t *testing.T) {
	base, max := time.Second, 8*time.Second
	for attempt, want := range map[int]time.Duration{1: base, 2: 2 * base, 3: 4 * base, 4: max, 10: max} {
		if got := backoffDelay(base, max, attempt); got != want {
			t.Fatalf("backoffDelay(%d) = %v, want %v", attempt, got, want)
		}
	}
}
