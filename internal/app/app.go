// Package app owns the HTTP lifecycle: listen, serve, shut down.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	httpapi "github.com/akane-bot/akane/internal/api/http"
)

type App struct {
	log      *slog.Logger
	srv      *http.Server
	host     string
	port     int
	shutdown time.Duration
	ready    chan struct{}
	addr     string
}

func New(host string, port int, shutdown time.Duration, log *slog.Logger, apiDeps httpapi.Deps) *App {
	if apiDeps.Log == nil {
		apiDeps.Log = log
	}
	return &App{
		log: log,
		srv: &http.Server{
			Handler:           httpapi.New(apiDeps),
			ReadHeaderTimeout: 10 * time.Second,
		},
		host:     host,
		port:     port,
		shutdown: shutdown,
		ready:    make(chan struct{}),
	}
}

// Ready is closed once the listener is bound; Addr is valid from then on.
func (a *App) Ready() <-chan struct{} { return a.ready }

func (a *App) Addr() string { return a.addr }

// Run binds, serves until ctx is cancelled, then shuts down within the configured timeout.
func (a *App) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", net.JoinHostPort(a.host, strconv.Itoa(a.port)))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	a.addr = ln.Addr().String()
	close(a.ready)
	a.log.Info("http server listening", "addr", a.addr)

	serveErr := make(chan error, 1)
	go func() { serveErr <- a.srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		a.log.Info("shutdown requested")
		sctx, cancel := context.WithTimeout(context.Background(), a.shutdown)
		defer cancel()
		if err := a.srv.Shutdown(sctx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	}
}
