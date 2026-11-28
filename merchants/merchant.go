package merchants

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"strings"
	"time"

	"encore.dev/beta/errs"
	"encore.dev/storage/sqldb"
)

var db = sqldb.NewDatabase("merchants", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})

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
	rows, err := db.Query(ctx, `
		SELECT id::text, name, created_at
		FROM merchants
		ORDER BY created_at DESC NULLS LAST, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	response := &MerchantResponse{Merchants: make([]Merchant, 0)}
	for rows.Next() {
		var merchant Merchant
		var createdAt sql.NullTime
		if err := rows.Scan(&merchant.ID, &merchant.Name, &createdAt); err != nil {
			return nil, err
		}
		if createdAt.Valid {
			merchant.CreatedAt = &createdAt.Time
		}
		response.Merchants = append(response.Merchants, merchant)
	}
	if err := rows.Err(); err != nil {
		return nil, err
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

	var response CreateMerchantResponse
	err := db.QueryRow(ctx, `
		INSERT INTO merchants (name, api_key)
		VALUES ($1, $2)
		RETURNING id::text, name, created_at
	`, name, apiKey).Scan(&response.ID, &response.Name, &response.CreatedAt)
	if err != nil {
		return nil, err
	}

	response.APIKey = apiKey
	return &response, nil
}
