# Phase 02 — WhatsApp adapter and single session

Integrate `whatsmeow` only under `internal/whatsapp`. Verify current APIs from official Go docs/source before implementation.

Implement:
- Internal transport-neutral WhatsApp client interface.
- PostgreSQL-backed `whatsmeow` device store with documented schema setup.
- Create/load one device identity and QR pairing flow.
- Connect/disconnect lifecycle and state model.
- Event normalization for connection state and basic incoming message events.
- Safe logging and redaction; QR is available only through an authorized local/API flow.
- Context-aware shutdown and reconnect classification, but keep retry policy conservative.

Do not expose `whatsmeow` types outside the adapter. Add unit tests with fakes and integration tests where practical. Document protocol/terms caveat. Stop after report.
