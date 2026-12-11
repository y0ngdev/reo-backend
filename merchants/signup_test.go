package merchants

import (
	"net/http"
	"strings"
	"testing"

	"encore.app/utils"
	"encore.dev/beta/errs"
)

func TestSignUpLogsInAndIssuesAPIKey(t *testing.T) {
	email := utils.NewID("u") + "@example.com"
	resp, err := SignUp(t.Context(), &SignUpParam{BusinessName: "Acme", Email: email, Password: "correct horse battery"})
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}

	session, err := http.ParseSetCookie(resp.SetCookie)
	if err != nil {
		t.Fatalf("ParseSetCookie: %v", err)
	}
	ctx, err := authenticated(t, &AuthParams{Session: session})
	if err != nil {
		t.Fatalf("Authenticate by session: %v", err)
	}
	me, err := Me(ctx)
	if err != nil || me.User.Email != strings.ToLower(email) || me.User.MerchantID != resp.MerchantID {
		t.Errorf("Me = %+v, %v", me, err)
	}

	uid, _, err := Authenticate(t.Context(), &AuthParams{Authorization: "Bearer " + resp.APIKey})
	if err != nil || string(uid) != resp.MerchantID {
		t.Errorf("Authenticate by key = %q, %v; want %q", uid, err, resp.MerchantID)
	}

	if _, err := Login(t.Context(), &LoginParam{Email: email, Password: "correct horse battery"}); err != nil {
		t.Errorf("Login after SignUp: %v", err)
	}
}

func TestSignUpFailuresCreateNoMerchant(t *testing.T) {
	taken := SignUpParam{BusinessName: "First", Email: utils.NewID("u") + "@example.com", Password: "correct horse battery"}
	if _, err := SignUp(t.Context(), &taken); err != nil {
		t.Fatalf("SignUp: %v", err)
	}

	// A name no other test uses, to find any merchant left behind.
	name := utils.NewID("rejected")
	fresh := utils.NewID("u") + "@example.com"

	for _, tt := range []struct {
		name  string
		param SignUpParam
		want  errs.ErrCode
	}{
		{"taken email", SignUpParam{BusinessName: name, Email: taken.Email, Password: taken.Password}, errs.AlreadyExists},
		{"short password", SignUpParam{BusinessName: name, Email: fresh, Password: "short"}, errs.InvalidArgument},
		{"no business name", SignUpParam{BusinessName: " ", Email: fresh, Password: taken.Password}, errs.InvalidArgument},
		{"bad origin", SignUpParam{BusinessName: name, Email: fresh, Password: taken.Password, Origin: "https://evil.example"}, errs.PermissionDenied},
	} {
		if _, err := SignUp(t.Context(), &tt.param); errs.Code(err) != tt.want {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.want)
		}
	}

	var count int
	if err := merchantsDB.QueryRow(t.Context(), `SELECT count(*) FROM merchants WHERE name = $1`, name).Scan(&count); err != nil {
		t.Fatalf("count merchants: %v", err)
	}
	if count != 0 {
		t.Errorf("rejected sign-ups left %d merchants", count)
	}
}
