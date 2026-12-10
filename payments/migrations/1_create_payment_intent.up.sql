CREATE TABLE payment_intents (
                                 id          TEXT PRIMARY KEY,
                                 merchant_id TEXT        NOT NULL,
                                 amount      BIGINT      NOT NULL CHECK (amount > 0),
                                 currency    CHAR(3)     NOT NULL,
                                 status      TEXT        NOT NULL DEFAULT 'requires_payment_method'
                                     CHECK (status IN ('requires_payment_method','processing','succeeded','canceled')),
                                 created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
                                updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX payment_intents_merchant_idx ON payment_intents (merchant_id, created_at DESC);
