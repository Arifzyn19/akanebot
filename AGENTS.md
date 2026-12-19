# AGENTS.md — AkaneBot (root)

Spec-first repo. Phases 00–07 done (infra, whatsmeow adapter, session manager, event/messaging engine, command framework, hybrid plugin host, built-in modules); Phase 08 is next.

## Read first
- `docs/AGENTS.md` — coding rules, Go standards, phase-completion report template. Obey it; not duplicated here.
- `docs/` — spec of record (PRODUCT, PRD, ARCHITECTURE, DATABASE, API_SPEC, PLUGIN_SYSTEM, SECURITY, ROADMAP).

## Workflow
- Implement **one phase at a time**, in order: `prompts/PHASE-INDEX.md` → `prompts/PHASE-NN.md` + `docs/AGENTS.md`.
- Do not start later-phase features early. Stop after the phase and emit the completion report (8 fields, explicit go/no-go).
- Success criteria are per-phase: see `## Acceptance` in each `prompts/PHASE-NN.md`. Verify with `go test ./...`, `go vet ./...`, `gofmt`.

## Hard constraints (from docs)
- `whatsmeow` imports only inside `internal/whatsapp`; no `whatsmeow` types in domain/application.
- PostgreSQL only for v1. No Redis. No Go native `plugin` package as extension base.
- Modular monolith; API base `/api/v1`; REST + WebSocket, OpenAPI 3.x maintained.
- Dashboard is a separate future client — backend is API-first.
- Prohibited: unrestricted shell/eval, secrets in URLs, TLS-verify off, spam/ban-evasion. Never commit secrets, session DBs, QR payloads, message dumps.

Install `whatsmeow` current API from official docs before coding; pin versions (Phase 00 records the table).
