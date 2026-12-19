-- Baseline application schema. The whatsmeow device store lives in its own
-- schema (default "whatsmeow") and is migrated by whatsmeow itself.
CREATE TABLE settings (
    key        text        PRIMARY KEY,
    value      jsonb       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
