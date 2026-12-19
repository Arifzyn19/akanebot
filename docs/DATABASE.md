# DATABASE.md

## Database decision
PostgreSQL is the only required database for the initial target. Use it for application data and, where supported by the selected `whatsmeow` SQL store version, the WhatsApp device store. Keep device-store schema ownership separate from application migrations.

## Core tables (application-owned)
- `sessions`: internal session ID, label, status, created/updated timestamps, safe metadata.
- `users`: normalized WhatsApp JID, display metadata, timestamps.
- `groups`: group JID, subject, safe metadata, timestamps.
- `group_members`: group/user relationship and role metadata.
- `messages`: optional metadata/indexing only; avoid storing full message bodies by default.
- `plugin_registry`: plugin ID, version, type, state, manifest checksum, timestamps.
- `plugin_permissions`: plugin capability grants.
- `api_keys`: hashed key, scopes, expiry, last-used timestamp, revoked timestamp.
- `jobs`: kind, versioned JSONB payload, state (`pending|running|done|failed|canceled`), attempts/max_attempts, UTC `run_at`, nullable idempotency key (partial unique index over live jobs) and session ID, classified `last_error`, timestamps.
- `audit_logs`: actor, action, resource, outcome, timestamp, redacted metadata.
- `settings`: scoped key/value configuration with secret references, not plaintext secrets.

## Data rules
- Use UUIDs for internal IDs.
- Store WhatsApp JIDs in canonical string form with validation.
- Use `timestamptz` in UTC.
- Add indexes for session/status, JID, job state/schedule, plugin state and audit time.
- Apply retention policies to logs and optional message metadata.
- Never store access tokens or device secrets in plaintext application tables.

## Migrations
- Use a versioned migration tool: **golang-migrate v4** (`database/pgx/v5` driver), pinned in `go.mod`.
- Migrations must be deterministic and tested against an empty database and an upgrade fixture.
- Keep `whatsmeow` store schema migration separate from app-owned migrations.
- Document backup, restore and upgrade procedure.
