package merchants

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"encore.app/authz"
	"encore.app/utils/apperr"
	"encore.dev/beta/auth"
)

type AuthParams struct {
	Authorization string       `header:"Authorization"` // API clients
	Session       *http.Cookie `cookie:"session"`       // dashboard
}

// Authenticate accepts an API key or a dashboard session. Either way auth.UserID
// returns the merchant ID.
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

	merchantID, err := queries.GetMerchantIDByKeyHash(ctx, hashSecret(apiKey))
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, apperr.Unauthenticated("invalid API key")
	}
	if err != nil {
		return "", nil, err
	}
	return auth.UID(merchantID), &authz.Data{Method: authz.APIKey}, nil
}

func authenticateSession(ctx context.Context, token string) (auth.UID, *authz.Data, error) {
	tokenHash := hashSecret(token)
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
	return auth.UID(session.MerchantID), data, nil
}

// hashSecret needs no salt or slow hash: API keys and session tokens are long
// and random. Passwords use hashPassword.
func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}
