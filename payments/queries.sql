-- name: CreateIntent :one
INSERT INTO payment_intents (id, organization_id, amount, currency, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $6)
RETURNING *;

-- name: GetIntent :one
SELECT * FROM payment_intents
WHERE id = $1 AND organization_id = $2;

-- name: ListIntents :many
-- Newest first. starting_after is the id of the last intent on the previous page.
SELECT p.*
FROM payment_intents p
WHERE p.organization_id = sqlc.arg(organization_id)
  AND (
    sqlc.arg(starting_after)::text = ''
    OR (p.created_at, p.id) < (
        SELECT c.created_at, c.id
        FROM payment_intents c
        WHERE c.id = sqlc.arg(starting_after)::text AND c.organization_id = p.organization_id
    )
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg(page_size);

-- name: UpdateIntent :one
-- The expected_ values stop two concurrent updates from combining into an
-- amount and currency that were never validated together.
UPDATE payment_intents
SET amount     = sqlc.arg(amount),
    currency   = sqlc.arg(currency),
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND organization_id = sqlc.arg(organization_id)
  AND status = 'requires_payment_method'
  AND amount = sqlc.arg(expected_amount)
  AND currency = sqlc.arg(expected_currency)
RETURNING *;

-- name: CancelIntent :one
-- Canceling an already canceled intent succeeds and changes nothing.
UPDATE payment_intents
SET status     = 'canceled',
    updated_at = CASE WHEN status = 'canceled' THEN updated_at ELSE now() END
WHERE id = $1
  AND organization_id = $2
  AND status IN ('requires_payment_method', 'canceled')
RETURNING *;

-- name: GetExchangeRate :one
SELECT rate FROM exchange_rates WHERE currency = $1;

-- name: UpsertExchangeRate :exec
INSERT INTO exchange_rates (currency, rate)
VALUES ($1, $2)
ON CONFLICT (currency) DO UPDATE SET rate = excluded.rate, fetched_at = now();
