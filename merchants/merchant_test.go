package merchants

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"encore.app/authz"
	"encore.app/utils"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
)

func newMerchant(t *testing.T) *CreateResponse {
	t.Helper()
	merchant, err := Create(t.Context(), &CreateParam{Name: "Acme"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return merchant
}

// login creates a user for the merchant and returns the session it gets.
func login(t *testing.T, merchantID string) *http.Cookie {
	t.Helper()
	email := utils.NewID("u") + "@example.com"
	if _, err := CreateUser(t.Context(), merchantID, &CreateUserParam{Email: email, Password: "correct horse battery"}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	// Emails are not case sensitive.
	resp, err := Login(t.Context(), &LoginParam{Email: strings.ToUpper(email), Password: "correct horse battery"})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	cookie, err := http.ParseSetCookie(resp.SetCookie)
	if err != nil {
		t.Fatalf("ParseSetCookie: %v", err)
	}
	if cookie.Name != sessionCookie || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie = %q", resp.SetCookie)
	}
	return cookie
}

// authenticated returns the context an endpoint would see for these credentials.
func authenticated(t *testing.T, p *AuthParams) (context.Context, error) {
	t.Helper()
	uid, data, err := Authenticate(t.Context(), p)
	if err != nil {
		return nil, err
	}
	return auth.WithContext(t.Context(), uid, data), nil
}

func TestAPIKeyIdentifiesMerchant(t *testing.T) {
	for _, merchant := range []*CreateResponse{newMerchant(t), newMerchant(t)} {
		uid, data, err := Authenticate(t.Context(), &AuthParams{Authorization: "Bearer " + merchant.APIKey})
		if err != nil || string(uid) != merchant.ID || data.Method != authz.APIKey {
			t.Errorf("Authenticate = %q, %+v, %v; want %q by API key", uid, data, err, merchant.ID)
		}
	}
}

func TestRejectsBadCredentials(t *testing.T) {
	merchant := newMerchant(t)
	session := login(t, merchant.ID)

	for name, params := range map[string]*AuthParams{
		"nothing":        {},
		"unknown key":    {Authorization: "Bearer sk_unknown"},
		"no scheme":      {Authorization: merchant.APIKey},
		"unknown cookie": {Session: &http.Cookie{Name: sessionCookie, Value: "unknown"}},
		// A bad key is not rescued by a good session.
		"bad key, good session": {Authorization: "Bearer sk_unknown", Session: session},
	} {
		if _, _, err := Authenticate(t.Context(), params); errs.Code(err) != errs.Unauthenticated {
			t.Errorf("%s: error = %v, want unauthenticated", name, err)
		}
	}
}

func TestSessionLifecycle(t *testing.T) {
	merchant := newMerchant(t)
	session := login(t, merchant.ID)

	ctx, err := authenticated(t, &AuthParams{Session: session})
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	me, err := Me(ctx)
	if err != nil || me.User.MerchantID != merchant.ID || me.MerchantName != "Acme" {
		t.Fatalf("Me = %+v, %v", me, err)
	}

	if _, err := Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := authenticated(t, &AuthParams{Session: session}); errs.Code(err) != errs.Unauthenticated {
		t.Errorf("session after logout error = %v, want unauthenticated", err)
	}
}

func TestExpiredSessionIsRejected(t *testing.T) {
	session := login(t, newMerchant(t).ID)
	_, err := merchantsDB.Exec(t.Context(), `UPDATE sessions SET expires_at = now() WHERE token_hash = $1`, hashSecret(session.Value))
	if err != nil {
		t.Fatalf("expire session: %v", err)
	}
	if _, err := authenticated(t, &AuthParams{Session: session}); errs.Code(err) != errs.Unauthenticated {
		t.Errorf("error = %v, want unauthenticated", err)
	}
}

func TestRotateAPIKey(t *testing.T) {
	merchant := newMerchant(t)
	ctx, err := authenticated(t, &AuthParams{Session: login(t, merchant.ID)})
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}

	rotated, err := RotateAPIKey(ctx)
	if err != nil {
		t.Fatalf("RotateAPIKey: %v", err)
	}
	if _, err := authenticated(t, &AuthParams{Authorization: "Bearer " + merchant.APIKey}); errs.Code(err) != errs.Unauthenticated {
		t.Errorf("old key error = %v, want unauthenticated", err)
	}
	if _, err := authenticated(t, &AuthParams{Authorization: "Bearer " + rotated.APIKey}); err != nil {
		t.Errorf("new key: %v", err)
	}
}

func TestDashboardHandlersRequireSession(t *testing.T) {
	ctx, err := authenticated(t, &AuthParams{Authorization: "Bearer " + newMerchant(t).APIKey})
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if _, err := RotateAPIKey(ctx); errs.Code(err) != errs.Unauthenticated {
		t.Errorf("RotateAPIKey error = %v, want unauthenticated", err)
	}
}

func TestLoginFailures(t *testing.T) {
	merchant := newMerchant(t)
	user := &CreateUserParam{Email: "taken@example.com", Password: "correct horse battery"}
	if _, err := CreateUser(t.Context(), merchant.ID, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	_, wrongPassword := Login(t.Context(), &LoginParam{Email: user.Email, Password: "wrong horse battery"})
	_, unknownEmail := Login(t.Context(), &LoginParam{Email: "nobody@example.com", Password: user.Password})
	_, badOrigin := Login(t.Context(), &LoginParam{Email: user.Email, Password: user.Password, Origin: "https://evil.example"})
	_, duplicate := CreateUser(t.Context(), merchant.ID, user)
	_, shortPassword := CreateUser(t.Context(), merchant.ID, &CreateUserParam{Email: "a@example.com", Password: "short"})

	for name, tt := range map[string]struct {
		err  error
		want errs.ErrCode
	}{
		"wrong password": {wrongPassword, errs.Unauthenticated},
		"unknown email":  {unknownEmail, errs.Unauthenticated},
		"bad origin":     {badOrigin, errs.PermissionDenied},
		"duplicate":      {duplicate, errs.AlreadyExists},
		"short password": {shortPassword, errs.InvalidArgument},
	} {
		if got := errs.Code(tt.err); got != tt.want {
			t.Errorf("%s code = %v, want %v", name, got, tt.want)
		}
	}
}
