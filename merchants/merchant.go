package merchants

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"encore.app/merchants/sqlc"
	"encore.dev/beta/errs"
	"encore.dev/storage/sqldb"
)

var merchantDB = sqldb.NewDatabase("merchants", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})

var queries = merchantdb.New(merchantDB.Stdlib())

type Merchant struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	CreatedAt *time.Time `json:"created_at"`
}

type MerchantResponse struct {
	Merchants []Merchant `json:"merchants"`
}

type CreateMerchantParams struct {
	Name string `json:"name"`
}

type CreateMerchantResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	APIKey    string    `json:"api_key"`
}

//encore:api public method=GET path=/merchants
func GetMerchants(ctx context.Context) (*MerchantResponse, error) {
	rows, err := queries.ListMerchants(ctx)
	if err != nil {
		return nil, err
	}

	response := &MerchantResponse{Merchants: make([]Merchant, 0)}
	for _, row := range rows {
		merchant := Merchant{
			ID:   row.ID,
			Name: row.Name,
		}
		if row.CreatedAt.Valid {
			merchant.CreatedAt = &row.CreatedAt.Time
		}
		response.Merchants = append(response.Merchants, merchant)
	}

	return response, nil
}

//encore:api public method=POST path=/merchants
func CreateMerchant(ctx context.Context, p *CreateMerchantParams) (*CreateMerchantResponse, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return nil, &errs.Error{
			Code:    errs.InvalidArgument,
			Message: "name is required",
		}
	}

	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		return nil, err
	}
	apiKey := hex.EncodeToString(keyBytes)

	created, err := queries.CreateMerchant(ctx, merchantdb.CreateMerchantParams{
		Name:   name,
		ApiKey: apiKey,
	})
	if err != nil {
		return nil, err
	}

	response := &CreateMerchantResponse{
		ID:     created.ID,
		Name:   created.Name,
		APIKey: apiKey,
	}
	if createdAt := created.CreatedAt; createdAt.Valid {
		response.CreatedAt = createdAt.Time
	}
	return response, nil
}
