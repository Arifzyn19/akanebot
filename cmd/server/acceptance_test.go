package main

// Acceptance test: boots the real server (serve) against PostgreSQL and drives
// it over HTTP and WebSocket, exactly as an operator would. The WhatsApp
// transport is the only thing not exercised end to end: pairing, reconnect and
// send/receive need WhatsApp's servers and are covered by the adapter and
// session tests with fake transports.
//
// Requires AKANE_TEST_DATABASE_URL, e.g.
// postgres://akane:akane@127.0.0.1:5432/akane_test?sslmode=disable

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/akane-bot/akane/internal/infrastructure/config"
	"github.com/akane-bot/akane/internal/infrastructure/postgres"
)

const bootstrapKey = "acceptance-bootstrap-key-0123456789"

// newEchoPlugin serves the v1 plugin contract for plugin ID "echo".
func newEchoPlugin(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/manifest", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"echo","name":"Echo","version":"0.1.0","api_version":"1","healthcheck":"/v1/health","permissions":["message.read_metadata"]}`))
	})
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("POST /v1/invoke", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"reply":"pong"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func waitReady(t *testing.T, base string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(base + "/health/ready")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("server did not become ready")
}

type apiClient struct {
	t    *testing.T
	base string
	key  string
}

func (c apiClient) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		c.t.Fatal(err)
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return resp.StatusCode, out
}

