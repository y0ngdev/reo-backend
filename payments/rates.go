package payments

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"math"
	"slices"
	"strings"

	"encore.app/currency"
	"encore.app/payments/db"
	"encore.app/utils/apperr"
	"encore.dev/beta/errs"
	"encore.dev/cron"
	"encore.dev/rlog"
)

// Exchange rates set the minimum charge in each currency. A rate is the number
// of units of a currency per US dollar.

// maxRateChange is the largest move accepted without someone confirming it.
const maxRateChange = 0.20

var _ = cron.NewJob("refresh-exchange-rates", cron.JobConfig{
	Title:    "Refresh exchange rates",
	Every:    24 * cron.Hour,
	Endpoint: RefreshRates,
})

type RefreshRatesResponse struct {
	Updated  int      `json:"updated"`
	Rejected []string `json:"rejected"` // currencies whose rate moved too far
}

// RefreshRates fetches today's rates. Currencies it cannot update keep their
// last accepted rate.
//
//encore:api private method=POST path=/exchange_rates/refresh
func RefreshRates(ctx context.Context) (*RefreshRatesResponse, error) {
	rates, err := fetchRates(ctx)
	if err != nil {
		return nil, errs.WrapCode(err, errs.Unavailable, "fetch exchange rates")
	}

	resp := &RefreshRatesResponse{Rejected: []string{}}
	for _, code := range slices.Sorted(maps.Keys(rates)) {
		rate := rates[code]
		if !canStoreRate(code, rate) {
			continue
		}

		tooFar, err := movedTooFar(ctx, code, rate)
		if err != nil {
			return nil, err
		}
		if tooFar {
			rlog.Warn("exchange rate rejected", "currency", code, "rate", rate)
			resp.Rejected = append(resp.Rejected, code)
			continue
		}

		if err := saveRate(ctx, code, rate); err != nil {
			return nil, err
		}
		resp.Updated++
	}
	return resp, nil
}

type SetRateParam struct {
	Rate float64 `json:"rate"`
}

// SetRate stores a rate without the size-of-change check, to accept a real move
// that RefreshRates rejected.
//
//encore:api private method=PUT path=/exchange_rates/:code
func SetRate(ctx context.Context, code string, params *SetRateParam) error {
	code = strings.ToUpper(code)
	if !canStoreRate(code, params.Rate) {
		return apperr.InvalidArgument("an enabled currency other than USD and a positive rate are required")
	}
	return saveRate(ctx, code, params.Rate)
}

// minimumAmount returns the smallest charge in an enabled currency, from the
// last accepted rate, or from the built-in table if there is none.
func minimumAmount(ctx context.Context, code string) (int64, error) {
	builtIn, _ := currency.Minimum(code)

	rate, err := queries.GetExchangeRate(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		return builtIn, nil
	}
	if err != nil {
		return 0, err
	}
	if minimum, ok := currency.MinimumAt(code, rate); ok {
		return minimum, nil
	}
	return builtIn, nil
}

// canStoreRate reports whether we keep a rate for this currency. The US dollar
// is the base, so it has none.
func canStoreRate(code string, rate float64) bool {
	_, usable := currency.MinimumAt(code, rate)
	return usable && currency.Enabled(code) && code != "USD"
}

// movedTooFar reports whether a new rate differs too much from what we use now.
func movedTooFar(ctx context.Context, code string, newRate float64) (bool, error) {
	oldRate, err := queries.GetExchangeRate(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		// No stored rate yet, so compare minimum amounts instead.
		builtIn, _ := currency.Minimum(code)
		fresh, _ := currency.MinimumAt(code, newRate)
		return changedBeyondLimit(float64(builtIn), float64(fresh)), nil
	}
	if err != nil {
		return false, err
	}
	return changedBeyondLimit(oldRate, newRate), nil
}

func changedBeyondLimit(before, after float64) bool {
	return math.Abs(after-before)/before > maxRateChange
}

func saveRate(ctx context.Context, code string, rate float64) error {
	return queries.UpsertExchangeRate(ctx, db.UpsertExchangeRateParams{Currency: code, Rate: rate})
}
