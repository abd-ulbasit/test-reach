package traps

import "testreach/bench/internal/change"

const pricing = "internal/pricing/pricing.go"

// data traps: values that code reads.
func data() []change.Change {
	return []change.Change{
		trap("variable", "data", "a package variable gets another value", "TestStandardFee",
			replace(pricing, "standardFee = 500", "standardFee = 550")),
		trap("swap-ints", "data", "two int variables swap values", "TestStandardFee TestExpressFee",
			replace(pricing, "standardFee = 500", "standardFee = 900"),
			replace(pricing, "expressFee = 900", "expressFee = 500")),
		trap("swap-strings", "data", "two string variables swap values", "TestCacheNames",
			replace(pricing, `chartSuffix = ".chart"`, `chartSuffix = ".prov"`),
			replace(pricing, `provSuffix = ".prov"`, `provSuffix = ".chart"`)),
		trap("value-of-another", "data", "a variable takes the value another one has", "TestExpressFee",
			replace(pricing, "expressFee = 900", "expressFee = 500")),
		trap("swap-facts", "data", "two variables of another package swap", "TestOutside",
			replace("internal/info/info.go", "parking = 40", "parking = 12"),
			replace("internal/info/info.go", "lockers = 12", "lockers = 40")),
		trap("map-entry", "data", "one entry of a package map", "TestStock",
			replace("internal/catalog/catalog.go", `"pear": 1`, `"pear": 2`)),
		trap("slice-order", "data", "order of a package slice", "TestCouriers TestCourierTable",
			replace(pricing, `"ada", "bo", "cy"`, `"bo", "ada", "cy"`)),
		trap("start-variable", "data", "value made by start-up code", "TestZone",
			replace(pricing, `"us": "far"`, `"us": "faraway"`)),
		trap("library-variable", "data", "library package data", "TestCurrencySymbol TestExpectedCurrency TestReceiptPage",
			replace("shoplib/money/money.go", `"EUR": "E"`, `"EUR": "Eu"`)),
		trap("library-embed", "data", "data file embedded by a library", "TestTaxUK",
			replace("shoplib/rates/rates.txt", "uk 17", "uk 18")),
		trap("embedded", "data", "embedded string", "TestBanner TestBannerWidth",
			replace("internal/pages/assets/banner.txt", "THE SHOP", "A SHOP")),
		trap("embed-pattern-new", "data", "new file matches an embedded pattern", "TestHelpIndex",
			write("internal/pages/assets/help/zz-hours.txt", "Nine to five.\n")),
		trap("embed-pattern-change", "data", "file of an embedded pattern changes", "TestHelpTopic",
			replace("internal/pages/assets/help/returns.txt", "30 days", "14 days")),
	}
}
