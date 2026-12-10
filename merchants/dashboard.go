package merchants

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"encore.app/authz"
	"encore.app/merchants/db"
	"encore.app/utils"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
)

const (
	sessionLifetime   = 7 * 24 * time.Hour
	minPasswordLength = 12
	// OWASP's recommended work factor for PBKDF2 with SHA-256.
	passwordIterations = 600_000
)

type CreateUserParam struct {
	Email    string `json:"email"`
	Password string `json:"password" encore:"sensitive"`
}

type User struct {
	ID         string `json:"id"`
	MerchantID string `json:"merchant_id"`
	Email      string `json:"email"`
}

// CreateUser adds a dashboard login to a merchant. It is private: there is no
// public sign-up.
//
//encore:api private method=POST path=/merchants/:merchantID/users
func CreateUser(ctx context.Context, merchantID string, p *CreateUserParam) (*User, error) {
	email := normalizeEmail(p.Email)
	if !strings.Contains(email, "@") || len(p.Password) < minPasswordLength {
		return nil, &errs.Error{Code: errs.InvalidArgument, Message: "a valid email and a password of at least 12 characters are required"}
	}
	if _, err := queries.GetMerchant(ctx, merchantID); errors.Is(err, sql.ErrNoRows) {
		return nil, &errs.Error{Code: errs.NotFound, Message: "merchant not found"}
	} else if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	rand.Read(salt) // never returns an error
	hash, err := hashPassword(p.Password, salt)
	if err != nil {
		return nil, err
	}

	id, err := queries.CreateUser(ctx, db.CreateUserParams{
		ID:           utils.NewID("user_"),
		MerchantID:   merchantID,
		Email:        email,
		PasswordSalt: salt,
		PasswordHash: hash,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &errs.Error{Code: errs.AlreadyExists, Message: "email is already registered"}
	}
	if err != nil {
		return nil, err
	}
	return &User{ID: id, MerchantID: merchantID, Email: email}, nil
}

type LoginParam struct {
	Email    string `json:"email"`
	Password string `json:"password" encore:"sensitive"`
	Origin   string `header:"Origin"`
}

type SessionResponse struct {
	SetCookie string `header:"Set-Cookie" encore:"sensitive"`
}

// Login starts a dashboard session and returns it as a cookie.
//
//encore:api public method=POST path=/dashboard/login
func Login(ctx context.Context, p *LoginParam) (*SessionResponse, error) {
	if !authz.AllowedOrigin(p.Origin) {
		return nil, permissionDenied("origin not allowed")
	}

	user, err := queries.GetUserByEmail(ctx, normalizeEmail(p.Email))
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	// Hash even for an unknown email, so timing does not reveal which exist.
	hash, err := hashPassword(p.Password, user.PasswordSalt)
	if err != nil {
		return nil, err
	}
	if !found || subtle.ConstantTimeCompare(hash, user.PasswordHash) != 1 {
		return nil, unauthenticated("wrong email or password")
	}

	if err := queries.DeleteExpiredSessions(ctx, user.ID); err != nil {
		return nil, err
	}
	token := rand.Text()
	err = queries.CreateSession(ctx, db.CreateSessionParams{
		TokenHash: hashSecret(token),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(sessionLifetime),
	})
	if err != nil {
		return nil, err
	}
	return &SessionResponse{SetCookie: cookie(token, int(sessionLifetime.Seconds()))}, nil
}

// Logout ends the current session.
//
//encore:api auth method=POST path=/dashboard/logout tag:session
func Logout(ctx context.Context) (*SessionResponse, error) {
	data, err := sessionData()
	if err != nil {
		return nil, err
	}
	if err := queries.DeleteSession(ctx, data.SessionHash); err != nil {
		return nil, err
	}
	return &SessionResponse{SetCookie: cookie("", -1)}, nil
}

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

// sessionData returns the auth data of a dashboard request.
func sessionData() (*authz.Data, error) {
	data, ok := auth.Data().(*authz.Data)
	if !ok || data.Method != authz.Session {
		return nil, unauthenticated("session required")
	}
	return data, nil
}

func cookie(value string, maxAge int) string {
	return (&http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}).String()
}

func hashPassword(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, passwordIterations, sha256.Size)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
