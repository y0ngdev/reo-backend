package payments

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Rates By Exchange Rate API: https://www.exchangerate-api.com
// The free endpoint requires this attribution and updates once a day.
var ratesURL = "https://open.er-api.com/v6/latest/USD"

var ratesClient = &http.Client{Timeout: 10 * time.Second}

// fetchRates returns the provider's rates by currency code.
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
