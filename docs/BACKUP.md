# Backup and restore drill

Goal: prove that a lost host can be rebuilt from a PostgreSQL dump, and that
the restored database boots the current binary.

## What must be backed up

1. **PostgreSQL** (the only stateful component): app schema (sessions,
   `api_keys`, `jobs`, `audit_logs`, `settings`, optional `message_metadata`)
   and the whatsmeow schema (linked devices). Losing the whatsmeow schema logs
   every device out and requires re-pairing.
2. `config.yaml` **without secrets**, plus the secrets themselves (API
   bootstrap key, database password) from their real store.
3. Nothing else: session material lives in the database, not on disk.

## Take a backup

```sh
# Logical dump of both schemas, compressed.
pg_dump --format=custom --compress=9 \
  --dbname "$AKANE_DATABASE_URL" \
  --schema akane --schema whatsmeow \
  --file "akane-$(date -u +%Y%m%dT%H%M%SZ).dump"
```

Keep dumps encrypted at rest and off the host. A backup that was never
restored is not a backup.

## Restore drill (run this, don't assume)

On a scratch database, never the live one:

```sh
createdb akane_restore
pg_restore --dbname akane_restore --no-owner --exit-on-error akane-YYYYMMDD.dump
```

Then boot against it and verify:

```sh
AKANE_DATABASE_URL='postgres://.../akane_restore' \
AKANE_WHATSAPP_STORE_SCHEMA=whatsmeow \
AKANE_SERVER_PORT=18090 ./bin/akane-server
# Expect: "migrations applied ... version N", "sessions loaded count>0",
# /health/ready -> ok, then SIGTERM and exit 0.
curl -s localhost:18090/health/ready
```

Checks that matter:

- migration version is current (an older dump upgrades forward on boot);
- paired devices appear (`sessions loaded count`), so re-pairing is not needed;
- API keys authenticate (a known key still works);
- jobs left `running` by the crash are requeued (log line "requeued jobs left
  running by a previous process").

## Upgrade drill

1. Back up first (above).
2. Replace the binary; restart. Migrations apply at boot, forward only.
3. Verify `/health/ready`, a session, and one REST call.
4. Roll back by restoring the dump and the old binary together: a binary older
   than the schema is not supported.

## Cadence

Drill quarterly and before every upgrade that adds a migration. Record the
date, dump size, restore time and any surprise in the operator's run log.
