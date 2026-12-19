package sessions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/whatsapp"
)

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func testOptions() Options {
	o := DefaultOptions()
	o.Backoff = BackoffConfig{Base: 5 * time.Millisecond, Max: 20 * time.Millisecond, MaxAttempts: 3, Jitter: 0}
	return o
}

// fakeClient is a hand-driven whatsapp.Client.
type fakeClient struct {
	mu         sync.Mutex
	jid        string
	state      whatsapp.State
	events     chan whatsapp.Event
	pairing    chan whatsapp.PairingUpdate
	connects   int
	connectErr error
	block      chan struct{}
	closed     bool
}

func newFakeClient(jid string) *fakeClient {
	return &fakeClient{
		jid:     jid,
		state:   whatsapp.StateDisconnected,
		events:  make(chan whatsapp.Event, 4),
		pairing: make(chan whatsapp.PairingUpdate, 4),
	}
}

func (f *fakeClient) Connect(ctx context.Context) error {
	f.mu.Lock()
	f.connects++
	block := f.block
	err := f.connectErr
	f.mu.Unlock()

	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.state = whatsapp.StateConnected
	f.mu.Unlock()
	return nil
}

func (f *fakeClient) Disconnect() {
	f.mu.Lock()
	f.state = whatsapp.StateDisconnected
	f.mu.Unlock()
}

func (f *fakeClient) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeClient) Status() whatsapp.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return whatsapp.Status{State: f.state, JID: f.jid, Since: time.Now()}
}

func (f *fakeClient) JID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jid
}

func (f *fakeClient) Events() <-chan whatsapp.Event          { return f.events }
func (f *fakeClient) Pairing() <-chan whatsapp.PairingUpdate { return f.pairing }

func (f *fakeClient) PairPhone(context.Context, string) (string, error) {
	return "12345678", nil
}

func (f *fakeClient) SendText(context.Context, string, string) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, errors.New("fake: send not supported")
}

func (f *fakeClient) SendMedia(context.Context, string, whatsapp.Media) (whatsapp.SendResult, error) {
	return whatsapp.SendResult{}, errors.New("fake: send not supported")
}

func (f *fakeClient) connectCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.connects
}

func (f *fakeClient) setJID(jid string) {
	f.mu.Lock()
	f.jid = jid
	f.state = whatsapp.StateConnected
	f.mu.Unlock()
}

func (f *fakeClient) setConnectErr(err error) {
	f.mu.Lock()
	f.connectErr = err
	f.mu.Unlock()
}

func (f *fakeClient) setBlock(ch chan struct{}) {
	f.mu.Lock()
	f.block = ch
	f.mu.Unlock()
}

func (f *fakeClient) emit(ev whatsapp.Event) {
	select {
	case f.events <- ev:
	default:
	}
}

func (f *fakeClient) emitPairing(pu whatsapp.PairingUpdate) {
	select {
	case f.pairing <- pu:
	default:
	}
}

// fakeBackend persists device JIDs in memory and hands out fake clients.
type fakeBackend struct {
	mu          sync.Mutex
	jids        map[string]bool
	clients     map[string]*fakeClient
	pending     []*fakeClient
	deleteCalls []string
	newErr      error
}

func newFakeBackend(jids ...string) *fakeBackend {
	b := &fakeBackend{jids: map[string]bool{}, clients: map[string]*fakeClient{}}
	for _, jid := range jids {
		b.jids[jid] = true
	}
	return b
}

func (b *fakeBackend) NewClient(_ context.Context, deviceJID string) (whatsapp.Client, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.newErr != nil {
		return nil, b.newErr
	}
	if deviceJID == "" {
		c := newFakeClient("")
		b.pending = append(b.pending, c)
		return c, nil
	}
	if !b.jids[deviceJID] {
		return nil, whatsapp.ErrDeviceNotFound
	}
	c := newFakeClient(deviceJID)
	b.clients[deviceJID] = c
	return c, nil
}

func (b *fakeBackend) ListDevices(context.Context) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	jids := make([]string, 0, len(b.jids))
	for jid := range b.jids {
		jids = append(jids, jid)
	}
	sort.Strings(jids)
	return jids, nil
}

func (b *fakeBackend) DeleteDevice(_ context.Context, deviceJID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.jids[deviceJID] {
		return whatsapp.ErrDeviceNotFound
	}
	delete(b.jids, deviceJID)
	b.deleteCalls = append(b.deleteCalls, deviceJID)
	return nil
}

func (b *fakeBackend) AddDevice(jid string) {
	b.mu.Lock()
	b.jids[jid] = true
	b.mu.Unlock()
}

