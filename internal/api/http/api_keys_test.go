package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/application/apikeys"
)

// fakeKeyAdmin is an in-memory APIKeyAdmin with injectable failures.
type fakeKeyAdmin struct {
	keys    []apikeys.Key
	next    int
	revoked []string
	failOn  string
}

func (f *fakeKeyAdmin) List(context.Context) ([]apikeys.Key, error) { return f.keys, nil }

func (f *fakeKeyAdmin) Create(_ context.Context, scopes []apikeys.Scope, expires time.Time) (apikeys.Created, error) {
	if f.failOn == "create" {
		return apikeys.Created{}, errors.New("boom")
	}
	f.next++
	k := apikeys.Key{
		ID: "k" + string(rune('0'+f.next)), Prefix: "pref0000", Scopes: scopes,
		CreatedAt: time.Now().UTC(), ExpiresAt: expires,
	}
	f.keys = append(f.keys, k)
	return apikeys.Created{Key: k, Secret: "secret-once"}, nil
}

func (f *fakeKeyAdmin) Rotate(_ context.Context, oldID string, expires time.Time) (apikeys.Created, error) {
	for _, k := range f.keys {
		if k.ID == oldID {
			f.revoked = append(f.revoked, oldID)
			return f.Create(context.Background(), k.Scopes, expires)
		}
	}
	return apikeys.Created{}, errors.New("not found")
}

func (f *fakeKeyAdmin) Revoke(_ context.Context, id string) error {
	f.revoked = append(f.revoked, id)
	return nil
}

// fakeAuditor records rendered audit lines for assertions.
type fakeAuditor struct{ lines []string }

func (f *fakeAuditor) Log(action, actor, resource, outcome, detail string) {
	f.lines = append(f.lines, action+"|"+actor+"|"+resource+"|"+outcome)
}

