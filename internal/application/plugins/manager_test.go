package plugins

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/akane-bot/akane/internal/domain/plugin"
)

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// mutableServer serves a manifest that tests can change between calls.
type mutableServer struct {
	mu       sync.Mutex
	manifest string
	health   bool
}

func (m *mutableServer) set(manifest string, health bool) {
	m.mu.Lock()
	m.manifest, m.health = manifest, health
	m.mu.Unlock()
}

func (m *mutableServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/manifest", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		_, _ = w.Write([]byte(m.manifest))
	})
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		ok := m.health
		m.mu.Unlock()
		if !ok {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func extManifest(id string, perms ...string) string {
	m := `{"id":"` + id + `","name":"Ext","version":"1.0.0","api_version":"1"`
	if len(perms) > 0 {
		m += `,"permissions":[`
		for i, p := range perms {
			if i > 0 {
				m += ","
			}
			m += `"` + p + `"`
		}
		m += `]`
	}
	return m + `}`
}

type fakeModule struct {
	man       plugin.Manifest
	startErr  error
	healthErr error

	mu      sync.Mutex
	started int
	stopped int
}

func (f *fakeModule) Manifest() plugin.Manifest { return f.man }
func (f *fakeModule) Start(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return f.startErr
	}
	f.started++
	return nil
}
func (f *fakeModule) Stop(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped++
	return nil
}
func (f *fakeModule) Health(context.Context) error { return f.healthErr }

func builtinManifest() plugin.Manifest {
	return plugin.Manifest{ID: "core", Name: "Core", Version: "1.0.0", APIVersion: plugin.APIVersion}
}

func TestBuiltinLifecycle(t *testing.T) {
	m := NewManager(Config{}, nil, testLog())
	mod := &fakeModule{man: builtinManifest()}
	if err := m.RegisterBuiltin(context.Background(), mod); err != nil {
		t.Fatal(err)
	}
	if err := m.RegisterBuiltin(context.Background(), mod); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate err = %v", err)
	}

	st, ok := m.Get("core")
	if !ok || st.State != plugin.StateRegistered || !st.Manifest.Builtin {
		t.Fatalf("status = %+v", st)
	}

	ctx := context.Background()
	if err := m.Enable(ctx, "core", "test"); err != nil {
		t.Fatal(err)
	}
	if mod.started != 1 {
		t.Fatalf("started = %d", mod.started)
	}
	if st, _ := m.Get("core"); st.State != plugin.StateEnabled {
		t.Fatalf("state = %s", st.State)
	}
	if err := m.Disable(ctx, "core", "test", "maintenance"); err != nil {
		t.Fatal(err)
	}
	if mod.stopped != 1 {
		t.Fatalf("stopped = %d", mod.stopped)
	}
	if st, _ := m.Get("core"); st.State != plugin.StateDisabled || st.Reason != "maintenance" {
		t.Fatalf("status = %+v", st)
	}
}

func TestBuiltinStartFailureContained(t *testing.T) {
	m := NewManager(Config{}, nil, testLog())
	mod := &fakeModule{man: builtinManifest(), startErr: errors.New("boom")}
	if err := m.RegisterBuiltin(context.Background(), mod); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(context.Background(), "core", "test"); err == nil {
		t.Fatal("expected enable error")
	}
	st, _ := m.Get("core")
	if st.State != plugin.StateFailed {
		t.Fatalf("state = %s", st.State)
	}
}

func TestExternalRequiresApproval(t *testing.T) {
	srv := &mutableServer{}
	srv.set(extManifest("ext", string(plugin.PermMessageSend)), true)
	url := srv.start(t).URL

	audits := make([]plugin.AuditEvent, 0, 4)
	var mu sync.Mutex
	m := NewManager(Config{}, nil, testLog())
	m.SetAudit(func(e plugin.AuditEvent) {
		mu.Lock()
		audits = append(audits, e)
		mu.Unlock()
	})

	man, err := m.RegisterExternal(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	if man.Endpoint != url {
		t.Fatalf("endpoint = %q", man.Endpoint)
	}
	if st, _ := m.Get("ext"); st.State != plugin.StatePendingApproval {
		t.Fatalf("state = %s", st.State)
	}
	if err := m.Enable(context.Background(), "ext", "test"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("enable err = %v", err)
	}

	if err := m.Approve("ext", "owner", true); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(context.Background(), "ext", "owner"); err != nil {
		t.Fatal(err)
	}
	if st, _ := m.Get("ext"); st.State != plugin.StateEnabled {
		t.Fatalf("state = %s", st.State)
	}

	mu.Lock()
	actions := make([]string, 0, len(audits))
	for _, a := range audits {
		actions = append(actions, a.Action)
	}
	mu.Unlock()
	want := []string{"approve", "enable"}
	if len(actions) != len(want) || actions[0] != want[0] || actions[1] != want[1] {
		t.Fatalf("audit actions = %v", actions)
	}
}

func TestApprovalRevocation(t *testing.T) {
	srv := &mutableServer{}
	srv.set(extManifest("ext", string(plugin.PermGroupRead)), true)
	m := NewManager(Config{}, nil, testLog())
	if _, err := m.RegisterExternal(context.Background(), srv.start(t).URL); err != nil {
		t.Fatal(err)
	}
	if err := m.Approve("ext", "owner", true); err != nil {
		t.Fatal(err)
	}
	if err := m.Approve("ext", "owner", false); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(context.Background(), "ext", "test"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("err = %v", err)
	}
}

func TestReloadDetectsNewPermissions(t *testing.T) {
	srv := &mutableServer{}
	srv.set(extManifest("ext"), true)
	m := NewManager(Config{}, []string{"ext"}, testLog())
	url := srv.start(t).URL
	if _, err := m.RegisterExternal(context.Background(), url); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(context.Background(), "ext", "test"); err != nil {
		t.Fatal(err)
	}

	if err := m.Reload(context.Background(), "ext", "test"); err != nil {
		t.Fatal(err)
	}

	// A reload that adds permissions must drop back to pending approval.
	m2 := NewManager(Config{}, nil, testLog())
	srv2 := &mutableServer{}
	srv2.set(extManifest("ext2"), true)
	url2 := srv2.start(t).URL
	if _, err := m2.RegisterExternal(context.Background(), url2); err != nil {
		t.Fatal(err)
	}
	if err := m2.Enable(context.Background(), "ext2", "test"); err != nil {
		t.Fatal(err)
	}
	srv2.set(extManifest("ext2", string(plugin.PermMessageSend)), true)
	if err := m2.Reload(context.Background(), "ext2", "test"); err != nil {
		t.Fatal(err)
	}
	if st, _ := m2.Get("ext2"); st.State != plugin.StatePendingApproval {
		t.Fatalf("state = %s", st.State)
	}
}

func TestReloadRejectsIdentityChange(t *testing.T) {
	srv := &mutableServer{}
	srv.set(extManifest("ext"), true)
	m := NewManager(Config{}, nil, testLog())
	if _, err := m.RegisterExternal(context.Background(), srv.start(t).URL); err != nil {
		t.Fatal(err)
	}
	srv.set(extManifest("other"), true)
	if err := m.Reload(context.Background(), "ext", "test"); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("err = %v", err)
	}
}

