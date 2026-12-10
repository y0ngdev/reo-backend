package currency

import (
	"math"
	"testing"
)

func TestMinimumAt(t *testing.T) {
	tests := []struct {
		code string
		rate float64
		want int64
	}{
		{"USD", 1, 50},
		{"EUR", 0.92, 46},      // exact result must not round up to 47
		{"NGN", 1371.5, 69000}, // two significant figures, rounded up
		{"JPY", 161.2, 81},     // no decimal places
		{"KWD", 0.3071, 160},   // three decimal places
		{"KWD", 0.000001, 1},   // never zero
	}
	for _, tt := range tests {
		if got, ok := MinimumAt(tt.code, tt.rate); !ok || got != tt.want {
			t.Errorf("MinimumAt(%s, %v) = %d, %v; want %d", tt.code, tt.rate, got, ok, tt.want)
		}
	}
}

func TestMinimumAtRejectsBadInput(t *testing.T) {
	for _, rate := range []float64{0, -1, math.NaN(), math.Inf(1), 1e300} {
		if got, ok := MinimumAt("USD", rate); ok {
			t.Errorf("MinimumAt(USD, %v) = %d, want not ok", rate, got)
		}
	}
	if _, ok := MinimumAt("ZZZ", 1); ok {
		t.Error("MinimumAt(ZZZ) reported as supported")
	}
}
