# Data retention and deletion policy

Applies to every store AkaneBot writes to. Retention is explicit: nothing is
kept "forever by accident", and nothing is purged silently without a log line.

## What is stored

| Data | Where | Default retention | Controls |
|------|-------|-------------------|----------|
| WhatsApp device/session state | `whatsapp.store_schema` (whatsmeow tables) | until the device is deleted | `DELETE /api/v1/sessions/{id}`; `akane devices`; remove the row set to unlink |
| Message metadata (IDs, JIDs, type, time) — bodies never | `message_metadata` | off by default; when enabled, operator-managed | `database.persist_message_metadata`; delete with SQL below |
| Automation jobs (payload = operator-authored text) | `jobs` | terminal jobs kept; delete via SQL | `DELETE /api/v1/jobs/{id}/cancel` for live jobs; purge SQL |
| API key hashes | `api_keys` | until revoked/deleted | `DELETE /api/v1/keys/{keyID}` (revokes; keeps the record for audit) |
| Audit trail (actors, actions, IDs, outcomes) | `audit_logs` | **30 days** | `audit.retention_days` setting; purged at startup |
| Settings | `settings` | until changed | `PATCH /api/v1/settings` |
| Logs | stderr / file | operator's log rotation | logs carry no JIDs, QR payloads, keys or message text |

Audit entries contain IDs and outcomes, never message content, tokens or
hashes. Message text stored in a job payload is text the operator chose to
schedule; delivered messages are never copied back into storage.

## Purge commands (operator, run deliberately)

```sql
-- Audit (normally automatic): keep the last 30 days.
DELETE FROM akane.audit_logs WHERE occurred_at < now() - interval '30 days';

-- Message metadata, when enabled.
DELETE FROM akane.message_metadata WHERE occurred_at < now() - interval '90 days';

-- Finished jobs older than a month.
DELETE FROM akane.jobs
WHERE state IN ('done', 'failed', 'canceled') AND finished_at < now() - interval '30 days';
```

## Deletion policy

- Deleting a session removes its whatsmeow device rows; message metadata rows
  for that session are removed by the operator's SQL (kept for auditability by
  default).
- Revoked API keys stay as rows (no hash reuse, auditable) but cannot
  authenticate.
- Backups inherit retention: a restore brings back rows that were later
  purged, so backup expiry must match the policy.
