-- Durable automation jobs. Payloads are validated and versioned JSON; message
-- content is never stored (the payload references a chat and text to send).
CREATE TABLE jobs (
    id              text        PRIMARY KEY,
    kind            text        NOT NULL,
    payload_version int         NOT NULL,
    payload         jsonb       NOT NULL,
    state           text        NOT NULL,
    attempts        int         NOT NULL DEFAULT 0,
    max_attempts    int         NOT NULL,
    run_at          timestamptz NOT NULL,
    idempotency_key text,
    session_id      text,
    last_error      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    finished_at     timestamptz
);

-- One live job per idempotency key; a finished job frees the key for reuse.
CREATE UNIQUE INDEX jobs_idempotency_key ON jobs (idempotency_key)
    WHERE idempotency_key IS NOT NULL AND state IN ('pending', 'running');
CREATE INDEX jobs_due ON jobs (run_at) WHERE state = 'pending';
CREATE INDEX jobs_state ON jobs (state, updated_at);
