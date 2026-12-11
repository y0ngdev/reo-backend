package authz

import (
	"net/http"
	"testing"

	"encore.dev"
	"encore.dev/beta/errs"
	"encore.dev/et"
	"encore.dev/middleware"
)

// encore test does not run global middleware for direct endpoint calls, so the
// rules are tested by calling it.
func TestRequireAuthMethod(t *testing.T) {
	const dashboard, elsewhere = "http://localhost:3000", "https://evil.example"
	both := encore.Tags{APIKey, Session}

	tests := []struct {
		name    string
		tags    encore.Tags
		using   string
		method  string
		origin  string
		allowed bool
	}{
		{"key on key endpoint", encore.Tags{APIKey}, APIKey, "POST", "", true},
		{"session on key endpoint", encore.Tags{APIKey}, Session, "POST", dashboard, false},
		{"key on session endpoint", encore.Tags{Session}, APIKey, "GET", "", false},
		{"session on shared endpoint", both, Session, "GET", "", true},
		{"untagged endpoint", nil, APIKey, "GET", "", false},
		{"change from dashboard", encore.Tags{Session}, Session, "POST", dashboard, true},
		{"change from elsewhere", encore.Tags{Session}, Session, "POST", elsewhere, false},
		{"read from elsewhere", encore.Tags{Session}, Session, "GET", elsewhere, true},
		{"key ignores origin", encore.Tags{APIKey}, APIKey, "POST", elsewhere, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			et.OverrideAuthInfo("merch_test", &Data{Method: tt.using, DashboardURL: dashboard})
			req := middleware.NewRequest(t.Context(), &encore.Request{
				API:     &encore.APIDesc{AuthRequired: true, Tags: tt.tags},
				Method:  tt.method,
				Headers: http.Header{"Origin": {tt.origin}},
			})

			resp := RequireAuthMethod(req, func(middleware.Request) middleware.Response {
				return middleware.Response{}
			})

			if tt.allowed && resp.Err != nil {
				t.Errorf("refused: %v", resp.Err)
			}
			if !tt.allowed && errs.Code(resp.Err) != errs.PermissionDenied {
				t.Errorf("error = %v, want permission_denied", resp.Err)
			}
		})
	}
}
