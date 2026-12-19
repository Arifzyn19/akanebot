package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// WebSocket limits (ADR 0004).
const (
	wsMaxMessage = 16 << 10 // client frames: control only
	wsWriteWait  = 10 * time.Second
	wsPongWait   = 60 * time.Second
	wsPingEvery  = 30 * time.Second
)

func validTopic(topic string) bool {
	switch topic {
	case "message", "receipt", "group", "connection":
		return true
	}
	return false
}

// serveEvents upgrades an authenticated WebSocket. Authentication uses the
// Authorization header with a short-lived ticket (minted by POST
// /api/v1/events/ticket); the long-lived API key is never accepted here.
//
// Policy: one writer goroutine owns the socket; the hub queue is bounded and
// slow clients are disconnected (1013) rather than blocking the dispatcher.
// Heartbeat: server ping every 30s, 60s read deadline. Max subscriptions are
// enforced by the ticket topics. No replay: envelope ids let clients detect
// gaps; reconnect is client-driven.
func (s *Server) serveEvents(w http.ResponseWriter, r *http.Request) {
	if s.deps.Events == nil {
		unavailable(w, r)
		return
	}
	ticket, err := s.deps.Tickets.Redeem(bearerToken(r))
	if err != nil {
		s.writeError(w, r, http.StatusUnauthorized, "unauthorized", "invalid or missing ticket")
		return
	}

	// The request context ends at the hijack boundary; the socket lives on a
	// cancellable background context instead.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// No wildcard origin: a browser from another site must not ride an
		// operator's credentials. Non-browser clients send no Origin.
		OriginPatterns: []string{"localhost", "127.0.0.1"},
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(wsMaxMessage)
	defer conn.CloseNow()

	sub, err := s.deps.Events.Subscribe(ticket.Topics)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "invalid subscription")
		return
	}
	defer sub.Close()

	var wg sync.WaitGroup

	// Writer: sole sender; pings keep the peer's read deadline alive.
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cancel()
		ticker := time.NewTicker(wsPingEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case env, ok := <-sub.Events():
				if !ok {
					_ = conn.Close(websocket.StatusTryAgainLater, "disconnected")
					return
				}
				data, err := json.Marshal(env)
				if err != nil {
					continue
				}
				writeCtx, cancelWrite := context.WithTimeout(ctx, wsWriteWait)
				err = conn.Write(writeCtx, websocket.MessageText, data)
				cancelWrite()
				if err != nil {
					return
				}
			case <-ticker.C:
				pingCtx, cancelPing := context.WithTimeout(ctx, wsWriteWait)
				err := conn.Ping(pingCtx)
				cancelPing()
				if err != nil {
					return
				}
			}
		}
	}()

	// Reader: consumes bounded client frames; any error ends the connection.
	// Each Read gets a fresh deadline so pings from the peer keep it alive.
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cancel()
		for {
			readCtx, cancelRead := context.WithTimeout(ctx, wsPongWait)
			typ, data, err := conn.Read(readCtx)
			cancelRead()
			if err != nil {
				return
			}
			if typ != websocket.MessageText || len(data) > wsMaxMessage {
				_ = conn.Close(websocket.StatusPolicyViolation, "unexpected frame")
				return
			}
		}
	}()

	<-ctx.Done()
	_ = conn.Close(websocket.StatusNormalClosure, "")
	wg.Wait()
}
