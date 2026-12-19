# AkaneBot

**AkaneBot** is a universal, modular WhatsApp automation framework written in Go and powered by `whatsmeow`.

## Project decisions

- Universal deployment: Linux, Windows, VPS and Docker.
- WhatsApp transport: `whatsmeow`, isolated behind an internal adapter.
- Application database: PostgreSQL.
- WhatsApp device/session store: PostgreSQL using the supported `whatsmeow` SQL store.
- API: REST + WebSocket.
- Extensions: built-in Go modules, external RPC/HTTP plugins, scripting-ready extension boundary.
- Dashboard: later; API-first contracts are required from the beginning.
- Architecture: modular monolith first; no premature microservices.

## Requirements

- Go **1.27.5** (module minimum `go 1.26.0`; `whatsmeow` pins the toolchain).
- PostgreSQL 14+.

## Quick start

```sh
cp config.example.yaml config.yaml   # then edit; config.yaml is gitignored
make build                           # bin/akane
./bin/akane-server                   # connects, migrates, serves on 127.0.0.1:8080
```

Health: `GET /health/live`, `GET /health/ready`, `GET /version`.

Phase 01 provides config, logging, PostgreSQL pool, migrations, health endpoints and graceful shutdown. Phase 02 adds the isolated `whatsmeow` adapter and local pairing CLI. Phase 04 adds the normalized event pipeline and outbound messaging service. Phase 05 adds the chat command framework. Phase 06 adds the hybrid plugin host; the HTTP API arrives in Phase 08.

## Pairing (local only)

```sh
./bin/akane pair -config config.yaml
```

Renders the QR to the terminal (the only authorized QR flow today), waits for success, and the device is persisted by whatsmeow in `whatsapp.store_schema`. `./bin/akane devices` lists paired JIDs. QR payloads are never logged; whatsmeow debug logs are suppressed for that reason.

## Sessions

The server loads every paired device into the session manager at startup (disconnected; nothing auto-connects yet) and stops them on graceful shutdown. Session IDs are device JIDs; unpaired sessions use `pending:<random>` until pairing succeeds, then re-key to the JID. Reconnect policy: transient failures only, exponential backoff (1s→60s, ±20%, max 10 attempts), reset on connect; see `docs/adr/0005-session-lifecycle.md`. The HTTP session API lands in Phase 08.

## Events and outbound messages

Adapter events are normalized into `internal/domain/event` DTOs and pushed through a bounded dispatcher (256 queued, 4 workers). Producers use `TryPublish`, so a saturated queue drops the event with a warning instead of stalling the WhatsApp client. Redelivered inbound messages are deduped per session/message ID for 5 minutes. See `docs/adr/0006-event-and-messaging-pipeline.md`.

`internal/application/messaging` sends text and image/video/audio/document payloads with per-kind MIME allow-lists and byte caps (image 5 MiB, others 16 MiB), a per-session rate limit (5/s, burst 5), a concurrency cap (2), bounded retries for transient failures only, and optional idempotency keys. Raw library errors never reach callers; only a safe reason is reported.

Message metadata persistence is off by default (`database.persist_message_metadata: false`). The `message_metadata` table has no body or media columns, so enabling it cannot store message content.

## Commands

Inbound text messages starting with the prefix are parsed and dispatched through a fixed middleware chain: role gating, group-only, feature flag, cooldown, then the handler. Quoted arguments are supported (`!echo "hello world"`). Commands receive only capability interfaces — a bound reply function and read-only diagnostics — never the transport, pool or session manager.

Built-ins: `!help` (alias `!h`, `!commands`), `!ping`, `!status`, and owner-only `!diag`. Utilities: `!time [unix]` and `!len <text>`. Owner utility: `!sessions` (safe session ID/state/JID list). Group utilities (group-only): `!ginfo`, `!gadmins`; moderation `!kick`/`!ban`, `!promote`, `!demote`, `!add` (admin-only, bot must be a group admin, max 5 targets, never the bot itself or the group owner); owner-only `!leave`. Cooldowns default to 2s for `ping` and 5s for `status`/`diag`/group commands. Command state is in-process; cooldowns reset on restart. See `docs/adr/0007-command-framework.md`.

Owners and admins are configured by JID list; empty means nobody is privileged:

```yaml
commands:
  enabled: true
  prefix: "!"
  owners: ["628xxx@s.whatsapp.net"]
  admins: []
```

## Group notices

Optional welcome/goodbye messages on group join/leave events, sent through the same rate-limited messaging service. Empty templates disable them. `{user}` expands to the participants (at most 5 listed, then `(+N more)`), `{group}` to the group JID.

