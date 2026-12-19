package plugins

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const goodManifest = `{
  "id": "echo",
  "name": "Echo",
  "version": "0.1.0",
  "api_version": "1",
  "healthcheck": "/v1/health",
  "permissions": ["message.read_metadata"]
}`

// contractServer mimics the sample plugin's endpoints.
func contractServer(t *testing.T, manifest, health string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/manifest", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(manifest))
	})
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		if health != "" {
			http.Error(w, "unhealthy", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("POST /v1/invoke", func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 4096)
		n, _ := r.Body.Read(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(append([]byte(`{"result":`), append(body[:n:n], '}')...))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestClientFetchManifest(t *testing.T) {
	srv := contractServer(t, goodManifest, "")
	c := NewClient(srv.URL, ClientConfig{})
	m, err := c.FetchManifest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "echo" || m.APIVersion != "1" || len(m.Permissions) != 1 {
		t.Fatalf("manifest = %+v", m)
	}
}

func TestClientRejectsUnknownManifestFields(t *testing.T) {
	srv := contractServer(t, `{"id":"echo","name":"E","version":"1.0.0","api_version":"1","evil":true}`, "")
	c := NewClient(srv.URL, ClientConfig{})
	if _, err := c.FetchManifest(context.Background()); !errors.Is(err, ErrMalformed) {
		t.Fatalf("err = %v", err)
	}
}

func TestClientRejectsOversizedBody(t *testing.T) {
	srv := contractServer(t, goodManifest, "")
	c := NewClient(srv.URL, ClientConfig{MaxBody: 32})
	if _, err := c.FetchManifest(context.Background()); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestClientSurfacesStatusError(t *testing.T) {
	srv := contractServer(t, goodManifest, "down")
	c := NewClient(srv.URL, ClientConfig{})
	if err := c.Health(context.Background(), ""); !errors.Is(err, ErrStatus) {
		t.Fatalf("err = %v", err)
	}
}

func TestClientTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte("{}"))
	}))
	defer slow.Close()

	c := NewClient(slow.URL, ClientConfig{Timeout: 20 * time.Millisecond})
	_, err := c.FetchManifest(context.Background())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if strings.Contains(err.Error(), slow.URL) {
		t.Fatalf("error leaks endpoint: %v", err)
	}
}

func TestClientInvoke(t *testing.T) {
	srv := contractServer(t, goodManifest, "")
	c := NewClient(srv.URL, ClientConfig{})

	out, err := c.Invoke(context.Background(), "echo", []byte(`{"hi":"there"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"hi":"there"`) {
		t.Fatalf("out = %s", out)
	}

	if _, err := c.Invoke(context.Background(), "", nil); !errors.Is(err, ErrMalformed) {
		t.Fatalf("empty action err = %v", err)
	}
	if _, err := c.Invoke(context.Background(), "echo", []byte(`not json`)); !errors.Is(err, ErrMalformed) {
		t.Fatalf("invalid payload err = %v", err)
	}
	small := NewClient(srv.URL, ClientConfig{MaxBody: 64})
	if _, err := small.Invoke(context.Background(), "echo", []byte(`"`+strings.Repeat("x", 64)+`"`)); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("oversized payload err = %v", err)
	}
}

func TestClientConcurrencyCap(t *testing.T) {
	var active, peak int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&active, 1)
		if v := atomic.LoadInt32(&active); v > atomic.LoadInt32(&peak) {
			atomic.StoreInt32(&peak, v)
		}
		time.Sleep(30 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, ClientConfig{MaxConcurrent: 1, Timeout: time.Second})
	done := make(chan struct{})
	for i := 0; i < 3; i++ {
		go func() {
			_ = c.Health(context.Background(), "")
			done <- struct{}{}
		}()
	}
	for i := 0; i < 3; i++ {
		<-done
	}
	if got := atomic.LoadInt32(&peak); got != 1 {
		t.Fatalf("peak concurrency = %d, want 1", got)
	}
}

// TestClientDoesNotFollowRedirects: the endpoint is loopback-validated, so a
// redirect must not move the request elsewhere.
func TestClientDoesNotFollowRedirects(t *testing.T) {
	var targetHit atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetHit.Store(true)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/v1/manifest", http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	c := NewClient(redirector.URL, ClientConfig{})
	_, err := c.FetchManifest(context.Background())
	if !errors.Is(err, ErrStatus) {
		t.Fatalf("err = %v, want ErrStatus (redirect not followed)", err)
	}
	if targetHit.Load() {
		t.Fatal("client followed a redirect off the validated endpoint")
	}
}
