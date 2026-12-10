-- name: CreatePI :one
INSERT INTO payment_intents (id, merchant_id, amount, currency, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $6)
RETURNING id, amount, currency, status, created_at, updated_at;

-- name: GetPI :one
SELECT id, amount, currency, status, created_at, updated_at
FROM payment_intents
WHERE id = $1 AND merchant_id = $2;

-- name: ListPIs :many
-- Newest first. starting_after is the id of the last intent on the previous page.
SELECT p.id, p.amount, p.currency, p.status, p.created_at, p.updated_at
FROM payment_intents p
WHERE p.merchant_id = sqlc.arg(merchant_id)
  AND (
    sqlc.arg(starting_after)::text = ''
    OR (p.created_at, p.id) < (
        SELECT c.created_at, c.id
        FROM payment_intents c
        WHERE c.id = sqlc.arg(starting_after)::text AND c.merchant_id = p.merchant_id
    )
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg(page_size);

-- name: UpdatePI :one
UPDATE payment_intents
SET amount     = COALESCE(sqlc.narg(amount), amount),
    currency   = COALESCE(sqlc.narg(currency), currency),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND merchant_id = sqlc.arg(merchant_id)
  AND status = 'requires_payment_method'
RETURNING id, amount, currency, status, created_at, updated_at;

-- name: CancelPI :one
-- Canceling an already canceled intent succeeds and changes nothing.
UPDATE payment_intents
SET status     = 'canceled',
    updated_at = CASE WHEN status = 'canceled' THEN updated_at ELSE now() END
WHERE id = $1
  AND merchant_id = $2
  AND status IN ('requires_payment_method', 'canceled')
RETURNING id, amount, currency, status, created_at, updated_at;