```yaml
groups:
  welcome: "welcome {user}"
  goodbye: "goodbye {user}"
```

## Plugins

Extension points are hybrid: compiled-in modules and loopback HTTP/JSON external plugins speaking `/v1/manifest`, `/v1/health` and `/v1/invoke`. Manifests are validated (ID shape, semver, API version, closed permission allow-list, loopback endpoint), and any plugin declaring permissions starts as `pending_approval` until its ID is listed in `plugins.approved`. Requests are capped at 5s and 1 MiB with 4 concurrent calls per plugin; three consecutive health failures disable it. Failures never crash the core process.

```yaml
plugins:
  enabled: true
  auto_start: false
  approved: ["echo"]
  external: ["http://127.0.0.1:9100"]
  health_interval_seconds: 30
  failure_threshold: 3
```

Run the sample: `go run ./plugins/examples/echo-go -addr 127.0.0.1:9100`. Details in `docs/PLUGIN_SYSTEM.md`.

## Configuration

Precedence, lowest to highest: built-in defaults → `config.yaml` → `AKANE_*` environment variables.

| Variable | Overrides |
| --- | --- |
| `AKANE_SERVER_HOST`, `AKANE_SERVER_PORT`, `AKANE_SERVER_PUBLIC` | `server.*` |
| `AKANE_SERVER_SHUTDOWN_TIMEOUT_SECONDS` | `server.shutdown_timeout_seconds` |
| `AKANE_DATABASE_URL`, `AKANE_DATABASE_SCHEMA`, `AKANE_DATABASE_MAX_CONNS` | `database.*` |
| `AKANE_DATABASE_CONNECT_TIMEOUT_SECONDS` | `database.connect_timeout_seconds` |
| `AKANE_DATABASE_PERSIST_MESSAGE_METADATA` | `database.persist_message_metadata` |
| `AKANE_COMMANDS_ENABLED`, `AKANE_COMMANDS_PREFIX` | `commands.enabled`, `commands.prefix` |
| `AKANE_COMMANDS_OWNERS`, `AKANE_COMMANDS_ADMINS` | comma-separated `commands.owners` / `commands.admins` |
| `AKANE_PLUGINS_ENABLED`, `AKANE_PLUGINS_AUTO_START` | `plugins.enabled`, `plugins.auto_start` |
| `AKANE_PLUGINS_APPROVED`, `AKANE_PLUGINS_EXTERNAL` | comma-separated `plugins.approved` / `plugins.external` |
| `AKANE_PLUGINS_HEALTH_INTERVAL_SECONDS` | `plugins.health_interval_seconds` |
| `AKANE_WHATSAPP_STORE_SCHEMA` | `whatsapp.store_schema` |
| `AKANE_LOGGING_LEVEL`, `AKANE_LOGGING_FORMAT` | `logging.*` |
| `AKANE_API_BASE_PATH` | `api.base_path` |

`./bin/akane-server -config path/to/config.yaml` selects a file. Non-loopback `server.host` is rejected unless `server.public: true` is set explicitly. Unknown YAML keys are rejected.

Migrations run automatically at startup in `database.schema` (default `akane`). The `whatsmeow` store schema is separate and library-owned.

## Make targets

| Target | Purpose |
| --- | --- |
| `make build` | Build `bin/akane-server` (server) and `bin/akane` (operator CLI). |
| `make run` | `go run ./cmd/server`. |
| `make test` | Unit tests (`go test ./...`); Postgres integration tests skip without a DSN. |
| `make test-integration` | Requires `AKANE_TEST_DATABASE_URL`; runs all tests including PostgreSQL. |
| `make vet` | `go vet ./...`. |
| `make fmt` | Rewrite formatting with `gofmt`. |
| `make fmt-check` | Fail if any file is not `gofmt`-clean. |
| `make check` | Format check + vet + tests. Run before every phase report. |
| `make tidy` | `go mod tidy`. |

Integration test DSN example:

```sh
export AKANE_TEST_DATABASE_URL='postgres://akane:akane@127.0.0.1:5432/akane_test?sslmode=disable'
make test-integration
```

Dependencies and verified versions: `docs/DEPENDENCIES.md`. Decisions: `docs/adr/`.

## Documentation

See `docs/` for product, architecture, database, API, plugin and security decisions.
See `prompts/` for sequential implementation prompts. Run phases in order and require an audit/report at each phase.

## Important

`whatsmeow` is an unofficial WhatsApp Web Multi-Device implementation, not the official WhatsApp Business Platform. Protocol changes and account restrictions are possible. Use responsibly, respect WhatsApp terms and applicable law, and do not implement unsolicited bulk messaging or evasion features.