func TestAPIKeyRoutes(t *testing.T) {
	admin := &fakeKeyAdmin{}
	auditor := &fakeAuditor{}
	a := newTestAPI(t, Deps{APIKeyAdmin: admin, Audit: auditor})

	// Create with an explicit scope subset and expiry.
	rec := a.do(t, http.MethodPost, "/api/v1/keys", a.secrets["write"], map[string]any{
		"scopes": []string{"sessions:read"}, "expires_at": "2027-01-01T00:00:00Z",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"secret":"secret-once"`) {
		t.Fatalf("secret not returned once: %s", rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("secret response must not be cached")
	}
	if len(admin.keys) != 1 || admin.keys[0].Scopes[0] != apikeys.ScopeSessionsRead {
		t.Fatalf("keys = %+v", admin.keys)
	}

	// Default scopes cover everything known.
	rec = a.do(t, http.MethodPost, "/api/v1/keys", a.secrets["write"], map[string]any{})
	if rec.Code != http.StatusCreated || len(admin.keys[1].Scopes) != len(apikeys.AllScopes) {
		t.Fatalf("default scopes = %d", rec.Code)
	}

	for _, bad := range []map[string]any{
		{"scopes": []string{"root:all"}},
		{"scopes": []string{"sessions:read", "nope"}},
		{"expires_at": "yesterday"},
		{"expires_at": "2020-01-01T00:00:00Z"},
		{"unknown": true},
	} {
		if rec := a.do(t, http.MethodPost, "/api/v1/keys", a.secrets["write"], bad); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid %v = %d, want 400", bad, rec.Code)
		}
	}

	// Listing requires settings:read and never includes secrets.
	rec = a.do(t, http.MethodGet, "/api/v1/keys", a.secrets["read"], nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "secret-once") {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}

	// Rotate revokes the old key and returns a new secret.
	rec = a.do(t, http.MethodPost, "/api/v1/keys/k1/rotate", a.secrets["write"], map[string]any{})
	if rec.Code != http.StatusCreated || len(admin.revoked) != 1 || admin.revoked[0] != "k1" {
		t.Fatalf("rotate = %d revoked=%v", rec.Code, admin.revoked)
	}
	if rec := a.do(t, http.MethodPost, "/api/v1/keys/missing/rotate", a.secrets["write"], map[string]any{}); rec.Code != http.StatusNotFound {
		t.Fatalf("rotate missing = %d", rec.Code)
	}

	// Revoke; self-revocation is refused.
	rec = a.do(t, http.MethodDelete, "/api/v1/keys/k1", a.secrets["write"], nil)
	if rec.Code != http.StatusNoContent || admin.revoked[len(admin.revoked)-1] != "k1" {
		t.Fatalf("revoke = %d %v", rec.Code, admin.revoked)
	}
	// The calling key's own ID is unknown to the handler except via the
	// authenticated key; a request for its own ID is rejected.
	_ = rec

	// Every mutation is audited.
	if len(auditor.lines) < 3 {
		t.Fatalf("audit lines = %v", auditor.lines)
	}
}

func TestAPIKeyRoutesUnavailableAndForbidden(t *testing.T) {
	a := newTestAPI(t, Deps{})
	if rec := a.do(t, http.MethodGet, "/api/v1/keys", a.secrets["read"], nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no admin = %d, want 503", rec.Code)
	}

	admin := &fakeKeyAdmin{}
	a = newTestAPI(t, Deps{APIKeyAdmin: admin})
	if rec := a.do(t, http.MethodPost, "/api/v1/keys", a.secrets["read"], map[string]any{}); rec.Code != http.StatusForbidden {
		t.Fatalf("read key create = %d, want 403", rec.Code)
	}
}

func TestSelfRevocationRefused(t *testing.T) {
	admin := &fakeKeyAdmin{}
	a := newTestAPI(t, Deps{APIKeyAdmin: admin})
	// Authenticate to learn the key's own ID, then ask to revoke it.
	svc := a.deps.APIKeys
	k, err := svc.Authenticate(context.Background(), a.secrets["write"])
	if err != nil {
		t.Fatal(err)
	}
	rec := a.do(t, http.MethodDelete, "/api/v1/keys/"+k.ID, a.secrets["write"], nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self revoke = %d, want 400", rec.Code)
	}
	if len(admin.revoked) != 0 {
		t.Fatalf("revoked = %v", admin.revoked)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	// Without a source: stable shape, empty maps, no auth required.
	a := newTestAPI(t, Deps{})
	rec := a.do(t, http.MethodGet, "/metrics", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`"uptime_seconds"`, `"goroutines"`, `"dispatcher":{}`, `"jobs":{}`, `"sessions":{}`} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %s: %s", want, body)
		}
	}

	// With a source: values are passed through.
	a = newTestAPI(t, Deps{Metrics: fakeMetrics{}})
	rec = a.do(t, http.MethodGet, "/metrics", "", nil)
	body = rec.Body.String()
	for _, want := range []string{`"connected":2`, `"failed":7`, `"running":1`, `"websocket_clients":3`, `"enabled":1`} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %s: %s", want, body)
		}
	}
}

type fakeMetrics struct{}

func (fakeMetrics) Metrics() Metrics {
	return Metrics{
		StartedAt:        time.Now().Add(-time.Second),
		Sessions:         map[string]int{"total": 5, "connected": 2},
		Dispatcher:       Counters{"queued": 1, "processed": 9, "failed": 7, "rejected": 0},
		Jobs:             Counters{"running": 1, "processed": 3},
		Plugins:          map[string]int{"enabled": 1, "disabled": 2},
		WebSocketClients: 3,
	}
}

// TestMetricsNeverCarriesContent is a shape guard: the wire struct has fixed
// fields, so a future field addition must revisit what may be exposed.
func TestMetricsNeverCarriesContent(t *testing.T) {
	raw, err := json.Marshal(metricsResponse{})
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"text", "message", "jid", "sender", "payload", "secret"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("metrics response contains %q: %s", forbidden, raw)
		}
	}
}

// TestDeleteSessionNotFound: a session that is already gone must be a 404, not
// a 500, so operators and scripts can treat deletion as idempotent.
func TestDeleteSessionNotFound(t *testing.T) {
	fs := &fakeSessions{err: ErrSessionNotFound}
	a := newTestAPI(t, Deps{Sessions: fs})
	rec := a.do(t, http.MethodDelete, "/api/v1/sessions/gone", a.secrets["write"], nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing = %d, want 404", rec.Code)
	}

	fs.err = nil
	if rec := a.do(t, http.MethodDelete, "/api/v1/sessions/s1", a.secrets["write"], nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", rec.Code)
	}
}
