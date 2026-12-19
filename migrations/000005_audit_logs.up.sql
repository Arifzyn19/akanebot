-- Append-only audit trail for privileged operations. No message content or
-- secrets: actor/resource are IDs, detail is bounded context.
CREATE TABLE audit_logs (
    id         bigserial   PRIMARY KEY,
    actor      text        NOT NULL,
    action     text        NOT NULL,
    resource   text        NOT NULL DEFAULT '',
    outcome    text        NOT NULL,
    detail     text        NOT NULL DEFAULT '',
    occurred_at timestamptz NOT NULL
);

-- Newest-first reads and retention deletes both use this.
CREATE INDEX audit_logs_occurred_at ON audit_logs (occurred_at);
CREATE INDEX audit_logs_action ON audit_logs (action, occurred_at);