func (b *fakeBackend) hasDevice(jid string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.jids[jid]
}

func (b *fakeBackend) lastPending() *fakeClient {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.pending) == 0 {
		return nil
	}
	return b.pending[len(b.pending)-1]
}

func eventually(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("condition not met: %s", msg)
}

func newTestManager(t *testing.T, backend DeviceBackend, opts Options) *Manager {
	t.Helper()
	m, err := NewManager(context.Background(), backend, testLog(), opts)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = m.Shutdown(ctx)
	})
	return m
}

func TestCreateListGet(t *testing.T) {
	m := newTestManager(t, newFakeBackend(), testOptions())

	a, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatalf("duplicate pending IDs: %s", a.ID)
	}
	if len(a.ID) <= len(PairingPrefix) || a.ID[:len(PairingPrefix)] != PairingPrefix {
		t.Fatalf("pending ID %q lacks prefix", a.ID)
	}
	if a.DeviceJID != "" {
		t.Fatalf("unpaired session has device JID %q", a.DeviceJID)
	}

	list := m.List()
	if len(list) != 2 {
		t.Fatalf("List len = %d, want 2", len(list))
	}
	if _, ok := m.Get(a.ID); !ok {
		t.Fatalf("Get(%s) not found", a.ID)
	}
	if _, ok := m.Get("missing"); ok {
		t.Fatal("Get(missing) should fail")
	}
}

