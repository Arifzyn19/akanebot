package sessions

import (
	"context"
	"sync"
	"time"

	"github.com/akane-bot/akane/internal/whatsapp"
)

// subscription is a subscriber endpoint. Its channels are guarded so the pump
// and a canceling consumer can never send on a closed channel.
type subscription struct {
	mu            sync.Mutex
	events        chan RoutedEvent
	pairing       chan whatsapp.PairingUpdate
	eventsClosed  bool
	pairingClosed bool
}

func (sub *subscription) sendEvent(ev RoutedEvent) {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	if sub.eventsClosed || sub.events == nil {
		return
	}
	select {
	case sub.events <- ev:
	default:
		// Slow consumer: drop. Policy documented in ADR 0004.
	}
}

func (sub *subscription) sendPairing(pu whatsapp.PairingUpdate, final bool) {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	if sub.pairingClosed || sub.pairing == nil {
		return
	}
	select {
	case sub.pairing <- pu:
	default:
		if final {
			// A terminal update must not be lost: evict the oldest QR.
			select {
			case <-sub.pairing:
			default:
			}
			select {
			case sub.pairing <- pu:
			default:
			}
		}
	}
}

func (sub *subscription) closeEvents() {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	if !sub.eventsClosed && sub.events != nil {
		sub.eventsClosed = true
		close(sub.events)
	}
}

func (sub *subscription) closePairing() {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	if !sub.pairingClosed && sub.pairing != nil {
		sub.pairingClosed = true
		close(sub.pairing)
	}
}

type session struct {
	mgr *Manager

	mu        sync.Mutex
	id        string
	deviceJID string
	client    whatsapp.Client

	// createMu serializes client (re)creation in the connect path.
	createMu sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	// Lifecycle intent, owned by the connect path only.
	desired    bool
	connecting bool
	attempts   int
	reconnect  *time.Timer
	stopped    bool

	// Pump state.
	changed     chan struct{}
	pairingDone bool

	subs    map[uint64]*subscription
	nextSub uint64
}

func (s *session) currentID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

func (s *session) info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()

	info := Info{ID: s.id, DeviceJID: s.deviceJID, State: whatsapp.StateDisconnected}
	if s.client != nil {
		status := s.client.Status()
		info.State = status.State
		info.Since = status.Since
		info.Reason = status.Reason
		if info.DeviceJID == "" {
			info.DeviceJID = status.JID
		}
	}
	return info
}

// needsClientLocked reports whether the current client can no longer serve.
func (s *session) needsClientLocked() bool {
	return s.client == nil || (s.deviceJID == "" && s.pairingDone)
}

func (s *session) connect(ctx context.Context) (Info, error) {
	s.createMu.Lock()
	defer s.createMu.Unlock()

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return Info{}, ErrNotFound
	}
	if s.desired && (s.connecting || s.isConnectedLocked()) {
		s.mu.Unlock()
		return s.info(), nil
	}

	if s.needsClientLocked() {
		// Unpaired devices are in-memory until pairing succeeds; nothing to load.
		s.mu.Unlock()
		client, err := s.mgr.backend.NewClient(ctx, "")
		if err != nil {
			return Info{}, err
		}
		s.mu.Lock()
		if s.stopped {
			s.mu.Unlock()
			client.Close()
			return Info{}, ErrNotFound
		}
		if s.needsClientLocked() {
			s.setClientLocked(client)
		} else {
			client.Close()
		}
	}

	s.desired = true
	s.stopReconnectLocked()
	if !s.connecting && s.client != nil {
		s.connecting = true
		client := s.client
		go s.connectLoop(client)
	}
	s.mu.Unlock()
	return s.info(), nil
}

func (s *session) isConnectedLocked() bool {
	return s.client != nil && s.client.Status().State == whatsapp.StateConnected
}

// connectLoop is the single connect attempt for a session; s.connecting prevents overlap.
func (s *session) connectLoop(client whatsapp.Client) {
	err := client.Connect(s.ctx)

	s.mu.Lock()
	s.connecting = false
	if err != nil && s.desired && !s.stopped {
		transient := whatsapp.Classify(err) == whatsapp.FailureTransient
		if transient && s.attempts < s.mgr.opts.Backoff.MaxAttempts {
			s.attempts++
			attempt := s.attempts
			delay := s.mgr.opts.Backoff.Delay(attempt)
			s.reconnect = time.AfterFunc(delay, s.retry)
			id := s.id
			s.mu.Unlock()
			s.mgr.log.Warn("connect failed; retrying",
				"session", id, "attempt", attempt, "delay", delay,
				"reason", whatsapp.SafeReason(err))
			return
		}
		s.desired = false
		id := s.id
		s.mu.Unlock()
		s.mgr.log.Error("connect failed; not retrying",
			"session", id, "reason", whatsapp.SafeReason(err))
		return
	}
	s.mu.Unlock()
}

func (s *session) retry() {
	s.mu.Lock()
	if s.stopped || !s.desired || s.connecting || s.client == nil {
		s.mu.Unlock()
		return
	}
	s.connecting = true
	client := s.client
	s.mu.Unlock()
	go s.connectLoop(client)
}

func (s *session) disconnect() Info {
	s.mu.Lock()
	s.desired = false
	s.stopReconnectLocked()
	client := s.client
	s.mu.Unlock()

	if client != nil {
		client.Disconnect()
	}
	return s.info()
}

func (s *session) stopReconnectLocked() {
	if s.reconnect != nil {
		s.reconnect.Stop()
		s.reconnect = nil
	}
}

