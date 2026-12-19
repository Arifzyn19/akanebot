package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types/events"
)

// ErrPairingTimeout is returned when WhatsApp stops offering QR codes.
var ErrPairingTimeout = errors.New("pairing timed out")

// ErrPairingEnded means this adapter already finished a pairing attempt.
// Create a new client to pair again; adapters are single-attempt for pairing.
var ErrPairingEnded = errors.New("pairing already ended for this client")

// ErrClosed means Close was called; the adapter is not reusable.
var ErrClosed = errors.New("client closed")

const (
	eventBuffer   = 32
	pairingBuffer = 16
)

type stateTracker struct {
	mu sync.RWMutex
	st Status
}

func (t *stateTracker) set(state State, jid, reason string) Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.st = Status{State: state, JID: jid, Since: time.Now(), Reason: reason}
	return t.st
}

func (t *stateTracker) get() Status {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.st
}

// Adapter is the only type that talks to whatsmeow.
type Adapter struct {
	cli       *whatsmeow.Client
	log       *slog.Logger
	handlerID uint32
	st        stateTracker

	events  chan Event
	pairing chan PairingUpdate

	connectMu    sync.Mutex
	pairingClose sync.Once
	pairingEnded atomic.Bool
	closed       atomic.Bool
	dropped      atomic.Uint64
}

func newAdapter(cli *whatsmeow.Client, log *slog.Logger) *Adapter {
	a := &Adapter{
		cli:     cli,
		log:     log,
		events:  make(chan Event, eventBuffer),
		pairing: make(chan PairingUpdate, pairingBuffer),
	}
	// Conservative: no library-level auto reconnect; the session manager owns policy.
	cli.EnableAutoReconnect = false
	cli.InitialAutoReconnect = false

	a.st.set(StateDisconnected, a.jid(), "")
	a.handlerID = cli.AddEventHandler(a.handleEvent)
	return a
}

func (a *Adapter) Status() Status { return a.st.get() }

func (a *Adapter) JID() string { return a.jid() }

func (a *Adapter) Events() <-chan Event { return a.events }

func (a *Adapter) Pairing() <-chan PairingUpdate { return a.pairing }

func (a *Adapter) jid() string {
	if a.cli == nil || a.cli.Store == nil || a.cli.Store.ID == nil {
		return ""
	}
	return a.cli.Store.ID.String()
}

// PairPhone asks WhatsApp for an 8-digit pairing code for phone (digits with
// country code, no "+" or separators). It must run while Connect is pairing.
func (a *Adapter) PairPhone(ctx context.Context, phone string) (string, error) {
	if a.closed.Load() {
		return "", ErrClosed
	}
	// The display name must be a common `Browser (OS)` pair: WhatsApp
	// validates it and returns 400 otherwise. The caller must also have
	// received the first QR event, so the socket is fully established.
	code, err := a.cli.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		return "", fmt.Errorf("pair phone: %w", err)
	}
	return code, nil
}

// Connect blocks until connected, pairing fails, or ctx ends.
func (a *Adapter) Connect(ctx context.Context) error {
	a.connectMu.Lock()
	defer a.connectMu.Unlock()

	if a.closed.Load() {
		return ErrClosed
	}
	if a.cli.IsConnected() {
		return nil
	}

	a.setState(StateConnecting, "")

	if a.cli.Store.ID == nil {
		if a.pairingEnded.Load() {
			a.setState(StateDisconnected, "pairing ended")
			return ErrPairingEnded
		}
		qr, err := a.cli.GetQRChannel(ctx)
		if err != nil {
			a.setState(StateDisconnected, SafeReason(err))
			return fmt.Errorf("start pairing: %w", err)
		}
		a.setState(StatePairing, "")
		go a.consumeQR(ctx, qr)
	}

	if err := a.cli.ConnectContext(ctx); err != nil {
		a.setState(StateDisconnected, SafeReason(err))
		a.endPairing(PairingUpdate{Done: true, Err: err})
		return err
	}
	return nil
}

func (a *Adapter) Disconnect() {
	a.cli.Disconnect()
	a.setState(StateDisconnected, "")
}

