-- API keys: only a SHA-256 hash of the bearer key is stored.
CREATE TABLE api_keys (
    id           text        PRIMARY KEY,
    key_prefix   text        NOT NULL UNIQUE,
    key_hash     bytea       NOT NULL,
    scopes       text[]      NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz,
    last_used_at timestamptz,
    revoked_at   timestamptz
);
