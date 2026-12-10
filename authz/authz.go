// Package authz decides which credentials each endpoint accepts. It is not a
// service, because Encore does not allow global middleware inside one.
package authz

import (
	"net/http"
	"slices"

	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
	"encore.dev/middleware"
)

// How a request authenticated. An "auth" endpoint lists the methods it accepts
// as tags with these names, and accepts nothing if it has neither.
const (
	APIKey  = "apikey"
	Session = "session"
)

// Data is what the auth handler records about a request.
type Data struct {
	Method string
	// UserID and SessionHash are set for sessions only.
	UserID      string
	SessionHash []byte `encore:"sensitive"`
}

// dashboardOrigins are the web origins allowed to log in and to change data with
// a session cookie. Keep in step with global_cors in encore.app.
var dashboardOrigins = []string{"http://localhost:3000"}

// AllowedOrigin reports whether a request with this Origin header may use a
// cookie to change data. A missing Origin is accepted: browsers always send it
// on the cross-site requests this guards against.
func AllowedOrigin(origin string) bool {
	return origin == "" || slices.Contains(dashboardOrigins, origin)
}

// RequireAuthMethod holds each endpoint to the methods in its tags.
//
//encore:middleware global target=all
func RequireAuthMethod(req middleware.Request, next middleware.Next) middleware.Response {
	data := req.Data()
	if data.API != nil && data.API.AuthRequired {
		credentials, ok := auth.Data().(*Data)
		if !ok || !data.API.Tags.Has(credentials.Method) {
			return denied("this endpoint does not accept these credentials")
		}
		// Browsers attach cookies by themselves, so check where changes come from.
		changes := data.Method != http.MethodGet && data.Method != http.MethodHead
		if credentials.Method == Session && changes && !AllowedOrigin(data.Headers.Get("Origin")) {
			return denied("origin not allowed")
		}
	}
	return next(req)
}

func denied(message string) middleware.Response {
	return middleware.Response{Err: &errs.Error{Code: errs.PermissionDenied, Message: message}}
}
