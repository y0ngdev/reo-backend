package currency

import "testing"

func TestEnabledCurrencies(t *testing.T) {
	for code := range enabled {
		if _, ok := Minimum(code); !ok {
			t.Errorf("enabled currency %s has no minimum", code)
		}
	}
	if !Enabled("NGN") || Enabled("EUR") {
		t.Error("want NGN enabled and EUR disabled")
	}
}
