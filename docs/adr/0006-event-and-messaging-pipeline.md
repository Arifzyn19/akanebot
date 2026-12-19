# ADR 0006 — Event pipeline and outbound send policy

Status: accepted (Phase 04)

## Context
Inbound WhatsApp events arrive from the adapter on per-session channels. Outbound sends must respect per-session limits, avoid duplicate delivery on caller retries, and never leak library internals (JIDs, stack traces) to API callers. Optional persistence must be incapable of storing message bodies.

## Decision
- **Normalization boundary.** The adapter emits `whatsapp.Event`; `events.FromWhatsApp` converts to domain `event.Event` (message, receipt, group, connection) and drops malformed payloads. `whatsmeow` types never leave `internal/whatsapp`.
- **Pipeline.** `sessions.Manager` fans out each `RoutedEvent` to subscribers and to a single process-wide sink. The sink converts, dedupes, and enqueues into a bounded `events.Dispatcher` (256 queue, 4 workers).
- **Backpressure.** Producers never block: `TryPublish` returns `ErrQueueFull` and the event is dropped with a warn log. Live message handling must not stall the adapter's pump. `Publish` (blocking, ctx-aware) exists for tests and future callers that can afford it.
- **Shutdown.** `Close` stops accepting, drains the queue, and waits. A cancelled parent context ends the wait immediately; queued work is abandoned rather than blocking shutdown.
- **Dedupe.** `events.Deduper` keeps `session|kind|messageID` for 5 minutes with a hard cap of 4096 keys (bounded memory wins over TTL). Connection events carry no key and are never deduped.
- **Send policy.** `messaging.Service` owns validation (chat/text/media), a per-session token bucket (5/s, burst 5), a per-session concurrency cap (2), bounded retry (3 attempts, 500ms→10s), and idempotency keys (10 min TTL, 1024 entries).
- **Retry classification.** Only `whatsapp.FailureTransient` is retried. Permanent failures fail fast. Errors returned to callers are wrapped with `whatsapp.SafeReason`, never the raw library error.
- **Media validation lives in messaging,** not the adapter: kind allow-list, per-kind byte caps (image 5 MiB, others 16 MiB), per-kind MIME allow-list, and no path separators in document names. The adapter only maps validated bytes to upload/message types.
- **Persistence is metadata-only.** `message_metadata` has no body/media/key columns, so body persistence is impossible by schema, not by flag. `database.persist_message_metadata` defaults to `false`.
- **Schema selection.** The application pool is opened with `search_path=<database.schema>`; queries stay unqualified. The whatsmeow store keeps its own schema via its DSN.

## Consequences
- Dropped events under saturation are logged and counted (`Stats.Rejected`); there is no durable queue yet (Phase 07 `jobs` table is the upgrade path).
- Dedupe and idempotency are in-process; a restart can re-deliver. Durable idempotency belongs in the database when an API exposes send.
- Retries can duplicate a message if the first attempt succeeded but the response was lost; WhatsApp message IDs are not client-supplied, so this is accepted for v1.
