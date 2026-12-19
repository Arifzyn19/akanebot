# API_SPEC.md

## Conventions
- Base path: `/api/v1`.
- JSON request/response; UTC RFC3339 timestamps.
- Authentication: bearer API key initially; store only a strong hash.
- Scopes: `sessions:read`, `sessions:write`, `messages:send`, `groups:read`, `plugins:read`, `plugins:manage`, `settings:read`, `settings:write`, `events:read`.
- Standard errors: `{ "error": { "code": "...", "message": "...", "request_id": "..." } }`.
- Paginate list endpoints; enforce request body and upload limits.

## Endpoint groups
### Health
- `GET /health/live`
- `GET /health/ready`
- `GET /version`
- `GET /metrics` (aggregate counters only: sessions, dispatcher, jobs, plugins, WebSocket clients, goroutines, heap; never content, JIDs or secrets)

### Sessions
- `GET /sessions`
- `POST /sessions`
- `GET /sessions/{sessionID}`
- `POST /sessions/{sessionID}/connect`
- `POST /sessions/{sessionID}/disconnect`
- `DELETE /sessions/{sessionID}`
- `GET /sessions/{sessionID}/pairing` (returns pairing state/QR payload only to authorized caller)

### Messages
- `POST /sessions/{sessionID}/messages`
- `GET /sessions/{sessionID}/messages` (metadata only, if enabled)

### Groups
- `GET /sessions/{sessionID}/groups`
- `GET /sessions/{sessionID}/groups/{groupJID}`
- `POST /sessions/{sessionID}/groups/{groupJID}/actions` (allow-listed actions only)

### Plugins
- `GET /plugins`
- `GET /plugins/{pluginID}`
- `POST /plugins/{pluginID}/enable`
- `POST /plugins/{pluginID}/disable`
- `POST /plugins/{pluginID}/reload` (external plugin only where supported)

### Commands and settings
- `GET /commands`
- `GET /settings`
- `PATCH /settings`

### API keys
- `GET /keys` (`settings:read`; never returns hashes or secrets)
- `POST /keys` (`settings:write`; the secret is returned once)
- `POST /keys/{keyID}/rotate` (`settings:write`; revokes the old key)
- `DELETE /keys/{keyID}` (`settings:write`; immediate revocation, not self)

### Automation
- `POST /jobs` (`messages:send`; RFC3339 `run_at`, stored/executed in UTC)
- `GET /jobs?state=...`
- `GET /jobs/{jobID}` (including failed jobs and their classified error)
- `POST /jobs/{jobID}/cancel`

## WebSocket
- Endpoint: `/api/v1/events`.
- Authenticate during handshake using the documented secure mechanism; avoid long-lived credentials in query strings.
- Client can subscribe to allow-listed event topics.
- Server emits event envelope: `id`, `type`, `session_id`, `occurred_at`, `data`, `version`.
- Define heartbeat, maximum subscriptions, payload size, backpressure and reconnect behavior.
- Do not broadcast message content unless the caller has explicit scope and the feature is enabled.

## Contract requirements
- Maintain OpenAPI 3.x document.
- Validate inputs at the boundary.
- Never expose raw library errors, stack traces, device secrets or internal paths.