// Close detaches the event handler and drops the socket. Channels are left for GC;
// consumers must stop reading once Close returns.
func (a *Adapter) Close() {
	a.closed.Store(true)
	a.cli.RemoveEventHandler(a.handlerID)
	a.cli.Disconnect()
	a.endPairing(PairingUpdate{Done: true})
}

func (a *Adapter) consumeQR(ctx context.Context, ch <-chan whatsmeow.QRChannelItem) {
	defer a.endPairing(PairingUpdate{})

	for {
		select {
		case <-ctx.Done():
			a.setState(StateDisconnected, "context canceled")
			a.endPairing(PairingUpdate{Done: true, Err: ctx.Err()})
			a.cli.Disconnect()
			return
		case item, ok := <-ch:
			if !ok {
				return
			}
			switch item.Event {
			case whatsmeow.QRChannelEventCode:
				a.sendPairing(PairingUpdate{Code: item.Code})
			case whatsmeow.QRChannelSuccess.Event:
				a.setState(StateConnected, "")
				a.endPairing(PairingUpdate{Done: true})
				return
			case whatsmeow.QRChannelTimeout.Event:
				a.setState(StateDisconnected, "pairing timed out")
				a.endPairing(PairingUpdate{Done: true, Err: ErrPairingTimeout})
				return
			case whatsmeow.QRChannelEventError:
				a.setState(StateDisconnected, "pairing failed")
				a.endPairing(PairingUpdate{Done: true, Err: item.Error})
				return
			default:
				a.setState(StateDisconnected, "pairing failed")
				a.endPairing(PairingUpdate{Done: true, Err: fmt.Errorf("pairing: %s", item.Event)})
				return
			}
		}
	}
}

func (a *Adapter) handleEvent(evt any) {
	switch e := evt.(type) {
	case *events.Connected:
		a.setState(StateConnected, "")
	case *events.Disconnected:
		if a.Status().State != StateLoggedOut {
			a.setState(StateDisconnected, "disconnected")
		}
	case *events.LoggedOut:
		// The reason distinguishes "unlinked from the phone" (expected after
		// RemoveCompanionDevice) from a server-side removal (401), which
		// usually means the pairing was never fully accepted or the same
		// account linked elsewhere.
		reason := "logged out"
		if e.Reason.String() != "" {
			reason = "logged out: " + e.Reason.String()
		}
		a.setState(StateLoggedOut, reason)
	case *events.StreamReplaced:
		a.setState(StateDisconnected, "stream replaced by another client")
	case *events.Message:
		msg := normalizeMessage(e)
		a.emit(Event{Type: EventMessage, OccurredAt: time.Now(), Message: &msg})
	case *events.Receipt:
		r := normalizeReceipt(e)
		a.emit(Event{Type: EventReceipt, OccurredAt: time.Now(), Receipt: &r})
	case *events.GroupInfo:
		g := normalizeGroupInfo(e)
		a.emit(Event{Type: EventGroup, OccurredAt: time.Now(), Group: &g})
	case *events.JoinedGroup:
		g := GroupEvent{JID: e.JID.String(), Type: GroupJoin, Timestamp: time.Now()}
		if e.Sender != nil {
			g.Sender = e.Sender.String()
		}
		a.emit(Event{Type: EventGroup, OccurredAt: time.Now(), Group: &g})
	}
}

func (a *Adapter) setState(s State, reason string) {
	st := a.st.set(s, a.jid(), reason)
	a.emit(Event{Type: EventState, OccurredAt: time.Now(), Status: &st})
}

func (a *Adapter) emit(ev Event) {
	select {
	case a.events <- ev:
	default:
		a.dropped.Add(1)
	}
}

func (a *Adapter) sendPairing(u PairingUpdate) {
	select {
	case a.pairing <- u:
	default:
		a.dropped.Add(1)
	}
}

func (a *Adapter) endPairing(last PairingUpdate) {
	a.pairingClose.Do(func() {
		if last.Done || last.Code != "" {
			a.sendPairing(last)
		}
		a.pairingEnded.Store(true)
		close(a.pairing)
	})
}
