package fit

import (
	"regexp"
	"strconv"
	"strings"
)

// perDollar are rough exchange rates, good enough to tell a salary that's far
// below what someone asks for. Nothing close is decided on them.
var perDollar = map[string]float64{
	"USD": 1, "EUR": .9, "GBP": .77, "CAD": 1.38, "AUD": 1.5, "CHF": .85, "UGX": 3650, "KES": 130, "TZS": 2550, "RWF": 1400, "NGN": 1500, "GHS": 12, "ZAR": 18, "EGP": 49, "AED": 3.67, "INR": 86, "PLN": 3.8,
}

var (
	amount  = regexp.MustCompile(`(\d[\d,]*(?:\.\d+)?)\s*([kKmM])?\b`)
	symbols = map[string]string{"$": "USD", "€": "EUR", "£": "GBP"}
)

// monthlyPay is the top of a salary range in dollars a month, if it can be read.
func monthlyPay(salary string) (float64, bool) {
	upper, currency := strings.ToUpper(salary), ""
	for code := range perDollar {
		if strings.Contains(upper, code) {
			currency = code
		}
	}
	for symbol, code := range symbols {
		if currency == "" && strings.Contains(salary, symbol) {
			currency = code
		}
	}
	top := 0.0
	for _, m := range amount.FindAllStringSubmatch(salary, -1) {
		n, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		switch strings.ToLower(m[2]) {
		case "k":
			n *= 1_000
		case "m":
			n *= 1_000_000
		}
		top = max(top, n)
	}
	if currency == "" || top == 0 {
		return 0, false
	}
	top /= perDollar[currency]

	lower := strings.ToLower(salary)
	switch {
	case strings.Contains(lower, "hour") || strings.Contains(lower, "/hr"):
		return top * 160, true
	case strings.Contains(lower, "month"):
		return top, true
	case strings.Contains(lower, "year") || strings.Contains(lower, "annual") || top >= 15_000:
		return top / 12, true
	}

	return 0, false
}
