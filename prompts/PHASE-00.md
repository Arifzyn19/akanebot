# Phase 00 — Specification, dependency validation and repository foundation

You are the lead Go architect for AkaneBot. Read every document in `docs/` and follow `docs/AGENTS.md`.

## Objectives
1. Validate current official documentation and compatibility for Go, `whatsmeow`, PostgreSQL driver, HTTP router, WebSocket implementation, migration tool and configuration library.
2. Confirm the supported `whatsmeow` SQL store behavior with PostgreSQL and identify schema/bootstrap requirements.
3. Choose a minimal dependency set; record exact versions and reasons.
4. Create the repository skeleton, `go.mod`, Makefile/Taskfile (choose one), `.gitignore`, `config.example.yaml`, README and developer commands.
5. Add architecture decision records for session store, API auth, external plugin transport and WebSocket backpressure.
6. Do not implement WhatsApp connection logic yet.

## Constraints
- Universal Linux/Windows target; Docker later.
- PostgreSQL is the only required database.
- Modular monolith, API-first, dashboard later.
- Do not use Go's native `plugin` package as the extension foundation.
- No unnecessary Redis dependency in v1.

## Acceptance
- `go test ./...`, `go vet ./...` and build skeleton succeed.
- Docs reflect verified dependency decisions.
- No secrets or generated session data committed.

## Report
Provide dependency/version table, decisions, repository tree, commands executed, tests and blockers. Stop after Phase 00.
