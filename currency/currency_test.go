package currency

import "testing"

func TestEveryCountryCurrencyHasMinimum(t *testing.T) {
	seen := map[string]bool{}
	for _, country := range Countries {
		if seen[country.Code] {
			t.Errorf("duplicate country code %s", country.Code)
		}
		seen[country.Code] = true

		if len(country.Currencies) == 0 {
			t.Errorf("%s has no currency", country.Name)
		}
		for _, code := range country.Currencies {
			// No exchange rate is published for the North Korean won.
			if amount, ok := Minimum(code); code != "KPW" && (!ok || amount <= 0) {
				t.Errorf("%s: no minimum for %s", country.Name, code)
			}
		}
	}
}

func TestMinimumUsesMinorUnits(t *testing.T) {
	// USD has two decimal places, so US$0.50 is 50.
	if amount, ok := Minimum("USD"); !ok || amount != 50 {
		t.Errorf("Minimum(USD) = %d, %v; want 50, true", amount, ok)
	}
	if _, ok := Minimum("ZZZ"); ok {
		t.Error("Minimum(ZZZ) reported as supported")
	}
}
