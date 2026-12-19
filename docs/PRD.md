# PRD.md — Product Requirements

## Personas
- **Owner:** configures sessions, plugins, commands and access.
- **Operator:** monitors sessions and performs permitted actions.
- **Developer:** builds modules or external plugins.
- **API client:** integrates another service with AkaneBot.

## Functional requirements

### Session management
- Create, list, inspect, connect, disconnect and remove sessions.
- Pair through QR code; support pairing flows exposed by the underlying library.
- Persist device credentials securely in PostgreSQL.
- Isolate event handling, reconnect state and outbound queue per session.
- Expose connection state and last error without leaking credentials.

### Messaging
- Send text and supported media types.
- Normalize incoming messages into an internal event model.
- Support reply/context metadata where available.
- Validate destination, payload size and MIME type.
- Enforce per-session rate limits and bounded retries.

### Command engine
- Configurable prefix, aliases, categories and command metadata.
- Parse arguments and quoted strings.
- Middleware for permission, group-only, owner-only, cooldown and feature flags.
- Return structured command outcomes and safe user-facing errors.
- Commands must not directly access transport or database internals.

### Plugins
- Register built-in modules at startup.
- Discover external plugins through a manifest and configured endpoint/process.
- Validate plugin identity, version, API compatibility and declared capabilities.
- Provide lifecycle, health, timeout, resource and permission boundaries.
- Do not treat third-party plugin output as trusted input.

### API and real-time events
- REST endpoints for sessions, messages, groups, plugins, commands, settings and health.
- WebSocket event stream with authentication, subscriptions and bounded buffers.
- OpenAPI specification generated/maintained with handlers.
- API version prefix `/api/v1`.

### Automation
- Scheduled jobs and event-triggered tasks.
- Durable job records where required.
- Idempotency keys for retryable operations.
- Per-session concurrency and rate limiting.

### Observability
- Structured logs, health/readiness endpoints and metrics.
- Correlation IDs across API, command and WhatsApp event processing.
- Redact tokens, pairing secrets, message content by default and device credentials.

## Non-functional requirements
- Supported platforms: Linux and Windows; Docker images for Linux.
- Configurable data paths and graceful shutdown.
- No unbounded goroutine, queue or WebSocket growth.
- Database migrations are versioned and reversible where practical.
- Unit, integration and contract tests for critical paths.
- No secrets committed to the repository.

## Acceptance criteria for v1
- Can pair and maintain at least one session reliably.
- Can manage multiple sessions without cross-session state leakage.
- Can receive events and send text messages through a tested pipeline.
- Can register built-in and one external sample plugin.
- REST and WebSocket authentication work.
- Database migrations and backup/restore instructions are documented.
- Docker and native binary deployment are reproducible.
