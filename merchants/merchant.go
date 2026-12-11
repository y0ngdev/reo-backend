// Package merchants holds merchant accounts and authenticates requests, both
// from API clients and from the dashboard.
package merchants

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"encore.app/merchants/db"
	"encore.app/utils"
	"encore.app/utils/apperr"
	"encore.dev/storage/sqldb"
)

const apiKeyPrefix = "sk_"

var merchantsDB = sqldb.NewDatabase("merchants", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})
var queries = db.New(merchantsDB.Stdlib())

type CreateParam struct {
	Name string `json:"name"`
}

type CreateResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	// APIKey is returned only here: just its hash is stored.
	APIKey string `json:"api_key" encore:"sensitive"`
}

// Create registers a merchant and issues its API key. It is private so that
// only the platform can create accounts.
//
//encore:api private method=POST path=/merchants
func Create(ctx context.Context, params *CreateParam) (*CreateResponse, error) {
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, apperr.InvalidArgument("name is required")
	}
	return createMerchant(ctx, queries, name)
}

// createMerchant stores a merchant with a new API key.
func createMerchant(ctx context.Context, q *db.Queries, name string) (*CreateResponse, error) {
	apiKey := newAPIKey()
	row, err := q.CreateMerchant(ctx, db.CreateMerchantParams{
		ID:         utils.NewID("merch_"),
		Name:       name,
		ApiKeyHash: hashSecret(apiKey),
	})
	if err != nil {
		return nil, err
	}

	return &CreateResponse{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt, APIKey: apiKey}, nil
}

func newAPIKey() string {
	return apiKeyPrefix + rand.Text()
}
