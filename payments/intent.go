package payments

import (
	"context"
	"time"

	"encore.app/payments/db"
	"encore.app/utils"
	"encore.dev/beta/errs"
	"encore.dev/storage/sqldb"
)

type Status string

const (
	RequiresPaymentMethod Status = "requires_payment_method"
	Processing            Status = "processing"
	Succeeded             Status = "succeeded"
	Canceled              Status = "canceled"
)

type Intent struct {
	ID        string    `json:"id"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
type CreateParam struct {
	MerchantID     string `json:"merchant_id"`
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	IdempotencyKey string `header:"X-Idempotency-Key"`
}

var pidb = sqldb.NewDatabase("payment_intents", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})
var queries = db.New(pidb.Stdlib())

//encore:api public method=POST path=/payment_intents
func Create(ctx context.Context, p *CreateParam) (*Intent, error) {
	if p.MerchantID == "" || p.Amount <= 0 || p.Currency == "" {
		return nil, &errs.Error{Code: errs.InvalidArgument, Message: "merchant_id, amount, and currency are required"}
	}

	row, err := queries.CreatePI(ctx, db.CreatePIParams{
		ID:         utils.NewID("pi_"),
		MerchantID: p.MerchantID,
		Amount:     p.Amount,
		Currency:   p.Currency,
		Status:     string(RequiresPaymentMethod),
		CreatedAt:  time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}

	return &Intent{
		ID:        row.ID,
		Amount:    row.Amount,
		Currency:  row.Currency,
		Status:    Status(row.Status),
		CreatedAt: row.CreatedAt,
	}, nil
}

type UpdateParam struct {
	MerchantID     string `json:"merchant_id"`
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	IdempotencyKey string `header:"X-Idempotency-Key"`
}

func Update(ctx context.Context, p *UpdateParam) (*Intent, error) {

	//queries.
	return nil, nil
}
