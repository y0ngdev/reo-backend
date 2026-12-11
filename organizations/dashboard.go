package organizations

import (
	"context"

	"encore.app/authz"
	"encore.app/organizations/db"
	"encore.app/utils"
	"encore.dev/beta/auth"
)

type APIKeyResponse struct {
	// APIKey is returned only here: just its hash is stored.
	APIKey string `json:"api_key" encore:"sensitive"`
}

// RotateAPIKey replaces the organization's key. The old one stops working at
// once. It takes a session only, so a leaked key cannot be used to issue
// another.
//
//encore:api auth method=POST path=/dashboard/api_key/rotate tag:session
func RotateAPIKey(ctx context.Context) (*APIKeyResponse, error) {
	if _, err := authz.SessionData(); err != nil {
		return nil, err
	}
	uid, _ := auth.UserID()
	apiKey := newAPIKey()
	err := queries.ReplaceAPIKey(ctx, db.ReplaceAPIKeyParams{ID: string(uid), ApiKeyHash: utils.HashSecret(apiKey)})
	if err != nil {
		return nil, err
	}
	return &APIKeyResponse{APIKey: apiKey}, nil
}