func TestBuiltinReloadRejected(t *testing.T) {
	m := NewManager(Config{}, nil, testLog())
	if err := m.RegisterBuiltin(context.Background(), &fakeModule{man: builtinManifest()}); err != nil {
		t.Fatal(err)
	}
	if err := m.Reload(context.Background(), "core", "test"); !errors.Is(err, ErrNotExternal) {
		t.Fatalf("err = %v", err)
	}
}

func TestExternalEnableFailureIsContained(t *testing.T) {
	srv := &mutableServer{}
	srv.set(extManifest("ext"), false) // health down
	m := NewManager(Config{}, nil, testLog())
	if _, err := m.RegisterExternal(context.Background(), srv.start(t).URL); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(context.Background(), "ext", "test"); err == nil {
		t.Fatal("expected enable failure")
	}
	if st, _ := m.Get("ext"); st.State != plugin.StateFailed {
		t.Fatalf("state = %s", st.State)
	}
}

func TestHealthThresholdAutoDisables(t *testing.T) {
	srv := &mutableServer{}
	srv.set(extManifest("ext"), true)
	m := NewManager(Config{FailureThreshold: 2}, nil, testLog())

	var mu sync.Mutex
	actions := map[string]int{}
	m.SetAudit(func(e plugin.AuditEvent) {
		mu.Lock()
		actions[e.Action]++
		mu.Unlock()
	})

	if _, err := m.RegisterExternal(context.Background(), srv.start(t).URL); err != nil {
		t.Fatal(err)
	}
	if err := m.Enable(context.Background(), "ext", "owner"); err != nil {
		t.Fatal(err)
	}

	srv.set(extManifest("ext"), false)
	m.CheckHealth(context.Background())
	if st, _ := m.Get("ext"); st.State != plugin.StateEnabled || st.Failures != 1 {
		t.Fatalf("after one failure = %+v", st)
	}
	m.CheckHealth(context.Background())
	st, _ := m.Get("ext")
	if st.State != plugin.StateFailed || st.Failures != 2 {
		t.Fatalf("after threshold = %+v", st)
	}
	mu.Lock()
	got := actions["auto_disable"]
	mu.Unlock()
	if got != 1 {
		t.Fatalf("auto_disable audits = %d", got)
	}

	// Recovered plugin resets failures.
	srv.set(extManifest("ext"), true)
	if err := m.Enable(context.Background(), "ext", "owner"); err != nil {
		t.Fatal(err)
	}
	m.CheckHealth(context.Background())
	if st, _ := m.Get("ext"); st.Failures != 0 || st.State != plugin.StateEnabled {
		t.Fatalf("after recovery = %+v", st)
	}
}

func TestUnknownPlugin(t *testing.T) {
	m := NewManager(Config{}, nil, testLog())
	if err := m.Enable(context.Background(), "ghost", "test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if err := m.Disable(context.Background(), "ghost", "test", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if err := m.Approve("ghost", "test", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestListSorted(t *testing.T) {
	m := NewManager(Config{}, nil, testLog())
	for _, id := range []string{"zeta", "alpha"} {
		man := builtinManifest()
		man.ID = id
		if err := m.RegisterBuiltin(context.Background(), &fakeModule{man: man}); err != nil {
			t.Fatal(err)
		}
	}
	list := m.List()
	if len(list) != 2 || list[0].Manifest.ID != "alpha" {
		t.Fatalf("list = %+v", list)
	}
}
