package payments

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"time"

	"encore.app/payments/db"
	"encore.app/utils"
	"encore.app/utils/apperr"
	"encore.dev/storage/sqldb"
)

var paymentsDB = sqldb.NewDatabase("payment_intents", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})
var queries = db.New(paymentsDB.Stdlib())

type Status string

const (
	RequiresPaymentMethod Status = "requires_payment_method"
	Processing            Status = "processing"
	Succeeded             Status = "succeeded"
	Canceled              Status = "canceled"
	Failed                Status = "failed"
)

type Intent struct {
	ID        string    `json:"id"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toIntent(row db.PaymentIntent) *Intent {
	return &Intent{
		ID:        row.ID,
		Amount:    row.Amount,
		Currency:  row.Currency,
		Status:    Status(row.Status),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

// Create

type CreateParam struct {
	Amount         int64  `json:"amount"`
	Currency       string `json:"currency"`
	IdempotencyKey string `header:"X-Idempotency-Key"`
}

//encore:api auth method=POST path=/payment_intents tag:apikey
func Create(ctx context.Context, params *CreateParam) (*Intent, error) {
	organization, err := organizationID()
	if err != nil {
		return nil, err
	}
	if params.Amount <= 0 || params.Currency == "" {
		return nil, apperr.InvalidArgument("amount and currency are required")
	}
	currencyCode, err := validateCharge(ctx, params.Amount, params.Currency)
	if err != nil {
		return nil, err
	}

	row, err := queries.CreateIntent(ctx, db.CreateIntentParams{
		ID:             utils.NewID("pi_"),
		OrganizationID: organization,
		Amount:         params.Amount,
		Currency:       currencyCode,
		Status:         string(RequiresPaymentMethod),
		CreatedAt:      time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return toIntent(row), nil
}

// Read

//encore:api auth method=GET path=/payment_intents/:id tag:apikey tag:session
func Get(ctx context.Context, id string) (*Intent, error) {
	organization, err := organizationID()
	if err != nil {
		return nil, err
	}

	row, err := queries.GetIntent(ctx, db.GetIntentParams{ID: id, OrganizationID: organization})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.NotFound("payment intent not found")
	}
	if err != nil {
		return nil, err
	}
	return toIntent(row), nil
}

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

type ListParam struct {
	Limit         int    `query:"limit"`
	StartingAfter string `query:"starting_after"`
}

type ListResponse struct {
	Data    []*Intent `json:"data"`
	HasMore bool      `json:"has_more"`
}

// List returns an organization's payment intents, newest first.
//
//encore:api auth method=GET path=/payment_intents tag:apikey tag:session
func List(ctx context.Context, params *ListParam) (*ListResponse, error) {
	organization, err := organizationID()
	if err != nil {
		return nil, err
	}
	if params.Limit < 0 || params.Limit > maxListLimit {
		return nil, apperr.InvalidArgument("limit must be between 1 and 100")
	}
	limit := cmp.Or(params.Limit, defaultListLimit)

	// Fetch one extra row to learn whether another page exists.
	rows, err := queries.ListIntents(ctx, db.ListIntentsParams{
		OrganizationID: organization,
		StartingAfter:  params.StartingAfter,
		PageSize:       int32(limit + 1),
	})
	if err != nil {
		return nil, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	intents := make([]*Intent, 0, len(rows))
	for _, row := range rows {
		intents = append(intents, toIntent(row))
	}
	return &ListResponse{Data: intents, HasMore: hasMore}, nil
}

// Update

// UpdateParam changes only the fields that are set.
type UpdateParam struct {
	Amount         *int64  `json:"amount,omitempty"`
	Currency       *string `json:"currency,omitempty"`
	IdempotencyKey string  `header:"X-Idempotency-Key"`
}

// check rejects requests that are wrong whatever the intent holds. It is not
// named Validate, which Encore would run by itself before the handler.
func (p *UpdateParam) check() error {
	if p.Amount == nil && p.Currency == nil {
		return apperr.InvalidArgument("amount or currency is required")
	}
	if p.Amount != nil && *p.Amount <= 0 {
		return apperr.InvalidArgument("amount must be positive")
	}
	return nil
}

// applyTo returns the amount and currency the intent would have after the update.
func (p *UpdateParam) applyTo(intent *Intent) (amount int64, currencyCode string) {
	amount, currencyCode = intent.Amount, intent.Currency
	if p.Amount != nil {
		amount = *p.Amount
	}
	if p.Currency != nil {
		currencyCode = *p.Currency
	}
	return amount, currencyCode
}

// Update changes an intent that is still waiting for a payment method.
//
//encore:api auth method=PATCH path=/payment_intents/:id tag:apikey
func Update(ctx context.Context, id string, params *UpdateParam) (*Intent, error) {
	organization, err := organizationID()
	if err != nil {
		return nil, err
	}
	if err := params.check(); err != nil {
		return nil, err
	}

	current, err := Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.Status != RequiresPaymentMethod {
		return nil, wrongStatus(current.Status)
	}

	// The minimum depends on both fields, so validate them together.
	amount, currencyCode := params.applyTo(current)
	currencyCode, err = validateCharge(ctx, amount, currencyCode)
	if err != nil {
		return nil, err
	}

	row, err := queries.UpdateIntent(ctx, db.UpdateIntentParams{
		ID:               id,
		OrganizationID:   organization,
		Amount:           amount,
		Currency:         currencyCode,
		ExpectedAmount:   current.Amount,
		ExpectedCurrency: current.Currency,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.Aborted("payment intent changed during the update, retry")
	}
	if err != nil {
		return nil, err
	}
	return toIntent(row), nil
}

// Cancel

// Cancel is the delete operation: the record is kept for payment history.
//
//encore:api auth method=POST path=/payment_intents/:id/cancel tag:apikey
func Cancel(ctx context.Context, id string) (*Intent, error) {
	organization, err := organizationID()
	if err != nil {
		return nil, err
	}

	row, err := queries.CancelIntent(ctx, db.CancelIntentParams{ID: id, OrganizationID: organization})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, whyNotCancelable(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	return toIntent(row), nil
}

// whyNotCancelable explains why no row was canceled: the intent either does not
// exist for this organization or is in the wrong status.
func whyNotCancelable(ctx context.Context, id string) error {
	intent, err := Get(ctx, id)
	if err != nil {
		return err
	}
	return wrongStatus(intent.Status)
}

func wrongStatus(status Status) error {
	return apperr.FailedPrecondition("payment intent cannot be changed while " + string(status))
}
