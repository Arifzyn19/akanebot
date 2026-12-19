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

Phase 01 provides config, logging, PostgreSQL pool, migrations, health endpoints and graceful shutdown. Phase 02 adds the isolated `whatsmeow` adapter and local pairing CLI; the HTTP API arrives in Phase 08.

## Pairing (local only)

```sh
./bin/akane pair -config config.yaml
```

Renders the QR to the terminal (the only authorized QR flow today), waits for success, and the device is persisted by whatsmeow in `whatsapp.store_schema`. `./bin/akane devices` lists paired JIDs. QR payloads are never logged; whatsmeow debug logs are suppressed for that reason.

## Sessions

The server loads every paired device into the session manager at startup (disconnected; nothing auto-connects yet) and stops them on graceful shutdown. Session IDs are device JIDs; unpaired sessions use `pending:<random>` until pairing succeeds, then re-key to the JID. Reconnect policy: transient failures only, exponential backoff (1s→60s, ±20%, max 10 attempts), reset on connect; see `docs/adr/0005-session-lifecycle.md`. The HTTP session API lands in Phase 08.

## Configuration

Precedence, lowest to highest: built-in defaults → `config.yaml` → `AKANE_*` environment variables.

| Variable | Overrides |
| --- | --- |
| `AKANE_SERVER_HOST`, `AKANE_SERVER_PORT`, `AKANE_SERVER_PUBLIC` | `server.*` |
| `AKANE_SERVER_SHUTDOWN_TIMEOUT_SECONDS` | `server.shutdown_timeout_seconds` |
| `AKANE_DATABASE_URL`, `AKANE_DATABASE_SCHEMA`, `AKANE_DATABASE_MAX_CONNS` | `database.*` |
| `AKANE_DATABASE_CONNECT_TIMEOUT_SECONDS` | `database.connect_timeout_seconds` |
| `AKANE_WHATSAPP_STORE_SCHEMA` | `whatsapp.store_schema` |
| `AKANE_LOGGING_LEVEL`, `AKANE_LOGGING_FORMAT` | `logging.*` |
| `AKANE_API_BASE_PATH` | `api.base_path` |

`./bin/akane-server -config path/to/config.yaml` selects a file. Non-loopback `server.host` is rejected unless `server.public: true` is set explicitly. Unknown YAML keys are rejected.

Migrations run automatically at startup in `database.schema` (default `akane`). The `whatsmeow` store schema is separate and library-owned.

## Commands

| Command | Purpose |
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
