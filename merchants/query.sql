-- name: ListMerchants :many
SELECT id::text AS id, name, created_at
FROM merchants
ORDER BY created_at DESC NULLS LAST, id;

-- name: CreateMerchant :one
INSERT INTO merchants (name, api_key)
VALUES ($1, $2)
RETURNING id::text AS id, name, created_at;
