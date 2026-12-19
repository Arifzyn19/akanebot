// Package events dispatches normalized domain events to bounded worker queues.
package events

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/akane-bot/akane/internal/domain/event"
)

var (
	ErrClosed    = errors.New("dispatcher closed")
	ErrQueueFull = errors.New("dispatcher queue full")
)

// Handler processes one event. Returning an error is logged and counted; it
// does not stop the dispatcher.
type Handler func(ctx context.Context, ev event.Event) error

// Config sizes the pipeline. Zero values get defaults.
type Config struct {
	QueueSize int
	Workers   int
}

func (c Config) withDefaults() Config {
	if c.QueueSize <= 0 {
		c.QueueSize = 256
	}
	if c.Workers <= 0 {
		c.Workers = 4
	}
	return c
}

// Stats is a snapshot of dispatcher counters.
type Stats struct {
	Queued    int
	Processed uint64
	Failed    uint64
	Rejected  uint64
}

// Dispatcher is a bounded queue with a fixed worker pool.
type Dispatcher struct {
	cfg     Config
	log     *slog.Logger
	handler Handler

	queue chan event.Event
	ctx   context.Context
	wg    sync.WaitGroup

	// senders guards queue closure against in-flight sends.
	senders sync.RWMutex
	closed  atomic.Bool
	started atomic.Bool

	processed atomic.Uint64
	failed    atomic.Uint64
	rejected  atomic.Uint64
}

func New(cfg Config, log *slog.Logger, handler Handler) *Dispatcher {
	if log == nil {
		log = slog.Default()
	}
	if handler == nil {
		handler = func(context.Context, event.Event) error { return nil }
	}
	cfg = cfg.withDefaults()
	return &Dispatcher{
		cfg:     cfg,
		log:     log,
		handler: handler,
		queue:   make(chan event.Event, cfg.QueueSize),
	}
}

// Start launches workers bound to parent. Cancelling parent stops them.
func (d *Dispatcher) Start(parent context.Context) {
	if !d.started.CompareAndSwap(false, true) {
		return
	}
	d.ctx = parent
	for i := 0; i < d.cfg.Workers; i++ {
		d.wg.Add(1)
		go d.worker()
	}
}

func (d *Dispatcher) worker() {
	defer d.wg.Done()
	for {
		select {
		case <-d.ctx.Done():
			return
		case ev, ok := <-d.queue:
			if !ok {
				return
			}
			if err := d.handler(d.ctx, ev); err != nil {
				d.failed.Add(1)
				d.log.Warn("event handler failed", "kind", ev.Kind, "session", ev.SessionID, "error", err)
				continue
			}
			d.processed.Add(1)
		}
	}
}

// Publish enqueues ev, blocking while the queue is full until space or ctx ends.
func (d *Dispatcher) Publish(ctx context.Context, ev event.Event) error {
	d.senders.RLock()
	defer d.senders.RUnlock()

	if d.closed.Load() || (d.ctx != nil && d.ctx.Err() != nil) {
		d.rejected.Add(1)
		return ErrClosed
	}
	select {
	case d.queue <- ev:
		return nil
	case <-ctx.Done():
		d.rejected.Add(1)
		return ctx.Err()
	case <-d.ctx.Done():
		d.rejected.Add(1)
		return ErrClosed
	}
}

// TryPublish enqueues ev without blocking; it returns ErrQueueFull when the
// queue is saturated. Safe to call from event producers that must not stall.
func (d *Dispatcher) TryPublish(ev event.Event) error {
	d.senders.RLock()
	defer d.senders.RUnlock()

	if d.closed.Load() || (d.ctx != nil && d.ctx.Err() != nil) {
		d.rejected.Add(1)
		return ErrClosed
	}
	select {
	case d.queue <- ev:
		return nil
	default:
		d.rejected.Add(1)
		return ErrQueueFull
	}
}

// Close stops accepting events, drains the queue, and waits for workers.
// It returns ctx.Err() if the drain does not finish in time.
func (d *Dispatcher) Close(ctx context.Context) error {
	if !d.closed.CompareAndSwap(false, true) {
		return nil
	}
	d.senders.Lock()
	close(d.queue)
	d.senders.Unlock()

	done := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-d.ctx.Done():
		// Parent cancelled: workers are stopping; do not block shutdown on a
		// handler that ignores cancellation.
		return nil
	}
}

func (d *Dispatcher) Stats() Stats {
	return Stats{
		Queued:    len(d.queue),
		Processed: d.processed.Load(),
		Failed:    d.failed.Load(),
		Rejected:  d.rejected.Load(),
	}
}
