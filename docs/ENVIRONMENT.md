# Environment variable reference

Every setting can be given in `config.yaml` or overridden by an `AKANE_*`
environment variable. Precedence: defaults < YAML file < environment.
Secrets (`AKANE_DATABASE_URL` password, `AKANE_API_BOOTSTRAP_KEY`) belong in the
environment, never in the file.

## Server

| Variable | YAML | Default | Meaning |
|----------|------|---------|---------|
| `AKANE_SERVER_HOST` | `server.host` | `127.0.0.1` | Bind address. Non-loopback requires `AKANE_SERVER_PUBLIC=true`. |
| `AKANE_SERVER_PORT` | `server.port` | `8080` | Listen port (`0` picks a free port). |
| `AKANE_SERVER_PUBLIC` | `server.public` | `false` | Explicitly allows a non-loopback bind. |
| `AKANE_SERVER_SHUTDOWN_TIMEOUT_SECONDS` | `server.shutdown_timeout_seconds` | `15` | Graceful shutdown budget. |

## Database

| Variable | YAML | Default | Meaning |
|----------|------|---------|---------|
| `AKANE_DATABASE_URL` | `database.url` | — (required) | PostgreSQL DSN. |
| `AKANE_DATABASE_SCHEMA` | `database.schema` | `akane` | Application schema (created/migrated at boot). |
| `AKANE_DATABASE_MAX_CONNS` | `database.max_conns` | `10` | Connection pool size. |
| `AKANE_DATABASE_CONNECT_TIMEOUT_SECONDS` | `database.connect_timeout_seconds` | `10` | Connect budget. |
| `AKANE_DATABASE_PERSIST_MESSAGE_METADATA` | `database.persist_message_metadata` | `false` | Stores metadata only, never bodies. |
| `AKANE_WHATSAPP_STORE_SCHEMA` | `whatsapp.store_schema` | `whatsmeow` | Device store schema; must differ from the app schema. |

`AKANE_TEST_DATABASE_URL` is only read by the test suite; integration tests
skip when it is unset.

## Logging

| Variable | YAML | Default | Meaning |
|----------|------|---------|---------|
| `AKANE_LOGGING_LEVEL` | `logging.level` | `info` | `debug`, `info`, `warn`, `error`. |
| `AKANE_LOGGING_FORMAT` | `logging.format` | `json` | `json` or `text`. Logs go to stderr. |

## API

| Variable | YAML | Default | Meaning |
|----------|------|---------|---------|
| `AKANE_API_BASE_PATH` | `api.base_path` | `/api/v1` | REST prefix. |
| `AKANE_API_CORS_ORIGINS` | `api.cors_origins` | empty | Comma-separated exact browser origins for the dashboard (no wildcard). |
| `AKANE_API_BOOTSTRAP_KEY` | — (env only) | unset | Bearer key inserted once with every scope. 32+ random chars. |

## Commands

| Variable | YAML | Default | Meaning |
|----------|------|---------|---------|
| `AKANE_COMMANDS_ENABLED` | `commands.enabled` | `true` | Chat command processing. |
| `AKANE_COMMANDS_PREFIX` | `commands.prefix` | `!` | Command prefix. |
| `AKANE_COMMANDS_OWNERS` | `commands.owners` | empty | Comma-separated owner JIDs. |
| `AKANE_COMMANDS_ADMINS` | `commands.admins` | empty | Comma-separated admin JIDs. |

## Plugins

| Variable | YAML | Default | Meaning |
|----------|------|---------|---------|
| `AKANE_PLUGINS_ENABLED` | `plugins.enabled` | `true` | Plugin host. |
| `AKANE_PLUGINS_AUTO_START` | `plugins.auto_start` | `false` | Start approved plugins at boot. |
| `AKANE_PLUGINS_APPROVED` | `plugins.approved` | empty | Comma-separated approved plugin IDs. |
| `AKANE_PLUGINS_EXTERNAL` | `plugins.external` | empty | Comma-separated loopback endpoint URLs. |
| `AKANE_PLUGINS_HEALTH_INTERVAL_SECONDS` | `plugins.health_interval_seconds` | `30` | Health probe period. |

## Automation

| Variable | YAML | Default | Meaning |
|----------|------|---------|---------|
| `AKANE_AUTOMATION_ENABLED` | `automation.enabled` | `true` | Durable job scheduler. |
| `AKANE_AUTOMATION_WORKERS` | `automation.workers` | `4` | Concurrent job workers (1–64). |

The remaining automation knobs (`per_session`, `poll_interval_seconds`,
`job_timeout_seconds`, `session_rate_per_second`, `session_burst`) are file-only;
see `config.example.yaml`.

## Runtime-tunable settings

Stored in the database and changed with `PATCH /api/v1/settings`: `commands.prefix`,
`events.message_content` (off by default), `audit.retention_days` (default 30,
purged at startup).
