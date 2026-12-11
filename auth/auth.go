// Package auth authenticates requests, both from API clients and from the
// dashboard, and holds the dashboard's users and sessions. Which endpoints
// accept which credentials is decided by package authz.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"encore.app/auth/db"
	"encore.app/authz"
	"encore.app/organizations"
	"encore.app/utils"
	"encore.app/utils/apperr"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
	"encore.dev/storage/sqldb"
)

var authDB = sqldb.NewDatabase("auth", sqldb.DatabaseConfig{
	Migrations: "./migrations",
})
var queries = db.New(authDB.Stdlib())

type AuthParams struct {
	Authorization string       `header:"Authorization"` // API clients
	Session       *http.Cookie `cookie:"session"`       // dashboard
}

// Authenticate accepts an API key or a dashboard session. Either way auth.UserID
// returns the organization ID, since that is what owns data. The person behind a
// session is in authz.Data.
//
//encore:authhandler
func Authenticate(ctx context.Context, params *AuthParams) (auth.UID, *authz.Data, error) {
	// A request that sends an API key is judged by that key alone.
	if params.Authorization != "" {
		return authenticateAPIKey(ctx, params.Authorization)
	}
	if params.Session != nil && params.Session.Value != "" {
		return authenticateSession(ctx, params.Session.Value)
	}
	return "", nil, apperr.Unauthenticated("API key or session required")
}

func authenticateAPIKey(ctx context.Context, header string) (auth.UID, *authz.Data, error) {
	apiKey, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || apiKey == "" {
		return "", nil, apperr.Unauthenticated("invalid API key")
	}

	key, err := organizations.IdentifyKey(ctx, &organizations.IdentifyKeyParam{APIKey: apiKey})
	if errs.Code(err) == errs.NotFound {
		return "", nil, apperr.Unauthenticated("invalid API key")
	}
	if err != nil {
		return "", nil, err
	}
	return auth.UID(key.OrganizationID), &authz.Data{Method: authz.APIKey}, nil
}

func authenticateSession(ctx context.Context, token string) (auth.UID, *authz.Data, error) {
	tokenHash := utils.HashSecret(token)
	session, err := queries.GetSession(ctx, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, apperr.Unauthenticated("session expired, log in again")
	}
	if err != nil {
		return "", nil, err
	}

	data := &authz.Data{
		Method:       authz.Session,
		UserID:       session.UserID,
		SessionHash:  tokenHash,
		DashboardURL: cfg.DashboardURL(),
	}
	return auth.UID(session.OrganizationID), data, nil
}
