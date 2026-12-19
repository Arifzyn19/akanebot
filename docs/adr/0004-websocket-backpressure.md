# ADR 0004 — WebSocket backpressure

Status: accepted (Phase 00)

## Context
`/api/v1/events` fans out session events. A slow consumer must not stall the dispatcher or grow memory without bound.

## Decision
- Each client gets a bounded send queue (default 64 events); the writer goroutine owns the socket.
- On full queue: drop the event and increment a per-client dropped counter. If drops exceed a threshold within a window, close with `1013 Try Again Later` and record the reason. No blocking sends from the dispatcher.
- Slow consumers are disconnected, not silently starved: close reason is logged with `request_id`.
- Limits: max subscriptions per client, max event payload (default 64 KiB), heartbeat ping every 30s with 60s read deadline.
- Reconnect is client-driven; the envelope `id` lets clients detect gaps. No replay buffer in v1.

## Consequences
- High-volume topics may be dropped under load; clients must treat the stream as best-effort.
- Replay/durable cursor is a later enhancement, gated on real demand.
