package httpapi

import (
	"net/http"
	"runtime"
	"time"
)

// MetricsSource supplies live counters. Implementations are cheap snapshots;
// the endpoint never blocks on a queue or a lock held by work.
type MetricsSource interface {
	Metrics() Metrics
}

// Metrics is the exposed diagnostic shape. It carries counts and states only:
// never message content, JIDs, keys or payloads.
type Metrics struct {
	StartedAt        time.Time
	Sessions         map[string]int
	Dispatcher       Counters
	Jobs             Counters
	Plugins          map[string]int
	WebSocketClients int
}

// Counters is a name -> value snapshot (e.g. queued, processed, failed).
type Counters map[string]uint64

// metricsResponse is the wire shape: stable field names, UTC timestamps.
type metricsResponse struct {
	UptimeSeconds    int64             `json:"uptime_seconds"`
	GoVersion        string            `json:"go_version"`
	Goroutines       int               `json:"goroutines"`
	Sessions         map[string]int    `json:"sessions"`
	Dispatcher       map[string]uint64 `json:"dispatcher"`
	Jobs             map[string]uint64 `json:"jobs"`
	Plugins          map[string]int    `json:"plugins"`
	WebSocketClients int               `json:"websocket_clients"`
	HeapAllocBytes   uint64            `json:"heap_alloc_bytes"`
}

// metrics serves Prometheus-free JSON diagnostics. It is unauthenticated like
// the health endpoints, so it exposes aggregate counts only.
func (s *Server) metrics(w http.ResponseWriter, _ *http.Request) {
	var m Metrics
	if s.deps.Metrics != nil {
		m = s.deps.Metrics.Metrics()
	}
	resp := metricsResponse{
		GoVersion:  runtime.Version(),
		Goroutines: runtime.NumGoroutine(),
		Sessions:   emptyIfNil(m.Sessions),
		Dispatcher: toU64(m.Dispatcher),
		Jobs:       toU64(m.Jobs),
		Plugins:    emptyIfNil(m.Plugins),

		WebSocketClients: m.WebSocketClients,
	}
	if !m.StartedAt.IsZero() {
		resp.UptimeSeconds = int64(time.Since(m.StartedAt).Seconds())
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	resp.HeapAllocBytes = mem.HeapAlloc
	writeJSON(w, http.StatusOK, resp)
}

func emptyIfNil(m map[string]int) map[string]int {
	if m == nil {
		return map[string]int{}
	}
	return m
}

func toU64(c Counters) map[string]uint64 {
	if c == nil {
		return map[string]uint64{}
	}
	return c
}
