# Resource limits and failure behavior

What the process bounds, and what happens when each dependency fails. All
limits are conservative defaults; raise them only with measurements.

## Steady-state resources

| Resource | Bound | Where |
|----------|-------|-------|
| DB connections | `database.max_conns` (default 10) | one pgx pool |
| Event queue | bounded, backpressure on publish | `events.Config` |
| Event workers | fixed small pool | dispatcher |
| Job workers | `automation.workers` (default 4, max 64) | scheduler |
| Jobs per session | `automation.per_session` (default 1) | scheduler |
| Job payloads | one text message per job | `jobs` table |
| Outbound rate per session | `session_rate_per_second`/`burst` (2/4) | token bucket |
| WebSocket clients | unbounded count, bounded buffer each | hub |
| WS per-client buffer | small; a slow client is disconnected | hub |
| WS frame size | `wsMaxMessage` | `SetReadLimit` |
| Plugin calls in flight | 4 per plugin | client semaphore |
| Plugin response | 1 MiB | client |
| Plugin call time | 5 s (HTTP client timeout + request deadline) | client |
| HTTP request body | 64 KiB | `MaxBytesReader` |
| HTTP message text | 4096 runes | API validation |
| Dedupe cache | 4096 keys, 5 min | deduper |
| WS tickets | short TTL, swept lazily, one use | tickets |
| Audit rows | purged at startup past `audit.retention_days` | startup |

There is no unbounded queue, map or goroutine per input: every per-input
structure above has a cap or an expiry.

## Failure behavior

### PostgreSQL

- **Down at boot**: startup fails with a connect error and a non-zero exit.
  Nothing half-runs.
- **Down while running**: `/health/ready` returns 503; REST calls that need the
  database return 500 with a classified error; the process keeps serving
  liveness and WebSocket traffic. Reconnect when the database returns.
- **Migration failure**: startup fails; the schema is left at its last
  applied version (migrations run in order).
- **Restore from an old dump**: migrations upgrade forward at boot.

### WhatsApp connection

- **Disconnected transiently**: the session retries with exponential backoff
  and jitter, bounded; a permanent failure (logged out, banned) stops retrying.
- **Logged out**: the session state becomes `logged_out`; re-pair required.
- **Multiple sessions**: independent; one failing session does not touch the
  others.
- Incoming messages are deduplicated, so a reconnect replay is safe.

### Plugins

- A plugin failing health checks `failure_threshold` times is disabled and
  audited.
- A hung plugin is cut off by the 5 s timeout; a slow one is bounded by the
  concurrency cap. Plugin errors never fail the event pipeline.
- External endpoints must be loopback HTTP(S); redirects are not followed.

### Jobs

- Jobs left `running` by a crash are requeued on the next start.
- A failed job retries up to `max_attempts` with backoff, then stays `failed`
  with a classified error (never a raw library error).
- Scheduling is idempotent per `idempotency_key`.

### Shutdown (SIGTERM/SIGINT)

Graceful, inside `server.shutdown_timeout_seconds` (default 15): the HTTP
server stops accepting, sessions disconnect, plugins stop, the scheduler
drains, the event queue drains. Anything still queued past the deadline is
cancelled. Exit code 0 on a clean shutdown.

### Logging

Structured to stderr (`json` or `text`). A full disk breaks logging, not the
bot; rotate externally. No JIDs, QR payloads, keys or message text are logged.

## Capacity notes

- One process serves many sessions; memory grows with sessions, WS clients and
  the dedupe cache, all bounded.
- Media uploads are checked against an allow-list of types and per-kind size caps
  (`messaging.MediaLimits`).
- The dashboard is a separate future client; nothing here assumes a browser.
