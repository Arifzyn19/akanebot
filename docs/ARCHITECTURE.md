# ARCHITECTURE.md

## Architecture style
Start as a modular monolith with explicit package boundaries. Split services only when operational evidence justifies it.

## High-level flow
1. WhatsApp adapter receives a `whatsmeow` event.
2. Adapter maps it into a transport-neutral domain event.
3. Event dispatcher applies validation, deduplication and middleware.
4. Command router or event subscribers process it.
5. Application services request outbound actions through the WhatsApp port.
6. Repositories persist application state in PostgreSQL.
7. API/WebSocket expose controlled operations and event notifications.

## Layers
- **Transport adapters:** WhatsApp (`whatsmeow`), HTTP, WebSocket.
- **Application:** session use cases, messaging, command dispatch, plugin management, automation.
- **Domain:** session, message, command, plugin, policy and job models.
- **Infrastructure:** PostgreSQL, migrations, queue, logging, config, external providers.

## Key boundaries
- `internal/whatsapp` is the only area allowed to depend directly on `whatsmeow`.
- Domain/application packages must not expose `whatsmeow` types.
- API handlers call application services, never repositories directly.
- Plugins receive versioned DTOs and capability-scoped interfaces, not internal pointers.
- Dashboard is a separate future client of the public API.

## Suggested repository layout
```text
akane-bot/
├── cmd/
│   ├── server/
│   └── akane/
├── internal/
│   ├── app/
│   ├── domain/
│   ├── application/
│   │   ├── sessions/
│   │   ├── messaging/
│   │   ├── commands/
│   │   ├── plugins/
│   │   └── automation/
│   ├── whatsapp/
│   ├── api/
│   │   ├── http/
│   │   └── websocket/
│   ├── infrastructure/
│   │   ├── postgres/
│   │   ├── logging/
│   │   └── config/
│   └── platform/
├── plugins/
│   └── examples/
├── migrations/
├── api/
│   └── openapi/
├── deployments/
│   └── docker/
├── docs/
├── prompts/
├── tests/
├── go.mod
├── go.sum
├── config.example.yaml
├── Dockerfile
└── README.md
```

## Concurrency
- One lifecycle owner per session.
- Use bounded worker pools for outbound jobs.
- Serialize state-changing operations per session where required.
- Never hold database transactions while performing network I/O.
- Use context cancellation and deadlines on all external operations.

## Failure handling
- Reconnect with capped exponential backoff and jitter.
- Distinguish transient, permanent and authentication errors.
- Use bounded retries and dead-letter/error records for exhausted jobs.
- WebSocket clients with slow consumers must be disconnected or have events dropped according to documented policy.
