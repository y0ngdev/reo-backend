CREATE TABLE organizations (
    id           TEXT        PRIMARY KEY,
    name         TEXT        NOT NULL,
    api_key_hash BYTEA       NOT NULL UNIQUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Who belongs to which organization. Users live in the auth database, so there
-- is no foreign key to them.
CREATE TABLE memberships (
    organization_id TEXT        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id         TEXT        NOT NULL,
    role            TEXT        NOT NULL CHECK (role IN ('owner', 'member')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, user_id)
);

CREATE INDEX memberships_user_idx ON memberships (user_id);
