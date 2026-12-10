-- IDs become prefixed strings such as merch_...; existing UUIDs stay valid.
ALTER TABLE merchants
    ALTER COLUMN id DROP DEFAULT,
    ALTER COLUMN id TYPE TEXT;

-- Authenticate by hash. Existing keys keep working.
ALTER TABLE merchants ADD COLUMN api_key_hash BYTEA;
UPDATE merchants SET api_key_hash = sha256(convert_to(api_key, 'UTF8'));
ALTER TABLE merchants
    ALTER COLUMN api_key_hash SET NOT NULL,
    ADD CONSTRAINT merchants_api_key_hash_key UNIQUE (api_key_hash),
    -- New merchants have no plain-text key. The column is left in place so that
    -- existing values are not destroyed; drop it once they are no longer needed.
    ALTER COLUMN api_key DROP NOT NULL;

UPDATE merchants SET created_at = now() WHERE created_at IS NULL;
ALTER TABLE merchants ALTER COLUMN created_at SET NOT NULL;
