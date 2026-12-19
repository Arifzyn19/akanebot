# ADR 0002 — API authentication

Status: accepted (Phase 00)

## Context
The management API and WebSocket need authentication before the dashboard exists. Keys are self-issued by the operator, not user passwords.

## Decision
- Opaque bearer keys: 32 random bytes, base64url-encoded, shown once at creation.
- Persist `api_keys(id uuid, key_prefix text, key_hash bytea, scopes text[], expires_at, last_used_at, revoked_at)`.
- Store `SHA-256(key)`; keys are high-entropy, so slow password hashes buy nothing. Select by `key_prefix` (first 8 chars), then constant-time compare the hash.
- Scopes exactly as listed in `docs/API_SPEC.md`; authorization checked per route.
- WebSocket: authenticate with the `Authorization` header during handshake using a short-lived ticket minted by `POST /api/v1/events/ticket`; never put the long-lived key in a query string.

## Consequences
- Key rotation = create new, revoke old; no re-hash migration needed.
- A leaked DB yields hashes, not usable keys; a leaked log must never contain the plaintext key.
