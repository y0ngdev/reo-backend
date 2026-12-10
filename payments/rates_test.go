package payments

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"encore.app/currency"
	"encore.app/utils"
	"encore.dev/beta/errs"
)

// fakeProvider serves body as the exchange rate response and clears any stored
// rates when the test ends.
func fakeProvider(t *testing.T, body *string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(*body))
	}))
	original := ratesURL
	ratesURL = server.URL
	t.Cleanup(func() {
		server.Close()
		ratesURL = original
		if _, err := pidb.Exec(context.Background(), `DELETE FROM exchange_rates`); err != nil {
			t.Errorf("clear rates: %v", err)
		}
	})
}

func wantMinimum(t *testing.T, code string, want int64) {
	t.Helper()
	got, ok, err := minimumAmount(t.Context(), code)
	if err != nil || !ok || got != want {
		t.Fatalf("minimumAmount(%s) = %d, %v, %v; want %d", code, got, ok, err, want)
	}
}

func TestRefreshRates(t *testing.T) {
	ctx := t.Context()
	snapshot, _ := currency.Minimum("NGN")
	// Start the fake rate at the snapshot so the first fetch is accepted.
	body := `{"result":"success","base_code":"USD","rates":{"USD":1,"NGN":1380,"ZZZ":5}}`
	fakeProvider(t, &body)
	wantMinimum(t, "NGN", snapshot)

	resp, err := RefreshRates(ctx)
	if err != nil || resp.Updated != 1 || len(resp.Rejected) != 0 {
		t.Fatalf("first refresh = %+v, %v", resp, err)
	}
	wantMinimum(t, "NGN", 69000)

	body = `{"result":"success","base_code":"USD","rates":{"NGN":1500}}`
	if _, err := RefreshRates(ctx); err != nil {
		t.Fatalf("second refresh: %v", err)
	}
	wantMinimum(t, "NGN", 75000)

	// The new minimum applies to new intents.
	_, err = Create(ctx, &CreateParam{MerchantID: utils.NewID("m_"), Amount: 74999, Currency: "NGN"})
	if code := errs.Code(err); code != errs.InvalidArgument {
		t.Fatalf("Create below new minimum code = %v", code)
	}

	// A jump over the limit is held back until someone sets it.
	body = `{"result":"success","base_code":"USD","rates":{"NGN":3000}}`
	resp, err = RefreshRates(ctx)
	if err != nil || !slices.Equal(resp.Rejected, []string{"NGN"}) {
		t.Fatalf("jump refresh = %+v, %v", resp, err)
	}
	wantMinimum(t, "NGN", 75000)

	if err := SetRate(ctx, "ngn", &SetRateParam{Rate: 3000}); err != nil {
		t.Fatalf("SetRate: %v", err)
	}
	wantMinimum(t, "NGN", 150000)
}

func TestFailedRefreshKeepsRates(t *testing.T) {
	ctx := t.Context()
	body := `{"result":"error"}`
	fakeProvider(t, &body)
	if err := SetRate(ctx, "NGN", &SetRateParam{Rate: 1500}); err != nil {
		t.Fatalf("SetRate: %v", err)
	}

	for _, bad := range []string{`{"result":"error"}`, `not json`, `{"result":"success","base_code":"EUR","rates":{"NGN":1}}`} {
		body = bad
		if _, err := RefreshRates(ctx); errs.Code(err) != errs.Unavailable {
			t.Errorf("refresh with %q error = %v, want unavailable", bad, err)
		}
	}
	wantMinimum(t, "NGN", 75000)
}
