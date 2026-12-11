package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"encore.app/authz"
	"encore.app/organizations"
	"encore.app/utils"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
	"encore.dev/et"
)

const password = "correct horse battery"

func newEmail() string {
	return utils.NewID("u") + "@example.com"
}

func newOrganization(t *testing.T) *organizations.CreateResponse {
	t.Helper()
	organization, err := organizations.Create(t.Context(), &organizations.CreateParam{Name: "Acme"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return organization
}

func sessionFrom(t *testing.T, setCookie string) *http.Cookie {
	t.Helper()
	cookie, err := http.ParseSetCookie(setCookie)
	if err != nil {
		t.Fatalf("ParseSetCookie: %v", err)
	}
	if cookie.Name != sessionCookie || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie = %q", setCookie)
	}
	return cookie
}

// login creates a user in the organization and returns the session it gets.
func login(t *testing.T, organizationID string) *http.Cookie {
	t.Helper()
	email := newEmail()
	if _, err := CreateUser(t.Context(), organizationID, &CreateUserParam{Email: email, Password: password}); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	// Emails are not case sensitive.
	resp, err := Login(t.Context(), &LoginParam{Email: strings.ToUpper(email), Password: password})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return sessionFrom(t, resp.SetCookie)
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
	for _, organization := range []*organizations.CreateResponse{newOrganization(t), newOrganization(t)} {
		uid, data, err := Authenticate(t.Context(), &AuthParams{Authorization: "Bearer " + organization.APIKey})
		if err != nil || string(uid) != organization.ID || data.Method != authz.APIKey {
			t.Errorf("Authenticate = %q, %+v, %v; want %q by API key", uid, data, err, organization.ID)
		}
	}
}

func TestRejectsBadCredentials(t *testing.T) {
	organization := newOrganization(t)
	session := login(t, organization.ID)

	for name, params := range map[string]*AuthParams{
		"nothing":        {},
		"unknown key":    {Authorization: "Bearer sk_unknown"},
		"no scheme":      {Authorization: organization.APIKey},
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
	organization := newOrganization(t)
	session := login(t, organization.ID)

	ctx, err := authenticated(t, &AuthParams{Session: session})
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	me, err := Me(ctx)
	if err != nil || me.Organization.OrganizationID != organization.ID || me.Organization.Role != organizations.RoleMember {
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
	session := login(t, newOrganization(t).ID)
	_, err := authDB.Exec(t.Context(), `UPDATE sessions SET expires_at = now() WHERE token_hash = $1`, utils.HashSecret(session.Value))
	if err != nil {
		t.Fatalf("expire session: %v", err)
	}
	if _, err := authenticated(t, &AuthParams{Session: session}); errs.Code(err) != errs.Unauthenticated {
		t.Errorf("error = %v, want unauthenticated", err)
	}
}

func TestLoginFailures(t *testing.T) {
	organization := newOrganization(t)
	user := &CreateUserParam{Email: newEmail(), Password: password}
	if _, err := CreateUser(t.Context(), organization.ID, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	_, wrongPassword := Login(t.Context(), &LoginParam{Email: user.Email, Password: "wrong horse battery"})
	_, unknownEmail := Login(t.Context(), &LoginParam{Email: "nobody@example.com", Password: password})
	_, badOrigin := Login(t.Context(), &LoginParam{Email: user.Email, Password: password, Origin: "https://evil.example"})
	_, duplicate := CreateUser(t.Context(), organization.ID, user)
	_, shortPassword := CreateUser(t.Context(), organization.ID, &CreateUserParam{Email: newEmail(), Password: "short"})
	_, noOrganization := CreateUser(t.Context(), "org_missing", &CreateUserParam{Email: newEmail(), Password: password})

	for name, tt := range map[string]struct {
		err  error
		want errs.ErrCode
	}{
		"wrong password":       {wrongPassword, errs.Unauthenticated},
		"unknown email":        {unknownEmail, errs.Unauthenticated},
		"bad origin":           {badOrigin, errs.PermissionDenied},
		"duplicate":            {duplicate, errs.AlreadyExists},
		"short password":       {shortPassword, errs.InvalidArgument},
		"unknown organization": {noOrganization, errs.NotFound},
	} {
		if got := errs.Code(tt.err); got != tt.want {
			t.Errorf("%s code = %v, want %v", name, got, tt.want)
		}
	}
}

func TestSignUpLogsInAndIssuesAPIKey(t *testing.T) {
	email := newEmail()
	resp, err := SignUp(t.Context(), &SignUpParam{OrganizationName: "Acme", Email: email, Password: password})
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}

	ctx, err := authenticated(t, &AuthParams{Session: sessionFrom(t, resp.SetCookie)})
	if err != nil {
		t.Fatalf("Authenticate by session: %v", err)
	}
	me, err := Me(ctx)
	if err != nil || me.User.Email != strings.ToLower(email) || me.Organization.OrganizationID != resp.OrganizationID || me.Organization.Role != organizations.RoleOwner {
		t.Errorf("Me = %+v, %v", me, err)
	}

	uid, _, err := Authenticate(t.Context(), &AuthParams{Authorization: "Bearer " + resp.APIKey})
	if err != nil || string(uid) != resp.OrganizationID {
		t.Errorf("Authenticate by key = %q, %v; want %q", uid, err, resp.OrganizationID)
	}

	if _, err := Login(t.Context(), &LoginParam{Email: email, Password: password}); err != nil {
		t.Errorf("Login after SignUp: %v", err)
	}
}

func TestRejectedSignUpCreatesNoOrganization(t *testing.T) {
	taken := newEmail()
	if _, err := SignUp(t.Context(), &SignUpParam{OrganizationName: "First", Email: taken, Password: password}); err != nil {
		t.Fatalf("SignUp: %v", err)
	}
	et.MockEndpoint(organizations.Create, func(context.Context, *organizations.CreateParam) (*organizations.CreateResponse, error) {
		t.Error("a rejected sign-up created an organization")
		return nil, errors.New("unexpected call")
	})

	for _, tt := range []struct {
		name  string
		param SignUpParam
		want  errs.ErrCode
	}{
		{"taken email", SignUpParam{OrganizationName: "Acme", Email: taken, Password: password}, errs.AlreadyExists},
		{"short password", SignUpParam{OrganizationName: "Acme", Email: newEmail(), Password: "short"}, errs.InvalidArgument},
		{"no organization name", SignUpParam{OrganizationName: " ", Email: newEmail(), Password: password}, errs.InvalidArgument},
		{"bad origin", SignUpParam{OrganizationName: "Acme", Email: newEmail(), Password: password, Origin: "https://evil.example"}, errs.PermissionDenied},
	} {
		if _, err := SignUp(t.Context(), &tt.param); errs.Code(err) != tt.want {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestEmailStaysFreeWhenOrganizationCreationFails(t *testing.T) {
	param := &SignUpParam{OrganizationName: "Acme", Email: newEmail(), Password: password}
	et.MockEndpoint(organizations.Create, func(context.Context, *organizations.CreateParam) (*organizations.CreateResponse, error) {
		return nil, errors.New("organizations is down")
	})
	if _, err := SignUp(t.Context(), param); err == nil {
		t.Fatal("SignUp succeeded without an organization")
	}

	var count int
	if err := authDB.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE email = $1`, normalizeEmail(param.Email)).Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if count != 0 {
		t.Errorf("failed sign-up left %d users", count)
	}
}
