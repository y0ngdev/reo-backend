-- name: CreateUser :one
INSERT INTO users (id, email, password_salt, password_hash)
VALUES ($1, $2, $3, $4)
ON CONFLICT (email) DO NOTHING
RETURNING id;

-- name: GetUserByEmail :one
SELECT id, password_salt, password_hash FROM users WHERE email = $1;

-- name: GetUserEmail :one
SELECT email FROM users WHERE id = $1;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, organization_id, expires_at)
VALUES ($1, $2, $3, $4);

-- name: GetSession :one
SELECT user_id, organization_id
FROM sessions
WHERE token_hash = $1 AND expires_at > now();

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now();
