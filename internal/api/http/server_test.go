package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/akane-bot/akane/internal/application/apikeys"
)

type pingerFunc func(context.Context) error

func (f pingerFunc) Ping(ctx context.Context) error { return f(ctx) }

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// memKeyStore is a hashed in-memory key store.
type memKeyStore struct{ keys map[string]storedKey }

type storedKey struct {
	key  apikeys.Key
	hash []byte
}

func newMemKeyStore() *memKeyStore { return &memKeyStore{keys: map[string]storedKey{}} }

func (m *memKeyStore) Insert(_ context.Context, k apikeys.Key, hash []byte) error {
	m.keys[k.Prefix] = storedKey{key: k, hash: hash}
	return nil
}
func (m *memKeyStore) ByPrefix(_ context.Context, prefix string) (apikeys.Key, []byte, error) {
	s, ok := m.keys[prefix]
	if !ok {
		return apikeys.Key{}, nil, errors.New("missing")
	}
	return s.key, s.hash, nil
}
func (m *memKeyStore) Touch(context.Context, string, time.Time) error { return nil }
func (m *memKeyStore) Revoke(_ context.Context, id string, at time.Time) error {
	for p, s := range m.keys {
		if s.key.ID == id {
			s.key.RevokedAt = at
			m.keys[p] = s
		}
	}
	return nil
}
func (m *memKeyStore) List(context.Context) ([]apikeys.Key, error) { return nil, nil }

// testAPI builds a server with one secret per scope set.
type testAPI struct {
	*Server
	secrets map[string]string
}

func newTestAPI(t *testing.T, deps Deps) *testAPI {
	t.Helper()
	store := newMemKeyStore()
	svc := apikeys.New(store)
	deps.APIKeys = svc
	deps.Log = testLog()
	if deps.DB == nil {
		deps.DB = pingerFunc(func(context.Context) error { return nil })
	}

	secrets := map[string]string{}
	for name, scopes := range map[string][]apikeys.Scope{
		"read":   {apikeys.ScopeSessionsRead, apikeys.ScopeGroupsRead, apikeys.ScopePluginsRead, apikeys.ScopeSettingsRead, apikeys.ScopeEventsRead},
		"write":  {apikeys.ScopeSessionsWrite, apikeys.ScopeMessagesSend, apikeys.ScopePluginsManage, apikeys.ScopeSettingsWrite},
		"reader": {apikeys.ScopeSessionsRead},
	} {
		created, err := svc.Create(context.Background(), scopes, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		secrets[name] = created.Secret
	}
	return &testAPI{Server: New(deps), secrets: secrets}
}

func (a *testAPI) do(t *testing.T, method, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorDetail {
	t.Helper()
	var body errorBody
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Error
}

// --- operational endpoints ---

func TestHealthEndpoints(t *testing.T) {
	a := newTestAPI(t, Deps{Version: "1.2.3"})
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/health/live", http.StatusOK},
		{"/health/ready", http.StatusOK},
		{"/version", http.StatusOK},
	} {
		if rec := a.do(t, http.MethodGet, tc.path, "", nil); rec.Code != tc.code {
			t.Fatalf("%s = %d, want %d", tc.path, rec.Code, tc.code)
		}
	}
}

func TestReadyFailsWhenDatabaseDown(t *testing.T) {
	a := newTestAPI(t, Deps{DB: pingerFunc(func(context.Context) error { return errors.New("down") }), Version: "dev"})
	if rec := a.do(t, http.MethodGet, "/health/ready", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready = %d, want 503", rec.Code)
	}
}

// --- authentication and scopes ---

func TestAuthRequired(t *testing.T) {
	a := newTestAPI(t, Deps{})
	rec := a.do(t, http.MethodGet, "/api/v1/settings", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no key = %d, want 401", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != "unauthorized" {
		t.Fatalf("code = %q", got)
	}

	rec = a.do(t, http.MethodGet, "/api/v1/settings", "not-a-real-key", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad key = %d, want 401", rec.Code)
	}
}

func TestScopeEnforced(t *testing.T) {
	a := newTestAPI(t, Deps{})
	// reader has sessions:read but PATCH /settings needs settings:write.
	if rec := a.do(t, http.MethodPatch, "/api/v1/settings", a.secrets["reader"], map[string]any{"settings": map[string]any{}}); rec.Code != http.StatusForbidden {
		t.Fatalf("reader patch = %d, want 403", rec.Code)
	}
	// read-only key cannot send messages.
	if rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/messages", a.secrets["read"], map[string]string{"chat": "c", "text": "hi"}); rec.Code != http.StatusForbidden {
		t.Fatalf("read sends = %d, want 403", rec.Code)
	}
}

