package e2e

import (
	"os"
	"testing"
)

func TestReceiptPage(t *testing.T) {
	want(t, "/page?name=receipt", "Receipt for apple: E1.20")
}

func TestWelcomePage(t *testing.T) { want(t, "/page?name=welcome", "Welcome to the apple shop") }

func TestPageIndex(t *testing.T) { want(t, "/page", "receipt welcome") }

func TestBanner(t *testing.T) { want(t, "/banner", "=== THE SHOP ===") }

func TestBannerWidth(t *testing.T) { want(t, "/banner/width", "width=16") }

func TestHelpIndex(t *testing.T) { want(t, "/help", "returns shipping") }

func TestHelpTopic(t *testing.T) {
	want(t, "/help?topic=returns", "Send it back within 30 days.")
}

// The test itself reads the variable too.
func TestCurrencySymbol(t *testing.T) {
	symbol := map[string]string{"EUR": "E", "USD": "$"}[os.Getenv("SHOP_CURRENCY")]
	want(t, "/money?cents=250", symbol+"2.50")
}

func TestExpectedCurrency(t *testing.T) {
	if got := os.Getenv("SHOP_CURRENCY"); got != "EUR" {
		t.Fatalf("this shop sells in euros, not %q", got)
	}
	want(t, "/money?cents=5", "E0.05")
}
