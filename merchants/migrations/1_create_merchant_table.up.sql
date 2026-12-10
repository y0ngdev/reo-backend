CREATE TABLE merchants (
                           id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
                           name TEXT NOT NULL,
                           api_key TEXT UNIQUE NOT NULL,
                           created_at TIMESTAMPTZ DEFAULT NOW()
);
