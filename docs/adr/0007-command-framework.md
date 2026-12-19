# ADR 0007 — Command framework boundaries

Status: accepted (Phase 05)

## Context
Commands must be transport-neutral, testable without WhatsApp, and safe by default: no shell, no eval, no direct database or session-manager access. The same registry will later back `GET /commands`, so metadata and execution must be separated.

## Decision
- **Domain types only** in `internal/domain/command`: role, category, metadata, invocation, result, and user-safe error mapping. Nothing imports the adapter.
- **Parser** (`commands.Parse`) is pure: prefix check, whitespace splitting, quoted arguments (`"` and `'`), backslash escapes, and explicit errors (`ErrNotCommand`, `ErrEmptyCommand`, `ErrUnterminatedQuote`, `ErrBadEscape`). A malformed call is answered, never silently ignored.
- **Registry** rejects duplicate names and aliases at startup instead of overwriting. Lookup is case-insensitive; listings are deduplicated and sorted.
- **Middleware chain order is fixed**: role gating (`owner-only` / `admin-only`) → group-only → feature flag → cooldown → configured middleware → handler. A denial short-circuits everything after it, including custom middleware.
- **Context carries capabilities, not internals**: the normalized event, session ID, parsed invocation, a `Reply` function bound to the invoking chat, read-only `Diagnostics`, visible command metadata, and the prefix. Commands never receive the session manager, client, pool, or HTTP request.
- **Roles** come from an injected `RoleResolver`. v1 ships a static JID list from config (`commands.owners`, `commands.admins`); an empty list means nobody is privileged.
- **Cooldowns** are keyed by session + chat + sender + command, so one chat cannot throttle another. Memory is capped and the clock is injectable for tests.
- **Output safety**: handlers return text; the router clamps length, maps errors through `command.UserMessage`, and turns panics into `ErrPanic` instead of killing a dispatcher worker. Raw errors are logged, never sent.
- **Replies go through the messaging service** (`commandReplier` → `messaging.Service.SendText`), so rate limits, retries and idempotency from Phase 04 still apply.
- **Wiring**: the dispatcher handler invokes the framework for inbound text events; execution is bounded by the worker pool, not by spawning a goroutine per message.

## Consequences
- `!help` reflects exactly what the caller may run; privileged commands are invisible rather than denied-with-hint.
- Unknown commands receive a generic reply; if group noise becomes a problem, silence-unknown-in-groups is a config change, not a redesign.
- Command state (cooldown) is in-process; a restart clears it. Durable limits belong to the API/job layer.
- Per-command audit logging is minimal (info on failure, warn on reply failure); Phase 10 owns structured auditing.
