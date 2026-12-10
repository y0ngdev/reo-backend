package merchants

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"encore.app/authz"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
)

const sessionCookie = "session"

type AuthParams struct {
	Authorization string       `header:"Authorization"` // API clients
	Session       *http.Cookie `cookie:"session"`       // dashboard
}

// Authenticate accepts an API key or a dashboard session. Either way auth.UserID
// returns the merchant ID.
//
//encore:authhandler
func Authenticate(ctx context.Context, p *AuthParams) (auth.UID, *authz.Data, error) {
	// A request that sends an API key is judged by that key alone.
	if p.Authorization != "" {
		apiKey, ok := strings.CutPrefix(p.Authorization, "Bearer ")
		if !ok || apiKey == "" {
			return "", nil, unauthenticated("invalid API key")
		}
		merchantID, err := queries.GetMerchantIDByKeyHash(ctx, hashSecret(apiKey))
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, unauthenticated("invalid API key")
		}
		if err != nil {
			return "", nil, err
		}
		return auth.UID(merchantID), &authz.Data{Method: authz.APIKey}, nil
	}

	if p.Session != nil && p.Session.Value != "" {
		hash := hashSecret(p.Session.Value)
		session, err := queries.GetSession(ctx, hash)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, unauthenticated("session expired, log in again")
		}
		if err != nil {
			return "", nil, err
		}
		data := &authz.Data{Method: authz.Session, UserID: session.UserID, SessionHash: hash}
		return auth.UID(session.MerchantID), data, nil
	}

	return "", nil, unauthenticated("API key or session required")
}

// hashSecret needs no salt or slow hash: API keys and session tokens are long
// and random. Passwords use hashPassword.
func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func unauthenticated(message string) error {
	return &errs.Error{Code: errs.Unauthenticated, Message: message}
}

func permissionDenied(message string) error {
	return &errs.Error{Code: errs.PermissionDenied, Message: message}
}
