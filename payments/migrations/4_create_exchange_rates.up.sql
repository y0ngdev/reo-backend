-- Latest accepted rate for each currency, in units per US dollar.
CREATE TABLE exchange_rates (
    currency   CHAR(3)          PRIMARY KEY,
    rate       DOUBLE PRECISION NOT NULL CHECK (rate > 0),
    fetched_at TIMESTAMPTZ      NOT NULL DEFAULT now()
);
