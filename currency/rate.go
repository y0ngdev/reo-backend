package currency

import (
	"math"
	"math/big"
	"strconv"
)

// minorUnits holds the ISO 4217 decimal places of the supported currencies that
// do not use two.
var minorUnits = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0,
	"PYG": 0, "RWF": 0, "UGX": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

// MinimumAt returns US$0.50 in the currency's minor units, rounded up to two
// significant figures, where rate is the units of the currency per US dollar.
// ok is false if the currency is not supported or the rate is unusable.
func MinimumAt(code string, rate float64) (amount int64, ok bool) {
	if _, supported := Minimum(code); !supported || !(rate > 0) || math.IsInf(rate, 1) {
		return 0, false
	}
	places, found := minorUnits[code]
	if !found {
		places = 2
	}

	// Work from the decimal form of the rate: binary floating point could turn an
	// exact 46 into 46.000000001 and round it up to 47.
	exact, ok := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
	if !ok {
		return 0, false
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	exact.Mul(exact, new(big.Rat).SetFrac(scale, big.NewInt(2)))

	whole := ceilDiv(exact.Num(), exact.Denom())
	if digits := len(whole.String()); digits > 2 {
		step := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits-2)), nil)
		whole.Mul(ceilDiv(whole, step), step)
	}
	if !whole.IsInt64() {
		return 0, false
	}
	return whole.Int64(), true
}

// ceilDiv divides two positive integers, rounding up.
func ceilDiv(a, b *big.Int) *big.Int {
	quotient, remainder := new(big.Int).QuoRem(a, b, new(big.Int))
	if remainder.Sign() != 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient
}