func (s *session) remove(ctx context.Context) error {
	s.mu.Lock()
	s.stopped = true
	s.desired = false
	s.stopReconnectLocked()
	client := s.client
	s.client = nil
	jid := s.deviceJID
	s.cancel()
	s.mu.Unlock()

	if client != nil {
		client.Close()
	}
	if err := s.waitDone(ctx); err != nil {
		return err
	}
	if jid != "" {
		if err := s.mgr.backend.DeleteDevice(ctx, jid); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.stopped = true
	s.desired = false
	s.stopReconnectLocked()
	client := s.client
	s.client = nil
	s.cancel()
	s.mu.Unlock()

	if client != nil {
		client.Close()
	}
	return s.waitDone(ctx)
}

func (s *session) waitDone(ctx context.Context) error {
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// subscribeEvents registers an event subscriber.
func (s *session) subscribeEvents() (<-chan RoutedEvent, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stopped {
		return nil, nil, ErrNotFound
	}
	sub := &subscription{events: make(chan RoutedEvent, s.mgr.opts.EventBuffer)}
	id := s.nextSub
	s.nextSub++
	s.subs[id] = sub

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subs, id)
			s.mu.Unlock()
			sub.closeEvents()
		})
	}
	return sub.events, cancel, nil
}

// subscribePairing registers a QR subscriber; it closes when pairing ends.
func (s *session) subscribePairing() (<-chan whatsapp.PairingUpdate, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stopped {
		return nil, nil, ErrNotFound
	}
	sub := &subscription{pairing: make(chan whatsapp.PairingUpdate, s.mgr.opts.EventBuffer)}
	if s.deviceJID != "" || s.pairingDone || s.client == nil {
		// Nothing to pair; hand back a closed channel.
		sub.closePairing()
		return sub.pairing, func() {}, nil
	}

	id := s.nextSub
	s.nextSub++
	s.subs[id] = sub

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subs, id)
			s.mu.Unlock()
			sub.closePairing()
		})
	}
	return sub.pairing, cancel, nil
}

// pump is the only reader of the current client's channels.
func (s *session) pump() {
	defer close(s.done)

	for {
		s.mu.Lock()
		client := s.client
		changed := s.changed
		pairingDone := s.pairingDone
		s.mu.Unlock()

		var events <-chan whatsapp.Event
		var pairing <-chan whatsapp.PairingUpdate
		if client != nil {
			events = client.Events()
			if !pairingDone {
				pairing = client.Pairing()
			}
		}

		select {
		case <-s.ctx.Done():
			return
		case <-changed:
		case ev, ok := <-events:
			if ok {
				s.handleEvent(ev)
			}
		case pu, ok := <-pairing:
			if ok {
				s.handlePairing(pu)
			} else {
				s.mu.Lock()
				s.pairingDone = true
				s.mu.Unlock()
			}
		}
	}
}

func (s *session) handleEvent(ev whatsapp.Event) {
	if ev.Type == whatsapp.EventState && ev.Status != nil {
		switch ev.Status.State {
		case whatsapp.StateConnected:
			s.mu.Lock()
			s.attempts = 0
			s.stopReconnectLocked()
			s.mu.Unlock()
		case whatsapp.StateLoggedOut:
			s.mu.Lock()
			s.desired = false
			s.stopReconnectLocked()
			s.mu.Unlock()
		}
	}
	s.fanoutEvent(ev)
}

func (s *session) handlePairing(pu whatsapp.PairingUpdate) {
	if !pu.Done {
		s.fanoutPairing(pu, false)
		return
	}

	s.mu.Lock()
	jid := ""
	if s.client != nil {
		jid = s.client.JID()
	}
	failed := pu.Err != nil || jid == ""
	if failed {
		s.desired = false
		s.setClientLocked(nil)
	}
	s.pairingDone = true
	s.mu.Unlock()

	s.fanoutPairing(pu, true)
	s.finishPairing()

	if failed {
		s.mgr.log.Info("pairing ended without success", "session", s.currentID())
		return
	}
	s.adoptJID(jid)
}

// finishPairing closes pairing subscriber channels after the terminal update.
func (s *session) finishPairing() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, sub := range s.subs {
		if sub.pairing != nil {
			sub.closePairing()
			sub.pairing = nil
			if sub.events == nil {
				delete(s.subs, id)
			}
		}
	}
}

func (s *session) adoptJID(jid string) {
	newID, err := s.mgr.rekey(s, jid)
	if err != nil {
		s.mgr.log.Warn("could not re-key paired session", "session", jid, "error", err)
		return
	}
	s.mu.Lock()
	s.id = newID
	s.deviceJID = jid
	s.mu.Unlock()
	s.mgr.log.Info("session paired", "session", newID)
}

// setClientLocked swaps the client and wakes the pump. Requires s.mu.
func (s *session) setClientLocked(client whatsapp.Client) {
	old := s.client
	s.client = client
	s.pairingDone = false
	close(s.changed)
	s.changed = make(chan struct{})
	if old != nil {
		go old.Close()
	}
}

func (s *session) fanoutEvent(ev whatsapp.Event) {
	s.mu.Lock()
	id := s.id
	subs := make([]*subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		if sub.events != nil {
			subs = append(subs, sub)
		}
	}
	s.mu.Unlock()

	routed := RoutedEvent{SessionID: id, Event: ev}
	for _, sub := range subs {
		sub.sendEvent(routed)
	}
	s.mgr.deliver(routed)
}

func (s *session) fanoutPairing(pu whatsapp.PairingUpdate, final bool) {
	s.mu.Lock()
	subs := make([]*subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		if sub.pairing != nil {
			subs = append(subs, sub)
		}
	}
	s.mu.Unlock()

	for _, sub := range subs {
		sub.sendPairing(pu, final)
	}
}