func TestRevokedKeyRejected(t *testing.T) {
	store := newMemKeyStore()
	svc := apikeys.New(store)
	created, err := svc.Create(context.Background(), []apikeys.Scope{apikeys.ScopeSettingsRead}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	a := &testAPI{Server: New(Deps{APIKeys: svc, Log: testLog(), DB: pingerFunc(func(context.Context) error { return nil })})}
	if rec := a.do(t, http.MethodGet, "/api/v1/settings", created.Secret, nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("valid key + nil settings = %d, want 503 (auth passed)", rec.Code)
	}
	if err := svc.Revoke(context.Background(), created.Key.ID); err != nil {
		t.Fatal(err)
	}
	if rec := a.do(t, http.MethodGet, "/api/v1/settings", created.Secret, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key = %d, want 401", rec.Code)
	}
}

// --- sessions ---

type fakeSessions struct {
	sessions []Session
	pairing  Pairing
	err      error
	removed  string
}

func (f *fakeSessions) List() []Session { return f.sessions }
func (f *fakeSessions) Create(context.Context) (Session, error) {
	return Session{ID: "new", State: "pairing"}, f.err
}
func (f *fakeSessions) Get(id string) (Session, bool) {
	for _, s := range f.sessions {
		if s.ID == id {
			return s, true
		}
	}
	return Session{}, false
}
func (f *fakeSessions) Connect(context.Context, string) (Session, error) {
	return Session{ID: "s1", State: "connected"}, f.err
}
func (f *fakeSessions) Disconnect(string) (Session, error) {
	return Session{ID: "s1", State: "disconnected"}, f.err
}
func (f *fakeSessions) Remove(_ context.Context, id string) error { f.removed = id; return f.err }
func (f *fakeSessions) Pairing(string) (Pairing, error)           { return f.pairing, f.err }

func TestSessionRoutes(t *testing.T) {
	fs := &fakeSessions{sessions: []Session{{ID: "s1", State: "connected", JID: "1@s"}}, pairing: Pairing{Code: "qr-data"}}
	a := newTestAPI(t, Deps{Sessions: fs})

	rec := a.do(t, http.MethodGet, "/api/v1/sessions", a.secrets["read"], nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"s1"`) {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}

	rec = a.do(t, http.MethodPost, "/api/v1/sessions", a.secrets["write"], nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}

	rec = a.do(t, http.MethodGet, "/api/v1/sessions/nope", a.secrets["read"], nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing = %d", rec.Code)
	}

	// Pairing requires sessions:write and must not be cached.
	rec = a.do(t, http.MethodGet, "/api/v1/sessions/s1/pairing", a.secrets["read"], nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("pairing with read = %d, want 403", rec.Code)
	}
	rec = a.do(t, http.MethodGet, "/api/v1/sessions/s1/pairing", a.secrets["write"], nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "qr-data") {
		t.Fatalf("pairing = %d %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("cache-control = %q", cc)
	}

	if rec := a.do(t, http.MethodDelete, "/api/v1/sessions/s1", a.secrets["write"], nil); rec.Code != http.StatusNoContent || fs.removed != "s1" {
		t.Fatalf("delete = %d removed=%q", rec.Code, fs.removed)
	}
}

func TestSessionCapabilityUnavailable(t *testing.T) {
	a := newTestAPI(t, Deps{})
	if rec := a.do(t, http.MethodGet, "/api/v1/sessions", a.secrets["read"], nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("sessions = %d, want 503", rec.Code)
	}
}

// --- messages ---

type fakeMessages struct {
	sent []string
	err  error
}

func (f *fakeMessages) SendText(_ context.Context, sessionID, chat, text, _ string) (MessageResult, error) {
	if f.err != nil {
		return MessageResult{}, f.err
	}
	f.sent = append(f.sent, sessionID+"|"+chat+"|"+text)
	return MessageResult{MessageID: "M1", SentAt: "2026-01-01T00:00:00Z"}, nil
}

func TestSendMessage(t *testing.T) {
	fm := &fakeMessages{}
	a := newTestAPI(t, Deps{Messages: fm})

	rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/messages", a.secrets["write"], map[string]string{"chat": "1@s", "text": "hello"})
	if rec.Code != http.StatusAccepted || len(fm.sent) != 1 || fm.sent[0] != "s1|1@s|hello" {
		t.Fatalf("send = %d %v", rec.Code, fm.sent)
	}

	for _, body := range []map[string]string{
		{"chat": "", "text": "hi"},
		{"chat": "1@s", "text": "   "},
		{"chat": "1@s", "text": strings.Repeat("x", 4097)},
	} {
		if rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/messages", a.secrets["write"], body); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid body %v = %d, want 400", body, rec.Code)
		}
	}
	if rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/messages", a.secrets["write"], map[string]string{"chat": "1@s", "text": "hi", "extra": "x"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d, want 400", rec.Code)
	}
}

func TestSendMessageErrorNotEchoed(t *testing.T) {
	a := newTestAPI(t, Deps{Messages: &fakeMessages{err: errors.New("secret upstream detail")}})
	rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/messages", a.secrets["write"], map[string]string{"chat": "1@s", "text": "hi"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret upstream detail") {
		t.Fatalf("raw error leaked: %s", rec.Body.String())
	}
}

// --- groups ---

type fakeGroups struct {
	updated []string
	left    bool
}

func (f *fakeGroups) List(context.Context, string) ([]GroupInfo, error) {
	return []GroupInfo{{JID: "1@g.us", Subject: "G"}}, nil
}
func (f *fakeGroups) Info(context.Context, string, string) (GroupInfo, error) {
	return GroupInfo{JID: "1@g.us", Subject: "G", Participants: []string{"a@s"}}, nil
}
func (f *fakeGroups) Update(_ context.Context, _, _ string, action string, participants []string) error {
	f.updated = append(participants, action)
	return nil
}
func (f *fakeGroups) Leave(context.Context, string, string) error { f.left = true; return nil }

func TestGroupRoutes(t *testing.T) {
	fg := &fakeGroups{}
	a := newTestAPI(t, Deps{Groups: fg})

	rec := a.do(t, http.MethodGet, "/api/v1/sessions/s1/groups", a.secrets["read"], nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"1@g.us"`) {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}

	rec = a.do(t, http.MethodGet, "/api/v1/sessions/s1/groups/1@g.us", a.secrets["read"], nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"subject":"G"`) {
		t.Fatalf("info = %d %s", rec.Code, rec.Body.String())
	}

	rec = a.do(t, http.MethodPost, "/api/v1/sessions/s1/groups/1@g.us/actions", a.secrets["read"], map[string]any{"action": "promote", "participants": []string{"a@s"}})
	if rec.Code != http.StatusNoContent || len(fg.updated) != 2 {
		t.Fatalf("action = %d %v", rec.Code, fg.updated)
	}

	if rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/groups/1@g.us/actions", a.secrets["read"], map[string]any{"action": "nuke"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown action = %d, want 400", rec.Code)
	}
	if rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/groups/1@g.us/actions", a.secrets["read"], map[string]any{"action": "remove"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty participants = %d, want 400", rec.Code)
	}
	if rec := a.do(t, http.MethodPost, "/api/v1/sessions/s1/groups/1@g.us/actions", a.secrets["read"], map[string]any{"action": "leave"}); rec.Code != http.StatusNoContent || !fg.left {
		t.Fatalf("leave = %d left=%t", rec.Code, fg.left)
	}
}

// --- plugins ---

type fakePlugins struct {
	enabled, disabled, reloaded string
}

func (f *fakePlugins) List() []PluginStatus { return []PluginStatus{{ID: "echo", State: "enabled"}} }
func (f *fakePlugins) Get(id string) (PluginStatus, bool) {
	if id == "echo" {
		return PluginStatus{ID: "echo", State: "enabled"}, true
	}
	return PluginStatus{}, false
}
func (f *fakePlugins) Enable(_ context.Context, id, _ string) error     { f.enabled = id; return nil }
func (f *fakePlugins) Disable(_ context.Context, id, _, _ string) error { f.disabled = id; return nil }
func (f *fakePlugins) Reload(_ context.Context, id, _ string) error     { f.reloaded = id; return nil }

func TestPluginRoutes(t *testing.T) {
	fp := &fakePlugins{}
	a := newTestAPI(t, Deps{Plugins: fp})

	if rec := a.do(t, http.MethodGet, "/api/v1/plugins", a.secrets["read"], nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"echo"`) {
		t.Fatalf("list = %d", rec.Code)
	}
	if rec := a.do(t, http.MethodGet, "/api/v1/plugins/echo", a.secrets["read"], nil); rec.Code != http.StatusOK {
		t.Fatalf("get = %d", rec.Code)
	}
	if rec := a.do(t, http.MethodGet, "/api/v1/plugins/ghost", a.secrets["read"], nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing = %d", rec.Code)
	}
	// Manage endpoints need plugins:manage.
	if rec := a.do(t, http.MethodPost, "/api/v1/plugins/echo/enable", a.secrets["read"], nil); rec.Code != http.StatusForbidden {
		t.Fatalf("enable with read = %d, want 403", rec.Code)
	}
	for _, tc := range []struct {
		path string
		got  *string
	}{
		{"/api/v1/plugins/echo/enable", &fp.enabled},
		{"/api/v1/plugins/echo/disable", &fp.disabled},
		{"/api/v1/plugins/echo/reload", &fp.reloaded},
	} {
		if rec := a.do(t, http.MethodPost, tc.path, a.secrets["write"], nil); rec.Code != http.StatusNoContent || *tc.got != "echo" {
			t.Fatalf("%s = %d got=%q", tc.path, rec.Code, *tc.got)
		}
	}
}

// --- commands and settings ---

type fakeCommands struct{}

func (fakeCommands) Prefix() string { return "!" }
func (fakeCommands) List() []CommandInfo {
	return []CommandInfo{{Name: "ping", Category: "general", Description: "ping"}}
}

type fakeSettings struct {
	all     map[string]json.RawMessage
	patched map[string]json.RawMessage
}

func (f *fakeSettings) All() map[string]json.RawMessage { return f.all }
func (f *fakeSettings) Patch(_ context.Context, changes map[string]json.RawMessage) error {
	f.patched = changes
	return nil
}

func TestCommandAndSettingsRoutes(t *testing.T) {
	fs := &fakeSettings{all: map[string]json.RawMessage{"commands.prefix": json.RawMessage(`"!"`)}}
	a := newTestAPI(t, Deps{Commands: fakeCommands{}, Settings: fs})

	if rec := a.do(t, http.MethodGet, "/api/v1/commands", a.secrets["read"], nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"prefix":"!"`) {
		t.Fatalf("commands = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do(t, http.MethodGet, "/api/v1/settings", a.secrets["read"], nil); rec.Code != http.StatusOK {
		t.Fatalf("get settings = %d", rec.Code)
	}
	rec := a.do(t, http.MethodPatch, "/api/v1/settings", a.secrets["write"], map[string]any{"settings": map[string]any{"commands.prefix": "$"}})
	if rec.Code != http.StatusOK || string(fs.patched["commands.prefix"]) != `"$"` {
		t.Fatalf("patch = %d %v", rec.Code, fs.patched)
	}
}
