package currency

// enabled lists the currencies accepted for payments. Add a code here to accept
// another one; it needs an entry in minimums.
var enabled = map[string]bool{
	"GHS": true,
	"KES": true,
	"NGN": true,
	"USD": true,
	"ZAR": true,
}

// Enabled reports whether payments are accepted in this upper-case currency code.
func Enabled(code string) bool { return enabled[code] }
