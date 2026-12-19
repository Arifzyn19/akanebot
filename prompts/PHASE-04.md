# Phase 04 — Event and messaging engine

Implement normalized inbound events and outbound messaging services.

Requirements:
- Domain DTOs for message, receipt, group and connection events as supported.
- Event dispatcher with bounded worker queues and cancellation.
- Text send first; then supported image/video/audio/document payloads with MIME/size validation.
- Per-session outbound concurrency and rate limits.
- Idempotency and bounded retry strategy; do not retry permanent errors.
- Optional metadata persistence; message body persistence disabled by default.
- Unit and integration tests for event mapping, queue saturation, cancellation, send validation and retries.

Do not add bulk unsolicited messaging. Stop after report.
