package sessions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"

	"github.com/akane-bot/akane/internal/whatsapp"
)

// DeviceBackend is the persistence boundary for device identities.
// whatsapp.Store implements it.
type DeviceBackend interface {
	NewClient(ctx context.Context, deviceJID string) (whatsapp.Client, error)
	ListDevices(ctx context.Context) ([]string, error)
	DeleteDevice(ctx context.Context, deviceJID string) error
}

var (
	ErrClosed   = errors.New("session manager closed")
	ErrNotFound = errors.New("session not found")
	ErrExists   = errors.New("session already exists")
)

// PairingPrefix marks unpaired, non-persistent session IDs.
const PairingPrefix = "pending:"

// Manager owns all sessions for one process.
type Manager struct {
	backend DeviceBackend
	log     *slog.Logger
	opts    Options
	ctx     context.Context
	cancel  context.CancelFunc

	mu       sync.Mutex
	sessions map[string]*session
	closed   bool
	// eventSink receives every routed event; set via SetEventSink.
	eventSink func(RoutedEvent)
}

// NewManager loads every persisted device as a disconnected session.
// A device that fails to load is logged and skipped rather than blocking the rest.
func NewManager(ctx context.Context, backend DeviceBackend, log *slog.Logger, opts Options) (*Manager, error) {
	if backend == nil {
		return nil, errors.New("sessions: nil device backend")
	}
	if log == nil {
		log = slog.Default()
	}
	opts = opts.withDefaults()

	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{
		backend:  backend,
		log:      log,
		opts:     opts,
		ctx:      ctx,
		cancel:   cancel,
		sessions: make(map[string]*session),
	}

	jids, err := backend.ListDevices(ctx)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("sessions: list devices: %w", err)
	}
	for _, jid := range jids {
		if jid == "" {
			continue
		}
		client, err := backend.NewClient(ctx, jid)
		if err != nil {
			log.Warn("skipping unloadable device", "session", jid, "error", whatsapp.SafeReason(err))
			continue
		}
		m.sessions[jid] = m.newSession(jid, jid, client)
	}
	log.Info("sessions loaded", "count", len(m.sessions))
	return m, nil
}

func (m *Manager) newSession(id, deviceJID string, client whatsapp.Client) *session {
	s := &session{
		mgr:       m,
		id:        id,
		deviceJID: deviceJID,
		client:    client,
		attempts:  0,
		subs:      make(map[uint64]*subscription),
		changed:   make(chan struct{}),
		done:      make(chan struct{}),
	}
	s.ctx, s.cancel = context.WithCancel(m.ctx)
	go s.pump()
	return s
}

// Create starts a new unpaired session. It must be paired before it persists.
func (m *Manager) Create(ctx context.Context) (Info, error) {
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return Info{}, ErrClosed
	}

	client, err := m.backend.NewClient(ctx, "")
	if err != nil {
		return Info{}, fmt.Errorf("create session: %w", err)
	}

	id := PairingPrefix + randomID()
	s := m.newSession(id, "", client)

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		_ = s.shutdown(ctx)
		return Info{}, ErrClosed
	}
	m.sessions[id] = s
	m.mu.Unlock()
	return s.info(), nil
}

// List returns a snapshot sorted by ID.
func (m *Manager) List() []Info {
	m.mu.Lock()
	snapshot := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		snapshot = append(snapshot, s)
	}
	m.mu.Unlock()

	infos := make([]Info, 0, len(snapshot))
	for _, s := range snapshot {
		infos = append(infos, s.info())
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].ID < infos[j].ID })
	return infos
}

func (m *Manager) Get(id string) (Info, bool) {
	s := m.lookup(id)
	if s == nil {
		return Info{}, false
	}
	return s.info(), true
}

// Counts returns total and connected session counts.
func (m *Manager) Counts() (total, connected int) {
	for _, in := range m.List() {
		total++
		if in.State == whatsapp.StateConnected {
			connected++
		}
	}
	return total, connected
}

// Client returns the adapter client for outbound use. Commands and the API
// resolve their per-session sender through this method.
func (m *Manager) Client(id string) (whatsapp.Client, bool) {
	s := m.lookup(id)
	if s == nil {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil {
		return nil, false
	}
	return s.client, true
}

func (m *Manager) lookup(id string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

// Connect starts the session. It is idempotent while a connect is in flight.
func (m *Manager) Connect(ctx context.Context, id string) (Info, error) {
	s := m.lookup(id)
	if s == nil {
		return Info{}, ErrNotFound
	}
	return s.connect(ctx)
}

// Disconnect stops the session and cancels any pending reconnect.
func (m *Manager) Disconnect(id string) (Info, error) {
	s := m.lookup(id)
	if s == nil {
		return Info{}, ErrNotFound
	}
	return s.disconnect(), nil
}

// Remove disconnects, stops the session and deletes the device from the store.
func (m *Manager) Remove(ctx context.Context, id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok {
		m.mu.Unlock()
		return ErrNotFound
	}
	delete(m.sessions, id)
	m.mu.Unlock()

	return s.remove(ctx)
}

// Subscribe streams routed events for one session. The returned cancel func
// unsubscribes; the channel is closed afterwards.
func (m *Manager) Subscribe(id string) (<-chan RoutedEvent, func(), error) {
	s := m.lookup(id)
	if s == nil {
		return nil, nil, ErrNotFound
	}
	return s.subscribeEvents()
}

// Pairing streams QR updates for one session. Call before Connect to see the
// first code. The channel closes when pairing ends; codes are never logged.
func (m *Manager) Pairing(id string) (<-chan whatsapp.PairingUpdate, func(), error) {
	s := m.lookup(id)
	if s == nil {
		return nil, nil, ErrNotFound
	}
	return s.subscribePairing()
}

// Shutdown stops every session. Devices remain persisted for the next start.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	m.cancel()
	snapshot := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		snapshot = append(snapshot, s)
	}
	m.mu.Unlock()

	for _, s := range snapshot {
		if err := s.shutdown(ctx); err != nil {
			return err
		}
	}
	m.log.Info("sessions stopped", "count", len(snapshot))
	return nil
}

// SetEventSink installs a process-wide listener for routed events. The sink is
// called synchronously from session pumps, so it must not block.
func (m *Manager) SetEventSink(sink func(RoutedEvent)) {
	m.mu.Lock()
	m.eventSink = sink
	m.mu.Unlock()
}

func (m *Manager) deliver(re RoutedEvent) {
	m.mu.Lock()
	sink := m.eventSink
	m.mu.Unlock()
	if sink != nil {
		sink(re)
	}
}

// rekey moves a session from its pending ID to the device JID after pairing.
// Lock order is always manager.mu -> session.mu; never the reverse.
func (m *Manager) rekey(s *session, jid string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return "", ErrClosed
	}
	oldID := s.currentID()
	if oldID == jid {
		return jid, nil
	}
	if other, exists := m.sessions[jid]; exists && other != s {
		return "", ErrExists
	}
	delete(m.sessions, oldID)
	m.sessions[jid] = s
	return jid, nil
}

func randomID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("sessions: crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b)
}
