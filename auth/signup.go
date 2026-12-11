package auth

import (
	"context"
	"strings"

	"encore.app/auth/db"
	"encore.app/authz"
	"encore.app/organizations"
	"encore.app/utils/apperr"
)

type SignUpParam struct {
	OrganizationName string `json:"organization_name"`
	Email            string `json:"email"`
	Password         string `json:"password" encore:"sensitive"`
	Origin           string `header:"Origin"`
}

type SignUpResponse struct {
	SetCookie      string `header:"Set-Cookie" encore:"sensitive"`
	OrganizationID string `json:"organization_id"`
	// APIKey is returned only here: just its hash is stored.
	APIKey string `json:"api_key" encore:"sensitive"`
}

// SignUp creates a user and an organization they own, and logs them in.
//
//encore:api public method=POST path=/dashboard/signup
func SignUp(ctx context.Context, params *SignUpParam) (*SignUpResponse, error) {
	if !authz.AllowedOrigin(params.Origin, cfg.DashboardURL()) {
		return nil, apperr.PermissionDenied("origin not allowed")
	}
	name := strings.TrimSpace(params.OrganizationName)
	if name == "" {
		return nil, apperr.InvalidArgument("organization name is required")
	}
	// Hashing is slow, so do it before the transaction opens.
	user, err := newUser(params.Email, params.Password)
	if err != nil {
		return nil, err
	}

	organization, err := createAccount(ctx, name, user)
	if err != nil {
		return nil, err
	}

	token, err := startSession(ctx, user.ID, organization.ID)
	if err != nil {
		return nil, err
	}
	return &SignUpResponse{
		SetCookie:      cookie(token, int(sessionLifetime.Seconds())),
		OrganizationID: organization.ID,
		APIKey:         organization.APIKey,
	}, nil
}

// createAccount stores the user and the organization they own. The email is
// reserved first, so a taken one creates no organization, and the user is rolled
// back if the organization cannot be created. Only a failed commit can leave an
// organization behind.
func createAccount(ctx context.Context, name string, user db.CreateUserParams) (*organizations.CreateResponse, error) {
	tx, err := authDB.Stdlib().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // does nothing after Commit

	if err := insertUser(ctx, queries.WithTx(tx), user); err != nil {
		return nil, err
	}
	organization, err := organizations.Create(ctx, &organizations.CreateParam{Name: name, OwnerID: user.ID})
	if err != nil {
		return nil, err
	}
	return organization, tx.Commit()
}
