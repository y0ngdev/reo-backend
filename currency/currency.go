// Package currency knows which currencies countries use and the smallest
// amount that can be charged in each.
package currency

// Country is a country or territory and the ISO 4217 codes of its currencies.
type Country struct {
	Name       string   `json:"name"`
	Code       string   `json:"code"` // ISO 3166-1 alpha-2
	Currencies []string `json:"currencies"`
}

// Minimum returns the smallest chargeable amount for an upper-case ISO 4217
// code, in that currency's minor units. ok is false if it is not supported.
func Minimum(code string) (amount int64, ok bool) {
	amount, ok = minimums[code]
	return amount, ok
}
