package payments

import (
	"context"
	"testing"

	"encore.app/authz"
	"encore.app/utils"
	"encore.dev/beta/auth"
	"encore.dev/beta/errs"
)

// as returns a context authenticated as the organization, as an API key would.
func as(ctx context.Context, organization string) context.Context {
	return auth.WithContext(ctx, auth.UID(organization), &authz.Data{Method: authz.APIKey})
}

func TestIntentLifecycle(t *testing.T) {
	ctx := as(t.Context(), utils.NewID("m_"))

	created, err := Create(ctx, &CreateParam{Amount: 100_000, Currency: "ngn"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Currency != "NGN" || created.Status != RequiresPaymentMethod {
		t.Fatalf("Create = %+v", created)
	}

	got, err := Get(ctx, created.ID)
	if err != nil || got.Amount != 100_000 {
		t.Fatalf("Get = %+v, %v", got, err)
	}

	updated, err := Update(ctx, created.ID, &UpdateParam{Amount: new(int64(250_000))})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Amount != 250_000 || updated.Currency != "NGN" {
		t.Fatalf("Update = %+v", updated)
	}

	canceled, err := Cancel(ctx, created.ID)
	if err != nil || canceled.Status != Canceled {
		t.Fatalf("Cancel = %+v, %v", canceled, err)
	}

	again, err := Cancel(ctx, created.ID)
	if err != nil || !again.UpdatedAt.Equal(canceled.UpdatedAt) {
		t.Fatalf("repeat Cancel = %+v, %v", again, err)
	}

	_, err = Update(ctx, created.ID, &UpdateParam{Amount: new(int64(300_000))})
	if code := errs.Code(err); code != errs.FailedPrecondition {
		t.Fatalf("Update after Cancel code = %v, want failed_precondition", code)
	}
}

func TestIntentHiddenFromOtherOrganizations(t *testing.T) {
	ctx := as(t.Context(), utils.NewID("m_"))
	created, err := Create(ctx, &CreateParam{Amount: 100_000, Currency: "NGN"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	other := as(t.Context(), utils.NewID("m_"))

	_, getErr := Get(other, created.ID)
	_, updateErr := Update(other, created.ID, &UpdateParam{Amount: new(int64(1))})
	_, cancelErr := Cancel(other, created.ID)

	for name, err := range map[string]error{"Get": getErr, "Update": updateErr, "Cancel": cancelErr} {
		if code := errs.Code(err); code != errs.NotFound {
			t.Errorf("%s code = %v, want not_found", name, code)
		}
	}
}

func TestListPagination(t *testing.T) {
	ctx := as(t.Context(), utils.NewID("m_"))
	var ids []string
	for range 3 {
		created, err := Create(ctx, &CreateParam{Amount: 100_000, Currency: "NGN"})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		ids = append(ids, created.ID)
	}

	first, err := List(ctx, &ListParam{Limit: 2})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(first.Data) != 2 || !first.HasMore || first.Data[0].ID != ids[2] || first.Data[1].ID != ids[1] {
		t.Fatalf("first page = %+v", first)
	}

	second, err := List(ctx, &ListParam{Limit: 2, StartingAfter: first.Data[1].ID})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(second.Data) != 1 || second.HasMore || second.Data[0].ID != ids[0] {
		t.Fatalf("second page = %+v", second)
	}
}

func TestRequiresAPIKey(t *testing.T) {
	ctx := t.Context()

	_, createErr := Create(ctx, &CreateParam{Amount: 50, Currency: "USD"})
	_, getErr := Get(ctx, "pi_x")
	_, listErr := List(ctx, &ListParam{})
	_, updateErr := Update(ctx, "pi_x", &UpdateParam{Amount: new(int64(50))})
	_, cancelErr := Cancel(ctx, "pi_x")

	for name, err := range map[string]error{
		"Create": createErr, "Get": getErr, "List": listErr, "Update": updateErr, "Cancel": cancelErr,
	} {
		if code := errs.Code(err); code != errs.Unauthenticated {
			t.Errorf("%s code = %v, want unauthenticated", name, code)
		}
	}
}

func TestRejectsInvalidInput(t *testing.T) {
	ctx := as(t.Context(), "m")

	_, badCurrency := Create(ctx, &CreateParam{Amount: 100, Currency: "NAIRA"})
	_, badAmount := Update(ctx, "pi_x", &UpdateParam{Amount: new(int64(0))})
	_, emptyUpdate := Update(ctx, "pi_x", &UpdateParam{})
	_, badLimit := List(ctx, &ListParam{Limit: 101})

	for name, err := range map[string]error{
		"currency": badCurrency, "amount": badAmount, "empty update": emptyUpdate, "limit": badLimit,
	} {
		if code := errs.Code(err); code != errs.InvalidArgument {
			t.Errorf("%s code = %v, want invalid_argument", name, code)
		}
	}
}

func TestMinimumAmount(t *testing.T) {
	ctx := as(t.Context(), utils.NewID("m_"))

	_, tooSmall := Create(ctx, &CreateParam{Amount: 49, Currency: "USD"})
	if code := errs.Code(tooSmall); code != errs.InvalidArgument {
		t.Errorf("Create below minimum code = %v, want invalid_argument", code)
	}

	created, err := Create(ctx, &CreateParam{Amount: 50, Currency: "USD"})
	if err != nil {
		t.Fatalf("Create at minimum: %v", err)
	}

	// 50 is enough in USD but not in NGN.
	_, err = Update(ctx, created.ID, &UpdateParam{Currency: new("NGN")})
	if code := errs.Code(err); code != errs.InvalidArgument {
		t.Errorf("Update currency below minimum code = %v, want invalid_argument", code)
	}
}

func TestFailedIntentIsFinal(t *testing.T) {
	ctx := as(t.Context(), utils.NewID("m_"))
	created, err := Create(ctx, &CreateParam{Amount: 50, Currency: "USD"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// No endpoint marks an intent as failed yet.
	if _, err := paymentsDB.Exec(ctx, `UPDATE payment_intents SET status = $1 WHERE id = $2`, string(Failed), created.ID); err != nil {
		t.Fatalf("mark failed: %v", err)
	}

	_, updateErr := Update(ctx, created.ID, &UpdateParam{Amount: new(int64(60))})
	_, cancelErr := Cancel(ctx, created.ID)
	for name, err := range map[string]error{"Update": updateErr, "Cancel": cancelErr} {
		if code := errs.Code(err); code != errs.FailedPrecondition {
			t.Errorf("%s code = %v, want failed_precondition", name, code)
		}
	}
}
