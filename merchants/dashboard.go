package merchants

import (
	"context"

	"encore.app/merchants/db"
	"encore.dev/beta/auth"
)

// Endpoints the dashboard calls once logged in.

type MeResponse struct {
	User         User   `json:"user"`
	MerchantName string `json:"merchant_name"`
}

// Me describes the logged-in user.
//
//encore:api auth method=GET path=/dashboard/me tag:session
func Me(ctx context.Context) (*MeResponse, error) {
	data, err := sessionData()
	if err != nil {
		return nil, err
	}
	uid, _ := auth.UserID()
	merchant, err := queries.GetMerchant(ctx, string(uid))
	if err != nil {
		return nil, err
	}
	email, err := queries.GetUserEmail(ctx, data.UserID)
	if err != nil {
		return nil, err
	}
	return &MeResponse{
		User:         User{ID: data.UserID, MerchantID: merchant.ID, Email: email},
		MerchantName: merchant.Name,
	}, nil
}

type APIKeyResponse struct {
	// APIKey is returned only here: just its hash is stored.
	APIKey string `json:"api_key" encore:"sensitive"`
}

// RotateAPIKey replaces the merchant's key. The old one stops working at once.
// It takes a session only, so a leaked key cannot be used to issue another.
//
//encore:api auth method=POST path=/dashboard/api_key/rotate tag:session
func RotateAPIKey(ctx context.Context) (*APIKeyResponse, error) {
	if _, err := sessionData(); err != nil {
		return nil, err
	}
	uid, _ := auth.UserID()
	apiKey := newAPIKey()
	err := queries.ReplaceAPIKey(ctx, db.ReplaceAPIKeyParams{ID: string(uid), ApiKeyHash: hashSecret(apiKey)})
	if err != nil {
		return nil, err
	}
	return &APIKeyResponse{APIKey: apiKey}, nil
}
