-- People who log in to the dashboard. Each belongs to one merchant.
CREATE TABLE users (
    id            TEXT        PRIMARY KEY,
    merchant_id   TEXT        NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    email         TEXT        NOT NULL UNIQUE,
    password_salt BYTEA       NOT NULL,
    password_hash BYTEA       NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash BYTEA       PRIMARY KEY,
    user_id    TEXT        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX sessions_user_idx ON sessions (user_id);
