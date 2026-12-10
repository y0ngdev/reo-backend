// Package merchants holds merchant accounts and authenticates their API keys.
package merchants

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strings"
	"time"

	"encore.app/merchants/db"
	"encore.app/utils"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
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
func Create(ctx context.Context, p *CreateParam) (*CreateResponse, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return nil, &errs.Error{Code: errs.InvalidArgument, Message: "name is required"}
	}

	apiKey := apiKeyPrefix + rand.Text()
	row, err := queries.CreateMerchant(ctx, db.CreateMerchantParams{
		ID:         utils.NewID("merch_"),
		Name:       name,
		ApiKeyHash: hashKey(apiKey),
	})
	if err != nil {
		return nil, err
	}

	return &CreateResponse{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt, APIKey: apiKey}, nil
}

// Authenticate resolves the API key in "Authorization: Bearer <key>" to the
// merchant ID, which endpoints read with auth.UserID.
//
//encore:authhandler
func Authenticate(ctx context.Context, apiKey string) (auth.UID, error) {
	invalid := &errs.Error{Code: errs.Unauthenticated, Message: "invalid API key"}
	// Keys issued before the sk_ prefix are still valid, so it is not required.
	if apiKey == "" {
		return "", invalid
	}

	id, err := queries.GetMerchantIDByKeyHash(ctx, hashKey(apiKey))
	if errors.Is(err, sql.ErrNoRows) {
		return "", invalid
	}
	if err != nil {
		return "", err
	}
	return auth.UID(id), nil
}

// hashKey needs no salt or slow hash because keys are long and random.
func hashKey(apiKey string) []byte {
	sum := sha256.Sum256([]byte(apiKey))
	return sum[:]
}