func TestConnectIsIdempotentWhileConnecting(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	created, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fake := backend.lastPending()
	release := make(chan struct{})
	fake.setBlock(release)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.Connect(context.Background(), created.ID); err != nil {
				t.Errorf("Connect: %v", err)
			}
		}()
	}
	wg.Wait()

	eventually(t, func() bool { return fake.connectCount() == 1 }, "first connect started")
	time.Sleep(20 * time.Millisecond)
	if n := fake.connectCount(); n != 1 {
		t.Fatalf("Connect called %d times, want 1", n)
	}
	close(release)
	if _, err := m.Disconnect(created.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPairingRekeysSession(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	created, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fake := backend.lastPending()
	release := make(chan struct{})
	fake.setBlock(release)
	defer close(release)

	pairing, _, err := m.Pairing(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Connect(context.Background(), created.ID); err != nil {
		t.Fatal(err)
	}

	fake.emitPairing(whatsapp.PairingUpdate{Code: "qr-code"})
	update := <-pairing
	if update.Code != "qr-code" {
		t.Fatalf("pairing code = %q", update.Code)
	}

	const jid = "15551230001@s.whatsapp.net"
	backend.AddDevice(jid) // what whatsmeow's Save does on success
	fake.setJID(jid)
	fake.emitPairing(whatsapp.PairingUpdate{Done: true})

	final := <-pairing
	if !final.Done {
		t.Fatalf("expected Done update, got %+v", final)
	}
	if _, ok := <-pairing; ok {
		t.Fatal("pairing channel not closed")
	}

	eventually(t, func() bool {
		_, ok := m.Get(jid)
		return ok
	}, "session re-keyed to JID")
	if _, ok := m.Get(created.ID); ok {
		t.Fatal("old pending ID still present after pairing")
	}
}

func TestTransientFailureRetriesThenGivesUp(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	created, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fake := backend.lastPending()
	fake.setConnectErr(netError{})

	if _, err := m.Connect(context.Background(), created.ID); err != nil {
		t.Fatal(err)
	}
	// Initial attempt + MaxAttempts retries.
	eventually(t, func() bool { return fake.connectCount() == 4 }, "retries exhausted")
	time.Sleep(50 * time.Millisecond)
	if n := fake.connectCount(); n != 4 {
		t.Fatalf("Connect called %d times after giving up, want 4", n)
	}
}

func TestPermanentFailureDoesNotRetry(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	created, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fake := backend.lastPending()
	fake.setConnectErr(errors.New("bad credentials"))

	if _, err := m.Connect(context.Background(), created.ID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return fake.connectCount() == 1 }, "initial attempt")
	time.Sleep(50 * time.Millisecond)
	if n := fake.connectCount(); n != 1 {
		t.Fatalf("permanent failure retried: %d attempts", n)
	}
}

func TestDisconnectCancelsPendingRetry(t *testing.T) {
	backend := newFakeBackend()
	opts := testOptions()
	opts.Backoff.Base = 100 * time.Millisecond
	opts.Backoff.Max = 100 * time.Millisecond
	m := newTestManager(t, backend, opts)

	created, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fake := backend.lastPending()
	fake.setConnectErr(netError{})

	if _, err := m.Connect(context.Background(), created.ID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return fake.connectCount() == 1 }, "initial attempt")
	if _, err := m.Disconnect(created.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if n := fake.connectCount(); n != 1 {
		t.Fatalf("retry ran after Disconnect: %d attempts", n)
	}
}

func TestSessionIsolation(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	a, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	backend.mu.Lock()
	fakeA, fakeB := backend.pending[0], backend.pending[1]
	backend.mu.Unlock()

	subA, cancelA, err := m.Subscribe(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer cancelA()
	subB, cancelB, err := m.Subscribe(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer cancelB()

	fakeA.emit(whatsapp.Event{Type: whatsapp.EventMessage, Message: &whatsapp.IncomingMessage{ID: "m1", Text: "from A"}})

	select {
	case ev := <-subA:
		if ev.SessionID != a.ID {
			t.Fatalf("routed SessionID = %q, want %q", ev.SessionID, a.ID)
		}
		if ev.Event.Message == nil || ev.Event.Message.ID != "m1" {
			t.Fatalf("unexpected event: %+v", ev.Event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("A did not receive its event")
	}

	select {
	case ev := <-subB:
		t.Fatalf("B received A's event: %+v", ev)
	case <-time.After(50 * time.Millisecond):
	}
	_ = fakeB
}

func TestSlowSubscriberDropsWithoutBlocking(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	created, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fake := backend.lastPending()
	_, cancel, err := m.Subscribe(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	done := make(chan struct{})
	go func() {
		for i := 0; i < 200; i++ {
			fake.emit(whatsapp.Event{Type: whatsapp.EventMessage, Message: &whatsapp.IncomingMessage{ID: "m"}})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("emitting blocked on a slow subscriber")
	}
}

func TestSubscribePairingAfterPairingIsClosed(t *testing.T) {
	backend := newFakeBackend("15551230002@s.whatsapp.net")
	m := newTestManager(t, backend, testOptions())

	ch, _, err := m.Pairing("15551230002@s.whatsapp.net")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := <-ch; ok {
		t.Fatal("expected closed pairing channel for a paired session")
	}
}

func TestRestartPersistence(t *testing.T) {
	backend := newFakeBackend("15551230003@s.whatsapp.net", "15551230004@s.whatsapp.net")

	m1 := newTestManager(t, backend, testOptions())
	if got := len(m1.List()); got != 2 {
		t.Fatalf("first manager sessions = %d, want 2", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m1.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	m2, err := NewManager(context.Background(), backend, testLog(), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = m2.Shutdown(ctx)
	}()

	list := m2.List()
	if len(list) != 2 {
		t.Fatalf("sessions after restart = %d, want 2", len(list))
	}
	for _, info := range list {
		if info.DeviceJID != info.ID {
			t.Fatalf("ID %q != DeviceJID %q", info.ID, info.DeviceJID)
		}
	}

	if err := m2.Remove(ctx, "15551230003@s.whatsapp.net"); err != nil {
		t.Fatal(err)
	}
	if backend.hasDevice("15551230003@s.whatsapp.net") {
		t.Fatal("device still in backend after Remove")
	}
	if !backend.hasDevice("15551230004@s.whatsapp.net") {
		t.Fatal("Remove deleted the wrong device")
	}
}

func TestRemoveUnpairedDoesNotTouchBackend(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	created, err := m.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(context.Background(), created.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Get(created.ID); ok {
		t.Fatal("session still listed after Remove")
	}
	backend.mu.Lock()
	calls := len(backend.deleteCalls)
	backend.mu.Unlock()
	if calls != 0 {
		t.Fatalf("backend DeleteDevice called %d times for unpaired session", calls)
	}
}

func TestConcurrentLifecycle(t *testing.T) {
	backend := newFakeBackend()
	m := newTestManager(t, backend, testOptions())

	ids := make([]string, 0, 4)
	for i := 0; i < 4; i++ {
		info, err := m.Create(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, info.ID)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var ops atomic.Int64
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				id := ids[(g+i)%len(ids)]
				switch i % 5 {
				case 0:
					_, _ = m.Connect(context.Background(), id)
				case 1:
					_, _ = m.Disconnect(id)
				case 2:
					_ = m.List()
				case 3:
					_, _ = m.Get(id)
				case 4:
					ch, cancel, err := m.Subscribe(id)
					if err == nil {
						select {
						case <-ch:
						default:
						}
						cancel()
					}
				}
				ops.Add(1)
			}
		}(g)
	}

	time.Sleep(200 * time.Millisecond)
	close(stop)
	wg.Wait()
	if ops.Load() == 0 {
		t.Fatal("no operations executed")
	}
}
