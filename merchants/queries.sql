-- name: CreateMerchant :one
INSERT INTO merchants (id, name, api_key_hash)
VALUES ($1, $2, $3)
RETURNING id, name, created_at;

-- name: GetMerchantIDByKeyHash :one
SELECT id FROM merchants WHERE api_key_hash = $1;

-- name: GetMerchant :one
SELECT id, name FROM merchants WHERE id = $1;

-- name: ReplaceAPIKey :exec
-- Also clears any plain-text key left from before keys were hashed.
UPDATE merchants SET api_key_hash = $2, api_key = NULL WHERE id = $1;

-- name: CreateUser :one
INSERT INTO users (id, merchant_id, email, password_salt, password_hash)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (email) DO NOTHING
RETURNING id;

-- name: GetUserByEmail :one
SELECT id, merchant_id, password_salt, password_hash FROM users WHERE email = $1;

-- name: GetUserEmail :one
SELECT email FROM users WHERE id = $1;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at)
VALUES ($1, $2, $3);

-- name: GetSession :one
SELECT s.user_id, u.merchant_id
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.expires_at > now();

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now();
