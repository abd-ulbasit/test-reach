// Package money formats amounts. It stands for a third-party library.
package money

import "fmt"

// symbols is library data.
var symbols = map[string]string{"EUR": "E", "USD": "$", "GBP": "L"}

// Format writes cents as an amount with the currency symbol.
func Format(cents int, currency string) string {
	return fmt.Sprintf("%s%d.%02d", symbols[currency], cents/100, cents%100)
}

// Discount takes ten percent off large amounts.
func Discount(cents int) int {
	if cents >= 1000 {
		return cents - cents/10
	}
	return cents
}
