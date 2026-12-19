package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeEvents is a controllable EventSource.
type fakeEvents struct {
	mu  sync.Mutex
	sub *fakeSubscription
	err error
	saw []string // topics passed to Subscribe
}

func (f *fakeEvents) Subscribe(topics []string) (Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saw = topics
	if f.err != nil {
		return nil, f.err
	}
	f.sub = &fakeSubscription{ch: make(chan Envelope, 8), topics: topics}
	return f.sub, nil
}

func (f *fakeEvents) subscription() *fakeSubscription {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sub
}

// waitSubscription blocks briefly until the server has subscribed: the
// handshake returns before the handler registers with the hub.
func (f *fakeEvents) waitSubscription(t *testing.T) *fakeSubscription {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if sub := f.subscription(); sub != nil {
			return sub
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("no subscription after connect")
	return nil
}

type fakeSubscription struct {
	ch     chan Envelope
	topics []string
	once   sync.Once
}

func (s *fakeSubscription) Events() <-chan Envelope { return s.ch }
func (s *fakeSubscription) Topics() []string        { return s.topics }
func (s *fakeSubscription) Close()                  { s.once.Do(func() { close(s.ch) }) }

// eventServer starts an httptest server and returns its WebSocket URL.
func eventServer(t *testing.T, deps Deps) (*testAPI, string) {
	t.Helper()
	a := newTestAPI(t, deps)
	srv := httptest.NewServer(a.Server)
	t.Cleanup(srv.Close)
	return a, "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/events"
}

func dialEvents(t *testing.T, url, bearer string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	opts := &websocket.DialOptions{}
	if bearer != "" {
		opts.HTTPHeader = http.Header{"Authorization": {"Bearer " + bearer}}
	}
	return websocket.Dial(ctx, url, opts)
}

func TestEventsRequiresTicket(t *testing.T) {
	fe := &fakeEvents{}
	_, url := eventServer(t, Deps{Events: fe})

	// No credential.
	conn, resp, err := dialEvents(t, url, "")
	if err == nil {
		conn.CloseNow()
		t.Fatal("dial without ticket succeeded")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %v, want 401", resp)
	}

	// Long-lived API keys are not accepted on the socket.
	a := newTestAPI(t, Deps{Events: fe})
	_ = a
	if conn, resp, err := dialEvents(t, url, "some-api-key"); err == nil {
		conn.CloseNow()
		t.Fatal("dial with API key succeeded")
	} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("api key status = %v, want 401", resp)
	}
	if fe.subscription() != nil {
		t.Fatal("subscription created before authentication")
	}
}

func TestEventsStreamsEnvelopes(t *testing.T) {
	fe := &fakeEvents{}
	a, url := eventServer(t, Deps{Events: fe})

	ticket, err := a.deps.Tickets.Mint([]string{"message", "group"})
	if err != nil {
		t.Fatal(err)
	}
	conn, _, err := dialEvents(t, url, ticket.Value)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	sub := fe.waitSubscription(t)
	if strings.Join(fe.saw, ",") != "message,group" {
		t.Fatalf("subscribed topics = %v", fe.saw)
	}

	sub.ch <- Envelope{ID: "1", Type: "message", SessionID: "s1", Version: "1"}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if typ != websocket.MessageText || !strings.Contains(string(data), `"id":"1"`) {
		t.Fatalf("frame = %s", data)
	}
}

func TestEventsSlowClientDisconnected(t *testing.T) {
	fe := &fakeEvents{}
	a, url := eventServer(t, Deps{Events: fe})

	ticket, err := a.deps.Tickets.Mint([]string{"message"})
	if err != nil {
		t.Fatal(err)
	}
	conn, _, err := dialEvents(t, url, ticket.Value)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	sub := fe.waitSubscription(t)
	// Simulate hub eviction: the events channel closes.
	sub.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("read succeeded after eviction")
	} else if status := websocket.CloseStatus(err); status != websocket.StatusTryAgainLater {
		t.Fatalf("close status = %v, want 1013", status)
	}
}

func TestEventsRejectsInvalidSubscription(t *testing.T) {
	fe := &fakeEvents{err: errors.New("unknown topic")}
	a, url := eventServer(t, Deps{Events: fe})

	ticket, err := a.deps.Tickets.Mint([]string{"message"})
	if err != nil {
		t.Fatal(err)
	}
	conn, _, err := dialEvents(t, url, ticket.Value)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("read succeeded on rejected subscription")
	} else if status := websocket.CloseStatus(err); status != websocket.StatusPolicyViolation {
		t.Fatalf("close status = %v, want 1008", status)
	}
}

func TestEventsTicketOneTime(t *testing.T) {
	fe := &fakeEvents{}
	a, url := eventServer(t, Deps{Events: fe})

	ticket, err := a.deps.Tickets.Mint([]string{"message"})
	if err != nil {
		t.Fatal(err)
	}
	conn, _, err := dialEvents(t, url, ticket.Value)
	if err != nil {
		t.Fatal(err)
	}
	conn.CloseNow()

	// Reusing the same ticket must fail even after the first socket closed.
	if conn, resp, err := dialEvents(t, url, ticket.Value); err == nil {
		conn.CloseNow()
		t.Fatal("ticket reuse succeeded")
	} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reuse status = %v", resp)
	}
}

func TestEventsUnavailableWithoutHub(t *testing.T) {
	_, url := eventServer(t, Deps{})
	conn, resp, err := dialEvents(t, url, "any-ticket")
	if err == nil {
		conn.CloseNow()
		t.Fatal("dial succeeded without hub")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %v, want 503", resp)
	}
}

// TestEventsTicketAsSubprotocol: browsers cannot set the Authorization header,
// so the one-time ticket is accepted as a `ticket.<value>` subprotocol and
// echoed back on accept.
func TestEventsTicketAsSubprotocol(t *testing.T) {
	fe := &fakeEvents{}
	a, url := eventServer(t, Deps{Events: fe})

	ticket, err := a.deps.Tickets.Mint([]string{"message"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	proto := "ticket." + ticket.Value
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{proto}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if got := conn.Subprotocol(); got != proto {
		t.Fatalf("subprotocol = %q, want %q", got, proto)
	}
	fe.waitSubscription(t)

	// Still one-time: reuse fails.
	if conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{proto}}); err == nil {
		conn.CloseNow()
		t.Fatal("subprotocol ticket was reusable")
	}
}

// TestConfiguredOriginsExtendCORS: the deployed dashboard origin is accepted
// exactly, and wildcards are refused.
func TestConfiguredOriginsExtendCORS(t *testing.T) {
	a := newTestAPI(t, Deps{CORSOrigins: []string{"https://akane.vercel.app", "*"}})
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/sessions", nil)
	req.Header.Set("Origin", "https://akane.vercel.app")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	a.Server.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://akane.vercel.app" {
		t.Fatalf("allow-origin = %q", got)
	}

	req = httptest.NewRequest(http.MethodOptions, "/api/v1/sessions", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec = httptest.NewRecorder()
	a.Server.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unlisted origin allowed: %q", got)
	}
}
