package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	httpapi "github.com/akane-bot/akane/internal/api/http"
)

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

func TestRunServesThenShutsDown(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New("127.0.0.1", 0, 3*time.Second, log, httpapi.Deps{DB: okPinger{}, Version: "test"})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() { errCh <- a.Run(ctx) }()

	select {
	case <-a.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("server did not become ready")
	}

	resp, err := http.Get("http://" + a.Addr() + "/health/live")
	if err != nil {
		t.Fatalf("request live: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("live status = %d, want 200", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}

	if _, err := http.Get("http://" + a.Addr() + "/health/live"); err == nil {
		t.Fatal("expected connection error after shutdown")
	}
}

func TestRunReturnsListenError(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Occupy a port so the next bind fails deterministically.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	a := New("127.0.0.1", port, time.Second, log, httpapi.Deps{DB: okPinger{}, Version: "test"})
	if err := a.Run(context.Background()); err == nil {
		t.Fatal("expected listen error")
	} else if errors.Is(err, context.Canceled) {
		t.Fatal("unexpected canceled error")
	}
}
