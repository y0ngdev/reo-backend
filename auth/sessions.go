package auth

import (
	"context"
	"crypto/rand"
	"net/http"
	"time"

	"encore.app/auth/db"
	"encore.app/authz"
	"encore.app/organizations"
	"encore.app/utils"
	"encore.app/utils/apperr"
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
	resp, err := organizations.ForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(resp.Memberships) == 0 {
		return nil, apperr.PermissionDenied("you do not belong to an organization")
	}
	// There is no way to switch yet, so a session acts for the first one.
	token, err := startSession(ctx, userID, resp.Memberships[0].OrganizationID)
	if err != nil {
		return nil, err
	}
	return &SessionResponse{SetCookie: cookie(token, int(sessionLifetime.Seconds()))}, nil
}

// Logout ends the current session.
//
//encore:api auth method=POST path=/dashboard/logout tag:session
func Logout(ctx context.Context) (*SessionResponse, error) {
	data, err := authz.SessionData()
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
func startSession(ctx context.Context, userID, organizationID string) (string, error) {
	if err := queries.DeleteExpiredSessions(ctx, userID); err != nil {
		return "", err
	}
	token := rand.Text()
	err := queries.CreateSession(ctx, db.CreateSessionParams{
		TokenHash:      utils.HashSecret(token),
		UserID:         userID,
		OrganizationID: organizationID,
		ExpiresAt:      time.Now().Add(sessionLifetime),
	})
	if err != nil {
		return "", err
	}
	return token, nil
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
