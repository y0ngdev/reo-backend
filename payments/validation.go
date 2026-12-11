package payments

import (
	"context"
	"fmt"
	"strings"

	"encore.app/currency"
	"encore.app/utils/apperr"
	"encore.dev/beta/auth"
)

// organizationID returns the organization making the request, whether it authenticated
// with an API key or a dashboard session.
func organizationID() (string, error) {
	uid, ok := auth.UserID()
	if !ok {
		return "", apperr.Unauthenticated("API key required")
	}
	return string(uid), nil
}

// validateCharge checks that amount, in minor units, can be charged in the
// currency, and returns the currency code in upper case.
func validateCharge(ctx context.Context, amount int64, currencyCode string) (string, error) {
	currencyCode = strings.ToUpper(currencyCode)
	if !currency.Enabled(currencyCode) {
		return "", apperr.InvalidArgument("unsupported currency")
	}

	minimum, err := minimumAmount(ctx, currencyCode)
	if err != nil {
		return "", err
	}
	if amount < minimum {
		return "", apperr.InvalidArgument(fmt.Sprintf("amount must be at least %d in %s minor units", minimum, currencyCode))
	}
	return currencyCode, nil
}
