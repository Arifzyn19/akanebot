-- Optional message METADATA only. There is deliberately no column for message
-- bodies, media, or keys: body persistence is impossible by schema design.
CREATE TABLE message_metadata (
    id           bigserial   PRIMARY KEY,
    session_id   text        NOT NULL,
    message_id   text        NOT NULL,
    direction    text        NOT NULL CHECK (direction IN ('inbound', 'outbound')),
    chat_jid     text        NOT NULL,
    sender_jid   text        NOT NULL DEFAULT '',
    message_type text        NOT NULL,
    occurred_at  timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, direction, message_id)
);

CREATE INDEX message_metadata_occurred_at_idx ON message_metadata (occurred_at);
