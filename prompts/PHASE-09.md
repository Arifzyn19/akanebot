# Phase 09 — Automation and jobs

Implement scheduled and event-triggered automation.

Requirements:
- Durable job model and worker lifecycle.
- Idempotency keys, bounded retries, retry classification and failed-job inspection.
- Per-session rate limits and concurrency controls.
- Scheduler timezone behavior documented; persist timestamps in UTC.
- Job payloads validated and versioned.
- Cancellation and graceful shutdown.
- No unsolicited bulk messaging or evasion behavior.

Test duplicate enqueue, crash/restart recovery, retry exhaustion, cancellation and rate limiting. Stop after report.
