CREATE TABLE payments (
                          id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                          merchant_id UUID REFERENCES merchants(id),
                          amount INTEGER NOT NULL,        -- always store money in CENTS
                          currency CHAR(3) NOT NULL,
                          status TEXT NOT NULL DEFAULT 'pending',
                          idempotency_key TEXT NOT NULL,
                          created_at TIMESTAMPTZ DEFAULT NOW(),

                          UNIQUE(merchant_id, idempotency_key)   -- prevents double-charge at DB level
);
