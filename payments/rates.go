package payments

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"encore.app/currency"
	"encore.app/payments/db"
	"encore.dev/beta/errs"
	"encore.dev/cron"
	"encore.dev/rlog"
)

// Rates By Exchange Rate API: https://www.exchangerate-api.com
// The free endpoint requires this attribution and updates once a day.
var ratesURL = "https://open.er-api.com/v6/latest/USD"

// maxRateChange is the largest move accepted without someone confirming it.
const maxRateChange = 0.20

var ratesClient = &http.Client{Timeout: 10 * time.Second}

var _ = cron.NewJob("refresh-exchange-rates", cron.JobConfig{
	Title:    "Refresh exchange rates",
	Every:    24 * cron.Hour,
	Endpoint: RefreshRates,
})

type RefreshRatesResponse struct {
	Updated  int      `json:"updated"`
	Rejected []string `json:"rejected"` // currencies whose rate moved too far
}

// RefreshRates fetches today's rates, which set the minimum charge amounts.
// Currencies it cannot update keep their last accepted rate.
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
		// The dollar is the base, and only accepted currencies are stored.
		minimum, ok := currency.MinimumAt(code, rate)
		if code == "USD" || !currency.Enabled(code) || !ok {
			continue
		}

		// Compare with the stored rate, or before the first fetch with the
		// minimum from the built-in table.
		old, next := 0.0, rate
		old, err = queries.GetExchangeRate(ctx, code)
		if errors.Is(err, sql.ErrNoRows) {
			snapshot, _ := currency.Minimum(code)
			old, next = float64(snapshot), float64(minimum)
		} else if err != nil {
			return nil, err
		}
		if math.Abs(next-old)/old > maxRateChange {
			rlog.Warn("exchange rate rejected", "currency", code, "rate", rate)
			resp.Rejected = append(resp.Rejected, code)
			continue
		}

		if err := queries.UpsertExchangeRate(ctx, db.UpsertExchangeRateParams{Currency: code, Rate: rate}); err != nil {
			return nil, err
		}
		resp.Updated++
	}
	return resp, nil
}

type SetRateParam struct {
	Rate float64 `json:"rate"` // units of the currency per US dollar
}

// SetRate stores a rate without the size-of-change check, to accept a real move
// that RefreshRates rejected.
//
//encore:api private method=PUT path=/exchange_rates/:code
func SetRate(ctx context.Context, code string, p *SetRateParam) error {
	code = strings.ToUpper(code)
	if _, ok := currency.MinimumAt(code, p.Rate); !ok || !currency.Enabled(code) || code == "USD" {
		return invalidArgument("an enabled currency other than USD and a positive rate are required")
	}
	return queries.UpsertExchangeRate(ctx, db.UpsertExchangeRateParams{Currency: code, Rate: p.Rate})
}

// minimumAmount uses the last accepted rate, or the built-in table if there is
// none. ok is false if the currency is not supported.
func minimumAmount(ctx context.Context, code string) (amount int64, ok bool, err error) {
	snapshot, ok := currency.Minimum(code)
	if !ok {
		return 0, false, nil
	}

	rate, err := queries.GetExchangeRate(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		return snapshot, true, nil
	}
	if err != nil {
		return 0, false, err
	}
	if amount, ok := currency.MinimumAt(code, rate); ok {
		return amount, true, nil
	}
	return snapshot, true, nil
}

func fetchRates(ctx context.Context) (map[string]float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ratesURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := ratesClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider returned %s", res.Status)
	}

	var body struct {
		Result string             `json:"result"`
		Base   string             `json:"base_code"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := json.UnmarshalRead(io.LimitReader(res.Body, 1<<20), &body); err != nil {
		return nil, err
	}
	if body.Result != "success" || body.Base != "USD" || len(body.Rates) == 0 {
		return nil, errors.New("provider response has no US dollar rates")
	}
	return body.Rates, nil
}
