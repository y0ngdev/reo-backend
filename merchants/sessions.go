package merchants

import (
	"context"
	"crypto/rand"
	"net/http"
	"time"

	"encore.app/authz"
	"encore.app/merchants/db"
	"encore.app/utils/apperr"
	"encore.dev/beta/auth"
)

const (
	sessionCookie   = "session"
	sessionLifetime = 7 * 24 * time.Hour
)

type LoginParam struct {
	Email    string `json:"email"`
	Password string `json:"password" encore:"sensitive"`
	Origin   string `header:"Origin"`
}

// SessionResponse sets or clears the session cookie.
type SessionResponse struct {
	SetCookie string `header:"Set-Cookie" encore:"sensitive"`
}

// Login starts a dashboard session and returns it as a cookie.
//
//encore:api public method=POST path=/dashboard/login
func Login(ctx context.Context, params *LoginParam) (*SessionResponse, error) {
	if !authz.AllowedOrigin(params.Origin, cfg.DashboardURL()) {
		return nil, apperr.PermissionDenied("origin not allowed")
	}
	userID, err := checkPassword(ctx, params.Email, params.Password)
	if err != nil {
		return nil, err
	}
	token, err := startSession(ctx, userID)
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
	// A negative age tells the browser to delete the cookie.
	return &SessionResponse{SetCookie: cookie("", -1)}, nil
}

// startSession stores a new session and returns its token. It also removes the
// user's expired sessions.
func startSession(ctx context.Context, userID string) (string, error) {
	if err := queries.DeleteExpiredSessions(ctx, userID); err != nil {
		return "", err
	}
	token := rand.Text()
	err := queries.CreateSession(ctx, db.CreateSessionParams{
		TokenHash: hashSecret(token),
		UserID:    userID,
		ExpiresAt: time.Now().Add(sessionLifetime),
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// sessionData returns the auth data of a dashboard request.
func sessionData() (*authz.Data, error) {
	data, ok := auth.Data().(*authz.Data)
	if !ok || data.Method != authz.Session {
		return nil, apperr.Unauthenticated("session required")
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
