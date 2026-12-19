# Phase 03 — Multi-session manager

Build a session manager supporting multiple independent WhatsApp device identities.

Requirements:
- Create/list/get/connect/disconnect/remove sessions.
- One lifecycle owner per session; no shared mutable client state.
- Per-session event routing, status and reconnect policy.
- Prevent concurrent duplicate starts and race conditions.
- Ensure session identity and device store mapping are deterministic.
- Never expose device secrets through API or logs.
- Integration tests for two sessions, restart persistence, concurrent lifecycle calls and isolation.

Do not implement dashboard. Run race tests (`go test -race ./...`) where supported. Stop after report.
