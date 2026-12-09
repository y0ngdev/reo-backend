package payments

import (
	"context"
	"sync"
	"time"

	"encore.app/db"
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
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	IdempotencyKey string `header:"X-Idempotency-Key"`
}

var (
	mu sync.Mutex
)
var pidb = sqldb.NewDatabase("todo", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})
var queries = db.New(pidb.Stdlib())

//encore:api public method=POST path=/payment_intents
func Create(ctx context.Context, p *CreateParam) (*Intent, error) {
	if p.Amount <= 0 || p.Currency == "" {
		return nil, &errs.Error{Code: errs.InvalidArgument, Message: "amount and currency are required"}
	}
	mu.Lock()
	defer mu.Unlock()

	intent := &Intent{
		ID:        utils.NewID("pi_"),
		Amount:    p.Amount,
		Currency:  p.Currency,
		Status:    RequiresPaymentMethod,
		CreatedAt: time.Now().UTC(),
	}
	return intent, nil
}
