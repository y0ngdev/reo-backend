package payments

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"encore.app/currency"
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
	Failed                Status = "failed"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

type Intent struct {
	ID        string    `json:"id"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
		return nil, invalidArgument("merchant_id, amount, and currency are required")
	}
	code, err := validateCharge(ctx, p.Amount, p.Currency)
	if err != nil {
		return nil, err
	}

	row, err := queries.CreatePI(ctx, db.CreatePIParams{
		ID:         utils.NewID("pi_"),
		MerchantID: p.MerchantID,
		Amount:     p.Amount,
		Currency:   code,
		Status:     string(RequiresPaymentMethod),
		CreatedAt:  time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}

	return toIntent(db.GetPIRow(row)), nil
}

type MerchantParam struct {
	MerchantID string `json:"merchant_id" query:"merchant_id"`
}

//encore:api public method=GET path=/payment_intents/:id
func Get(ctx context.Context, id string, p *MerchantParam) (*Intent, error) {
	if p.MerchantID == "" {
		return nil, invalidArgument("merchant_id is required")
	}

	row, err := queries.GetPI(ctx, db.GetPIParams{ID: id, MerchantID: p.MerchantID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &errs.Error{Code: errs.NotFound, Message: "payment intent not found"}
	}
	if err != nil {
		return nil, err
	}

	return toIntent(row), nil
}

type ListParam struct {
	MerchantID    string `query:"merchant_id"`
	Limit         int    `query:"limit"`
	StartingAfter string `query:"starting_after"`
}

type ListResponse struct {
	Data    []*Intent `json:"data"`
	HasMore bool      `json:"has_more"`
}

// List returns a merchant's payment intents, newest first.
//
//encore:api public method=GET path=/payment_intents
func List(ctx context.Context, p *ListParam) (*ListResponse, error) {
	if p.MerchantID == "" {
		return nil, invalidArgument("merchant_id is required")
	}
	if p.Limit < 0 || p.Limit > maxListLimit {
		return nil, invalidArgument("limit must be between 1 and 100")
	}
	limit := cmp.Or(p.Limit, defaultListLimit)

	// Fetch one extra row to learn whether another page exists.
	rows, err := queries.ListPIs(ctx, db.ListPIsParams{
		MerchantID:    p.MerchantID,
		StartingAfter: p.StartingAfter,
		PageSize:      int32(limit + 1),
	})
	if err != nil {
		return nil, err
	}

	resp := &ListResponse{
		Data:    make([]*Intent, 0, min(len(rows), limit)),
		HasMore: len(rows) > limit,
	}
	for _, row := range rows[:min(len(rows), limit)] {
		resp.Data = append(resp.Data, toIntent(db.GetPIRow(row)))
	}
	return resp, nil
}

// UpdateParam changes only the fields that are set.
type UpdateParam struct {
	MerchantID     string  `json:"merchant_id"`
	Amount         *int64  `json:"amount,omitempty"`
	Currency       *string `json:"currency,omitempty"`
	IdempotencyKey string  `header:"X-Idempotency-Key"`
}

// Update changes an intent that is still waiting for a payment method.
//
//encore:api public method=PATCH path=/payment_intents/:id
func Update(ctx context.Context, id string, p *UpdateParam) (*Intent, error) {
	if p.MerchantID == "" {
		return nil, invalidArgument("merchant_id is required")
	}
	if p.Amount == nil && p.Currency == nil {
		return nil, invalidArgument("amount or currency is required")
	}

	if p.Amount != nil && *p.Amount <= 0 {
		return nil, invalidArgument("amount must be positive")
	}

	// The minimum depends on both fields, so validate the result of the change.
	current, err := Get(ctx, id, &MerchantParam{MerchantID: p.MerchantID})
	if err != nil {
		return nil, err
	}
	if current.Status != RequiresPaymentMethod {
		return nil, wrongStatus(current.Status)
	}

	arg := db.UpdatePIParams{
		ID:               id,
		MerchantID:       p.MerchantID,
		Amount:           current.Amount,
		ExpectedAmount:   current.Amount,
		ExpectedCurrency: current.Currency,
	}
	if p.Amount != nil {
		arg.Amount = *p.Amount
	}
	code := current.Currency
	if p.Currency != nil {
		code = *p.Currency
	}
	if arg.Currency, err = validateCharge(ctx, arg.Amount, code); err != nil {
		return nil, err
	}

	row, err := queries.UpdatePI(ctx, arg)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &errs.Error{Code: errs.Aborted, Message: "payment intent changed during the update, retry"}
	}
	if err != nil {
		return nil, err
	}

	return toIntent(db.GetPIRow(row)), nil
}

// Cancel is the delete operation: the record is kept for payment history.
//
//encore:api public method=POST path=/payment_intents/:id/cancel
func Cancel(ctx context.Context, id string, p *MerchantParam) (*Intent, error) {
	if p.MerchantID == "" {
		return nil, invalidArgument("merchant_id is required")
	}

	row, err := queries.CancelPI(ctx, db.CancelPIParams{ID: id, MerchantID: p.MerchantID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notModifiable(ctx, id, p.MerchantID)
	}
	if err != nil {
		return nil, err
	}

	return toIntent(db.GetPIRow(row)), nil
}

// notModifiable explains why a conditional write matched no row: the intent
// either does not exist for this merchant or is in the wrong status.
func notModifiable(ctx context.Context, id, merchantID string) error {
	intent, err := Get(ctx, id, &MerchantParam{MerchantID: merchantID})
	if err != nil {
		return err
	}
	return wrongStatus(intent.Status)
}

func wrongStatus(status Status) error {
	return &errs.Error{
		Code:    errs.FailedPrecondition,
		Message: "payment intent cannot be changed while " + string(status),
	}
}

// validateCharge checks that amount, in minor units, can be charged in the
// currency, and returns the currency code in upper case.
func validateCharge(ctx context.Context, amount int64, code string) (string, error) {
	code = strings.ToUpper(code)
	if !currency.Enabled(code) {
		return "", invalidArgument("unsupported currency")
	}
	minimum, ok, err := minimumAmount(ctx, code)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", invalidArgument("unsupported currency")
	}
	if amount < minimum {
		return "", invalidArgument(fmt.Sprintf("amount must be at least %d in %s minor units", minimum, code))
	}
	return code, nil
}

func invalidArgument(message string) error {
	return &errs.Error{Code: errs.InvalidArgument, Message: message}
}

func toIntent(row db.GetPIRow) *Intent {
	return &Intent{
		ID:        row.ID,
		Amount:    row.Amount,
		Currency:  row.Currency,
		Status:    Status(row.Status),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}
