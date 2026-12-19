# ADR 0009 — Durable automation jobs

Status: accepted (Phase 09)

## Context
Scheduled work ("send this at 09:00", "run this command later") must survive restarts, must not run twice, and must not become a bulk-messaging or evasion primitive. ADR 0006 declared the `jobs` table the durable-queue upgrade path; ADR 0007 left durable limits to this layer.

## Decision
- **PostgreSQL is the queue.** One `jobs` table: kind, `payload_version` + `payload` (JSONB envelope `{version, data}`), state (`pending|running|done|failed|canceled`), attempts/max_attempts, `run_at`, nullable `idempotency_key` and `session_id`, `last_error`, timestamps. All timestamps are UTC `timestamptz`.
- **Idempotency is a partial unique index** on `idempotency_key` where state is pending/running. A live duplicate returns the existing job ID with `ErrDuplicate`; a finished job frees the key. `INSERT … ON CONFLICT DO NOTHING` makes this atomic.
- **Claiming uses `FOR UPDATE SKIP LOCKED`**, so several workers (or processes) never take the same job. A single `UPDATE` also increments attempts, so attempts are counted exactly once per claim.
- **Crash recovery is reclaim, not liveness gossip.** On start, jobs left `running` are returned to `pending`. No lease/heartbeat in v1; one scheduler per database is the documented assumption (a lease column is the upgrade path if that changes).
- **Bounded everything**: a fixed worker pool, per-session concurrency semaphore, per-session token bucket (`golang.org/x/time/rate`), capped exponential backoff (`base·2^(n-1)`, max), `max_attempts`, and a per-execution timeout.
- **Retry classification**: executors wrap errors as `Transient` or `Permanent`. Unwrapped errors are transient (bounded by max_attempts); context cancellation during shutdown requeues untouched instead of counting as a failure. Panics are contained and treated as permanent.
- **Validated, versioned payloads**: `ValidatePayload` requires the expected version, rejects unknown fields and empty data. Executors validate again at run time; the store is not trusted. A wrong version fails permanently.
- **No shell, no eval.** v1 ships exactly one kind, `send_text`, which sends one operator-authored message through the messaging service (rate limits/retries still apply). New kinds must be registered in code; a kind that is unknown at run time fails permanently. `run_command` was deliberately not shipped: re-injecting command lines is an eval-shaped capability with no Phase 09 requirement.
- **Timezone behavior**: input may carry an offset (RFC3339) or be a `+duration`; everything is normalized to UTC before storage and execution. There is no local-timezone or "daily at 9am local" mode, and bare times are rejected rather than guessed.
- **Surface**: owner-only chat commands (`!schedule`, `!jobs`) and `POST/GET /api/v1/jobs` + cancel under the `messages:send` scope. Failed jobs are inspectable (`last_error` is a classified message, never a raw library error). Cancellation also cancels the in-flight context.

## Consequences
- Restart safety comes from the database alone; no extra component to deploy.
- One scheduler per database in v1. A second process would still be safe for correctness (claims are atomic) but would round-robin throughput.
- `send_text` can message anyone an operator names; the guard is authorization (owner/API scope), not content heuristics. Bulk fan-out requires explicitly enqueueing N jobs, each rate-limited per session.
