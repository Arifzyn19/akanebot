package events

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/domain/event"
)

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func testEvent() event.Event { return event.Event{Kind: event.KindConnection, SessionID: "s"} }

func TestProcessesAll(t *testing.T) {
	var count atomic.Int64
	d := New(Config{QueueSize: 8, Workers: 2}, testLog(), func(context.Context, event.Event) error {
		count.Add(1)
		return nil
	})
	d.Start(context.Background())

	ctx := context.Background()
	for i := 0; i < 8; i++ {
		if err := d.Publish(ctx, testEvent()); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if got := count.Load(); got != 8 {
		t.Fatalf("processed = %d, want 8", got)
	}
	if got := d.Stats().Processed; got != 8 {
		t.Fatalf("stats processed = %d, want 8", got)
	}
}

func TestQueueSaturationBlocksUntilCtx(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)

	d := New(Config{QueueSize: 1, Workers: 1}, testLog(), func(context.Context, event.Event) error {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return nil
	})
	d.Start(context.Background())

	if err := d.Publish(context.Background(), testEvent()); err != nil { // in flight
		t.Fatal(err)
	}
	<-started
	if err := d.Publish(context.Background(), testEvent()); err != nil { // fills queue
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := d.Publish(ctx, testEvent()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Publish on full queue = %v, want deadline exceeded", err)
	}
	if err := d.TryPublish(testEvent()); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("TryPublish on full queue = %v, want ErrQueueFull", err)
	}
}

func TestCloseDrainsQueue(t *testing.T) {
	var got atomic.Int64
	d := New(Config{QueueSize: 16, Workers: 1}, testLog(), func(context.Context, event.Event) error {
		time.Sleep(time.Millisecond)
		got.Add(1)
		return nil
	})
	d.Start(context.Background())

	for i := 0; i < 10; i++ {
		if err := d.Publish(context.Background(), testEvent()); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got.Load() != 10 {
		t.Fatalf("drained %d events, want 10", got.Load())
	}
	if err := d.Publish(context.Background(), testEvent()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Publish after Close = %v, want ErrClosed", err)
	}
}

func TestCancellationStopsWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	defer close(release)

	d := New(Config{QueueSize: 4, Workers: 2}, testLog(), func(context.Context, event.Event) error {
		<-release
		return nil
	})
	d.Start(ctx)

	if err := d.Publish(context.Background(), testEvent()); err != nil {
		t.Fatal(err)
	}
	cancel()

	if err := d.Publish(context.Background(), testEvent()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Publish after cancel = %v, want ErrClosed", err)
	}
	if err := d.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestHandlerErrorsAreCountedNotFatal(t *testing.T) {
	var calls atomic.Int64
	d := New(Config{QueueSize: 4, Workers: 1}, testLog(), func(_ context.Context, ev event.Event) error {
		if calls.Add(1) == 1 {
			return errors.New("boom")
		}
		return nil
	})
	d.Start(context.Background())

	for i := 0; i < 2; i++ {
		if err := d.Publish(context.Background(), testEvent()); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := d.Stats()
	if st.Failed != 1 || st.Processed != 1 {
		t.Fatalf("stats = %+v, want 1 failed and 1 processed", st)
	}
}
