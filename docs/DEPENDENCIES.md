# Dependencies — Phase 00 decisions

Verified against the Go module proxy and upstream docs on 2026-12-19.
Build toolchain: **Go 1.27.5** (module minimum `go 1.26.0`, pinned by `whatsmeow`).

## Direct dependencies

| Module | Version | Why |
| --- | --- | --- |
| `go.mau.fi/whatsmeow` | `v0.0.0-20261216173742-6986d8707c02` | WhatsApp multi-device transport; isolated in `internal/whatsapp`. |
| `github.com/jackc/pgx/v5` | `v5.13.0` | PostgreSQL driver + pool; also provides the `pgx` `database/sql` driver for whatsmeow. |
| `github.com/mdp/qrterminal/v3` | `v3.2.1` | Render pairing QR in the local `akane` CLI only. |
| `github.com/coder/websocket` | `v1.8.16` (transitive) | WebSocket server in Phase 08; pinned by whatsmeow today. |
| `github.com/golang-migrate/migrate/v4` | `v4.20.1` | Versioned SQL migrations; `database/pgx/v5` driver verified to exist. |
| `gopkg.in/yaml.v3` | `v3.0.1` | Parse `config.yaml`. |
| `golang.org/x/time` | `v0.16.0` | `rate.Limiter` for per-session outbound throttling (Phase 04). |

`go.mod` pins only modules currently imported. `coder/websocket` comes in transitively via `whatsmeow`; when Phase 08 imports it directly, bump to the verified `v1.8.17` with `go get github.com/coder/websocket@v1.8.17`.

## Verified `whatsmeow` facts

- Requires `go 1.26.0` minimum; upstream pins toolchain `go1.27.5`.
- SQL store: `store/sqlstore`. Pass dialect `"pgx"` with `github.com/jackc/pgx/v5/stdlib` registered (whatsmeow calls `sql.Open` directly and does not register a driver; `"pgx"` is normalized to PostgreSQL by its `dbutil`). Docs/ADR text that says "postgres" refers to the backend, not the driver string.
- `sqlstore.New(ctx, dialect, address, log)` opens the DB **and runs `Upgrade` automatically**; schema must already exist and be selected via `search_path` in the DSN.
- Verified against PostgreSQL 15: 17 `whatsmeow_*` tables created inside the configured schema (`whatsmeow_device`, `whatsmeow_sessions`, `whatsmeow_pre_keys`, `whatsmeow_app_state_*`, ...).
- `GetFirstDevice(ctx)` / `GetDevice(jid)` return fully wired devices; `NewDevice()` returns an unpersisted device.
- Container exposes `LIDMap` for LID→PN lookups; useful when normalizing JIDs.

## Rejected / deferred

| Option | Decision |
| --- | --- |
| HTTP router (`chi`) | Deferred. Go 1.22+ `net/http` mux patterns cover Phase 01/08; add a router only if middleware needs justify it. |
| Config library (`koanf`/`viper`) | Rejected for v1. `yaml.v3` + env overrides is enough; fewer deps to audit. |
| Redis | Rejected: PostgreSQL only for v1 (queue/jobs live in `jobs` table). |
| Go `plugin` package | Prohibited as extension base; external plugins use the RPC/HTTP contract. |
| Argon2/bcrypt for API keys | Not needed: keys are 256-bit random, so lookup uses SHA-256 + prefix index (ADR 0002). |
