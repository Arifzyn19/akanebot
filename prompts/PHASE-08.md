# Phase 08 — REST API and WebSocket

Implement the full API in `docs/API_SPEC.md`.

Requirements:
- `/api/v1` routes, OpenAPI 3.x contract and request validation.
- Hashed API keys, scopes, expiry, revocation and key rotation.
- Session, messaging, group, plugin, command, settings and health endpoint groups.
- WebSocket authenticated subscriptions with heartbeat, payload limits, backpressure and slow-client policy.
- Pairing QR/state must require a narrowly scoped authenticated request and must not be logged.
- CORS and public bind behavior must be explicit and secure.
- API handlers call application services, not infrastructure repositories.

Add HTTP handler, auth, scope, OpenAPI and WebSocket tests. Stop after report.
