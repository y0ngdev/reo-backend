package merchants

import (
	"context"
	"strings"

	"encore.app/authz"
	"encore.app/utils/apperr"
)

type SignUpParam struct {
	BusinessName string `json:"business_name"`
	Email        string `json:"email"`
	Password     string `json:"password" encore:"sensitive"`
	Origin       string `header:"Origin"`
}

type SignUpResponse struct {
	SetCookie  string `header:"Set-Cookie" encore:"sensitive"`
	MerchantID string `json:"merchant_id"`
	// APIKey is returned only here: just its hash is stored.
	APIKey string `json:"api_key" encore:"sensitive"`
}

// SignUp creates a merchant with its first dashboard user and logs that user in.
//
//encore:api public method=POST path=/dashboard/signup
func SignUp(ctx context.Context, params *SignUpParam) (*SignUpResponse, error) {
	if !authz.AllowedOrigin(params.Origin, cfg.DashboardURL()) {
		return nil, apperr.PermissionDenied("origin not allowed")
	}
	name := strings.TrimSpace(params.BusinessName)
	if name == "" {
		return nil, apperr.InvalidArgument("business name is required")
	}
	// Hashing is slow, so do it before the transaction opens.
	user, err := newUser(params.Email, params.Password)
	if err != nil {
		return nil, err
	}

	// One transaction, so a taken email leaves no merchant without a user.
	tx, err := merchantsDB.Stdlib().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // does nothing after Commit

	txQueries := queries.WithTx(tx)
	merchant, err := createMerchant(ctx, txQueries, name)
	if err != nil {
		return nil, err
	}
	user.MerchantID = merchant.ID
	if err := insertUser(ctx, txQueries, user); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	token, err := startSession(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return &SignUpResponse{
		SetCookie:  cookie(token, int(sessionLifetime.Seconds())),
		MerchantID: merchant.ID,
		APIKey:     merchant.APIKey,
	}, nil
}
