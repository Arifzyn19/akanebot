// Command echo-go is the Phase 06 sample external plugin. It implements the v1
// plugin HTTP contract: manifest, health and invoke. Run it beside the host:
//
//	go run ./plugins/examples/echo-go -addr 127.0.0.1:9100
//
// Then set plugins.external: ["http://127.0.0.1:9100"] in config.yaml and
// approve its ID to grant permissions.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"time"
)

const manifest = `{
  "id": "echo",
  "name": "Echo sample",
  "version": "0.1.0",
  "description": "Echoes invoke payloads back to the host.",
  "api_version": "1",
  "capabilities": ["message.read_metadata"],
  "permissions": ["message.read_metadata"],
  "healthcheck": "/v1/health"
}`

func main() {
	addr := flag.String("addr", "127.0.0.1:9100", "listen address (loopback only)")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/manifest", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(manifest))
	})
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("POST /v1/invoke", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action  string          `json:"action"`
			Payload json.RawMessage `json:"payload"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if req.Action != "echo" {
			http.Error(w, "unknown action", http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]json.RawMessage{"result": req.Payload})
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("echo plugin listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
