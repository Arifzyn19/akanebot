# Release notes template

Copy to `docs/releases/vX.Y.Z.md` and fill every line. Delete the hints.

```markdown
# AkaneBot vX.Y.Z

Released: YYYY-MM-DD
Commit: <git rev-parse HEAD>

## Highlights

- <one line per headline change>

## Added

- <feature> (`<route or command>`)

## Changed

- <behavior change and what operators must do differently>

## Fixed

- <bug> (was: <symptom>)

## Security

- <finding fixed, without exploit detail> (see docs/SECURITY.md)

## Migrations

Schema version: N -> M. Applied automatically at boot, forward only.
Roll back by restoring the backup and the previous binary together
(docs/BACKUP.md).

## Upgrade steps

1. Back up the database.
2. Replace the binary (`bin/akane-server`, `bin/akane`).
3. Restart; confirm `/health/ready` and `/version`.
4. <any manual step: setting change, key rotation, re-pair>

## Artifacts

- linux/amd64, linux/arm64: `akane-server` (static)
- windows/amd64: `akane-server.exe`
- container: `akane:X.Y.Z`

## Known limitations

- <e.g. dashboard is a separate future client; no Redis backend>
```

Rules: never mention an unreleased or unverified platform in Artifacts; a
version ships only when `make check` and the acceptance suite pass on the
commit named above.
