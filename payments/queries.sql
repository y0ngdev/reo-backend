-- name: CreatePI :one
INSERT INTO payment_intents (id, merchant_id, amount, currency, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, amount, currency, status, created_at;


-- name UpdatePI 