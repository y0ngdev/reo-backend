-- updated_at was added to migration 1 after some databases had already applied it.
-- IF NOT EXISTS makes this safe for databases created either way.
ALTER TABLE payment_intents
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
