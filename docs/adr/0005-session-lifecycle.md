# ADR 0005 — Session lifecycle and reconnect policy

Status: accepted (Phase 03)

## Context
Multiple WhatsApp sessions run in one process. whatsmeow also ships its own auto-reconnect, and overlapping owners would duplicate starts or reconnect storms.

## Decision
- `whatsmeow`'s auto-reconnect is disabled (`EnableAutoReconnect`, `InitialAutoReconnect` false). The session manager is the only reconnect owner.
- One pump goroutine per session consumes adapter events and pairing updates. At most one connect attempt runs at a time (`connecting` flag under the session mutex); repeated `Connect` calls are idempotent.
- Reconnect only when the operator asked for connection (`desired`) and the error classifies as transient (network/context). Unknown errors are permanent.
- Backoff: base 1s, doubling, cap 60s, ±20% jitter, max 10 attempts; attempts reset on `Connected`. `Disconnect` cancels any pending retry.
- `LoggedOut` clears intent. `StreamReplaced` is surfaced as a disconnect reason; the operator decides.
- Session identity: device JID once paired; `pending:<random>` before pairing, re-keyed on pairing success. Unpaired sessions are not persisted.

## Consequences
- Restart restores paired sessions as disconnected; nothing auto-connects until an API or operator connects it.
- Permanent failures fail fast instead of looping, at the cost of manual retry.
- Tests can drive the policy deterministically with fake clients and short backoff configs.
