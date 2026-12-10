package merchants

import (
	"testing"

	"encore.dev/beta/errs"
)

func TestAPIKeyIdentifiesMerchant(t *testing.T) {
	ctx := t.Context()
	first, err := Create(ctx, &CreateParam{Name: "First"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	second, err := Create(ctx, &CreateParam{Name: "Second"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	for _, merchant := range []*CreateResponse{first, second} {
		uid, err := Authenticate(ctx, merchant.APIKey)
		if err != nil || string(uid) != merchant.ID {
			t.Errorf("Authenticate(%s's key) = %q, %v; want %q", merchant.Name, uid, err, merchant.ID)
		}
	}
}

func TestRejectsBadAPIKeys(t *testing.T) {
	for _, key := range []string{"", "nonsense", "sk_unknown"} {
		if _, err := Authenticate(t.Context(), key); errs.Code(err) != errs.Unauthenticated {
			t.Errorf("Authenticate(%q) error = %v, want unauthenticated", key, err)
		}
	}
}
