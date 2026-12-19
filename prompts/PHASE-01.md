# Phase 01 — Core infrastructure

Implement configuration loading and validation, structured logging, app bootstrap/lifecycle, PostgreSQL connectivity, application migrations, readiness/liveness endpoints and graceful shutdown.

Requirements:
- Environment variables override YAML; document precedence.
- Validate required database settings and reject unsafe public API defaults.
- Use connection pooling and startup timeout.
- Separate application schema from `whatsmeow` store schema.
- Add repository interfaces only where a real use case needs them.
- Add integration tests using an isolated PostgreSQL instance (container/test harness where available).
- No WhatsApp client yet.

Acceptance: config tests, migration tests, DB health/readiness tests, shutdown tests, `go test ./...`, `go vet ./...`, build. Report exact commands and stop.
