CREATE TABLE payment_intents (
                                 id          TEXT PRIMARY KEY,
                                 organization_id TEXT        NOT NULL,
                                 amount      BIGINT      NOT NULL CHECK (amount > 0),
                                 currency    CHAR(3)     NOT NULL,
                                 status      TEXT        NOT NULL DEFAULT 'requires_payment_method'
                                     CHECK (status IN ('requires_payment_method','processing','succeeded','canceled')),
                                 created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
                                updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX payment_intents_organization_idx ON payment_intents (organization_id, created_at DESC);