func TestAcceptance(t *testing.T) {
	dsn := os.Getenv("AKANE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AKANE_TEST_DATABASE_URL not set")
	}

	// Fresh schemas: first boot must create and migrate them.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	admin, err := postgres.Open(ctx, dsn, 2, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, schema := range []string{"akane_acceptance", "whatsmeow_acceptance"} {
		if _, err := admin.Exec(ctx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`); err != nil {
			t.Fatal(err)
		}
	}
	admin.Close()
	t.Cleanup(func() {
		a, err := postgres.Open(context.Background(), dsn, 2, 10*time.Second)
		if err == nil {
			_, _ = a.Exec(context.Background(), `DROP SCHEMA IF EXISTS akane_acceptance CASCADE; DROP SCHEMA IF EXISTS whatsmeow_acceptance CASCADE`)
			a.Close()
		}
	})

	// The sample polite plugin over loopback.
	pluginSrv := newEchoPlugin(t)

	port := freePort(t)
	base := fmt.Sprintf("http://127.0.0.1:%d", port)

	cfg := config.Defaults()
	cfg.Database.URL = dsn
	cfg.Database.Schema = "akane_acceptance"
	cfg.WhatsApp.StoreSchema = "whatsmeow_acceptance"
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = port
	cfg.API.BootstrapKey = bootstrapKey
	cfg.Logging.Format = "text"
	cfg.Logging.Level = "warn"
	cfg.Plugins.External = []string{pluginSrv}
	cfg.Plugins.Approved = []string{"echo"}
	cfg.Automation.PollInterval = 1
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	errCh := make(chan error, 1)
	go func() { errCh <- serve(ctx, cfg, logger) }()
	waitReady(t, base)

	root := apiClient{t: t, base: base, key: bootstrapKey}

	t.Run("VersionAndMetrics", func(t *testing.T) {
		resp, err := http.Get(base + "/version")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("version = %d", resp.StatusCode)
		}
		resp, err = http.Get(base + "/metrics")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("metrics not JSON: %v", err)
		}
		for _, forbidden := range []string{"text", "jid", "sender", "secret"} {
			if bytes.Contains(raw, []byte(forbidden)) {
				t.Fatalf("metrics leaked %q: %s", forbidden, raw)
			}
		}
	})

	t.Run("RESTAuth", func(t *testing.T) {
		anon := apiClient{t: t, base: base}
		if code, _ := anon.do(http.MethodGet, "/api/v1/sessions", nil); code != http.StatusUnauthorized {
			t.Fatalf("no key = %d, want 401", code)
		}
		if code, _ := anon.do(http.MethodGet, "/api/v1/sessions", nil); code != http.StatusUnauthorized {
			t.Fatalf("again = %d, want 401", code)
		}
		wrong := apiClient{t: t, base: base, key: "wrong-key"}
		if code, _ := wrong.do(http.MethodGet, "/api/v1/sessions", nil); code != http.StatusUnauthorized {
			t.Fatalf("wrong key = %d, want 401", code)
		}
		if code, _ := root.do(http.MethodGet, "/api/v1/sessions", nil); code != http.StatusOK {
			t.Fatalf("bootstrap key = %d, want 200", code)
		}
	})

	var sessionID string
	t.Run("MultiSessionLifecycle", func(t *testing.T) {
		first := ""
		for i := 0; i < 2; i++ {
			code, body := root.do(http.MethodPost, "/api/v1/sessions", nil)
			if code != http.StatusCreated {
				t.Fatalf("create = %d %v", code, body)
			}
			id, _ := body["id"].(string)
			if id == "" {
				t.Fatalf("no id in %v", body)
			}
			if first == "" {
				first = id
			}
		}
		sessionID = first
		code, body := root.do(http.MethodGet, "/api/v1/sessions", nil)
		if code != http.StatusOK {
			t.Fatalf("list = %d", code)
		}
		list, _ := body["sessions"].([]any)
		if len(list) < 2 {
			t.Fatalf("sessions = %v, want 2", body)
		}
		// Disconnecting a never-connected session is a no-op, not an error.
		if code, body := root.do(http.MethodPost, "/api/v1/sessions/"+sessionID+"/disconnect", nil); code != http.StatusOK {
			t.Fatalf("disconnect = %d %v", code, body)
		}
	})

	t.Run("PluginRegisterEnable", func(t *testing.T) {
		code, body := root.do(http.MethodGet, "/api/v1/plugins/echo", nil)
		if code != http.StatusOK {
			t.Fatalf("plugin = %d %v", code, body)
		}
		if code, body := root.do(http.MethodPost, "/api/v1/plugins/echo/enable", nil); code != http.StatusNoContent {
			t.Fatalf("enable = %d %v", code, body)
		}
		code, body = root.do(http.MethodGet, "/api/v1/plugins/echo", nil)
		if code != http.StatusOK || body["state"] != "enabled" {
			t.Fatalf("state = %d %v", code, body)
		}
		if code, body := root.do(http.MethodPost, "/api/v1/plugins/echo/disable", nil); code != http.StatusNoContent {
			t.Fatalf("disable = %d %v", code, body)
		}
	})

	t.Run("Jobs", func(t *testing.T) {
		runAt := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
		code, body := root.do(http.MethodPost, "/api/v1/jobs", map[string]string{
			"session_id": sessionID, "chat": "123@s.whatsapp.net", "text": "later", "run_at": runAt,
		})
		if code != http.StatusCreated {
			t.Fatalf("schedule = %d %v", code, body)
		}
		id, _ := body["id"].(string)
		if code, body := root.do(http.MethodGet, "/api/v1/jobs/"+id, nil); code != http.StatusOK {
			t.Fatalf("get = %d %v", code, body)
		}
		if code, body := root.do(http.MethodPost, "/api/v1/jobs/"+id+"/cancel", nil); code != http.StatusNoContent {
			t.Fatalf("cancel = %d %v", code, body)
		}
		if code, _ := root.do(http.MethodPost, "/api/v1/jobs", map[string]string{
			"session_id": sessionID, "chat": "x", "text": "t", "run_at": "not-a-time",
		}); code != http.StatusBadRequest {
			t.Fatalf("bad run_at = %d, want 400", code)
		}
	})

	t.Run("APIKeyLifecycle", func(t *testing.T) {
		code, body := root.do(http.MethodPost, "/api/v1/keys", map[string]any{"scopes": []string{"sessions:read"}})
		if code != http.StatusCreated {
			t.Fatalf("create key = %d %v", code, body)
		}
		secret, _ := body["secret"].(string)
		if secret == "" {
			t.Fatal("no secret returned once")
		}
		keyObj, _ := body["key"].(map[string]any)
		id, _ := keyObj["id"].(string)

		// The new key is scoped: it can read but not write.
		scoped := apiClient{t: t, base: base, key: secret}
		if code, _ := scoped.do(http.MethodGet, "/api/v1/sessions", nil); code != http.StatusOK {
			t.Fatalf("scoped read = %d", code)
		}
		if code, _ := scoped.do(http.MethodPost, "/api/v1/sessions", nil); code != http.StatusForbidden {
			t.Fatalf("scoped write = %d, want 403", code)
		}
		if code, _ := root.do(http.MethodDelete, "/api/v1/keys/"+id, nil); code != http.StatusNoContent {
			t.Fatalf("revoke = %d", code)
		}
		if code, _ := scoped.do(http.MethodGet, "/api/v1/sessions", nil); code != http.StatusUnauthorized {
			t.Fatalf("revoked key = %d, want 401", code)
		}
	})

	t.Run("WebSocketTicket", func(t *testing.T) {
		code, body := root.do(http.MethodPost, "/api/v1/events/ticket", map[string]any{"topics": []string{"message"}})
		if code != http.StatusCreated {
			t.Fatalf("ticket = %d %v", code, body)
		}
		ticket, _ := body["ticket"].(string)
		if ticket == "" {
			t.Fatal("no ticket")
		}
		wsURL := "ws://127.0.0.1:" + strconv.Itoa(port) + "/api/v1/events"
		conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
			HTTPHeader: http.Header{"Authorization": {"Bearer " + ticket}},
		})
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		conn.CloseNow()
		// One-time: the same ticket is rejected on reuse.
		if _, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
			HTTPHeader: http.Header{"Authorization": {"Bearer " + ticket}},
		}); err == nil {
			t.Fatal("ticket was reusable")
		}
	})

	t.Run("AuditTrail", func(t *testing.T) {
		// Privileged calls above must have left durable entries.
		appDSN, err := postgres.WithSearchPath(dsn, "akane_acceptance")
		if err != nil {
			t.Fatal(err)
		}
		pool, err := postgres.Open(ctx, appDSN, 2, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Fatal("no audit entries recorded")
		}
		var leaked int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE detail LIKE '%secret%'`).Scan(&leaked); err != nil {
			t.Fatal(err)
		}
		if leaked != 0 {
			t.Fatalf("%d audit rows contain secrets", leaked)
		}
	})

	// Graceful shutdown: cancel and expect a clean nil error.
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("serve returned %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("server did not shut down")
	}
}
