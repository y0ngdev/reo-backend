-- name: CreateMerchant :one
INSERT INTO merchants (id, name, api_key_hash)
VALUES ($1, $2, $3)
RETURNING id, name, created_at;

-- name: GetMerchantIDByKeyHash :one
SELECT id FROM merchants WHERE api_key_hash = $1;
