# ADR 0001 — WhatsApp session store

Status: accepted (Phase 00)

## Context
Sessions must persist across restarts on both Linux and Windows, with PostgreSQL as the only required database.

## Decision
Use `whatsmeow`'s `store/sqlstore` with the registered `pgx` `database/sql` driver, pointed at the application PostgreSQL instance but in a dedicated schema (`whatsmeow` by default, configurable via `whatsapp.store_schema`).

- Bootstrap with `postgres.EnsureSchema` + `sqlstore.New(ctx, "pgx", dsn+search_path, log)`; it runs `Upgrade` automatically. Verified: 17 `whatsmeow_*` tables in the dedicated schema on PostgreSQL 15.
- The `"postgres"` mentioned in older notes is the backend; whatsmeow calls `sql.Open` itself, so the caller must register a driver and pass its name.
- Treat the schema as **library-owned**: never edit it in app migrations, never `DROP` individual columns.
- App migrations (`migrations/`) only own application tables. They must not reference whatsmeow tables.
- Backups include both schemas. Restore order: app migrations → start bot (whatsmeow `Upgrade` runs) → verify pairing.
- `GetDevice`/`GetFirstDevice` require a context and are called only inside `internal/whatsapp`.

## Consequences
- No SQLite fallback for v1; tests that need a store require PostgreSQL (or the whatsmeow in-memory `store` package for pure unit tests).
- Upgrading `whatsmeow` may migrate the device schema; pin the version and read release notes before bumping.
