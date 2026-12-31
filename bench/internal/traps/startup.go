package traps

import "testreach/bench/internal/change"

// startup traps: what happens before the first test, in servers and in the test program.
func startup() []change.Change {
	const registry = "internal/boot/registry/"
	return []change.Change{
		trap("new-init", "start-up", "new init() in the server", "TestStandardFee",
			write("internal/pricing/zz_new.go", "package pricing\n\nfunc init() { standardFee++ }\n")),
		trap("new-start-variable", "start-up", "new variable with start-up code", "TestHours",
			write("internal/info/zz_new.go", "package info\n\nvar zzNew = func() int { opening++; return opening }()\n")),
		trap("library-init", "start-up", "new init() in a library", "TestCurrencySymbol TestExpectedCurrency TestReceiptPage",
			write("shoplib/money/zz_new.go", "package money\n\nfunc init() { symbols[\"EUR\"] = \"e\" }\n")),
		trap("order-import", "start-up", "one new import turns the start-up order around", "TestPipeline TestFirstStage",
			write("internal/boot/alpha/zz_new.go", "package alpha\n\nimport _ \"example.com/shop/internal/boot/beta\"\n")),
		trap("order-rename", "start-up", "a renamed file turns the start-up order around", "TestStartSteps",
			change.Edit{Op: change.Rename, Path: registry + "serve.go", To: registry + "first.go"}),
		trap("init-gone", "start-up", "init() no longer runs", "TestPipeline",
			replace("internal/boot/beta/beta.go", "func init()", "func zzNotInit()")),
		trap("set-up-config", "file", "file that the server reads once, before any test", "TestMotto",
			replace("config/server.conf", "every day", "every week")),
		trap("test-main", "start-up", "new TestMain", "TestCurrencySymbol TestExpectedCurrency",
			write("e2e/zz_main_test.go", "package e2e\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n"+
				"func TestMain(m *testing.M) {\n\tos.Setenv(\"SHOP_CURRENCY\", \"USD\")\n\tos.Exit(m.Run())\n}\n")),
		trap("test-init", "start-up", "init() in a test file", "TestCurrencySymbol TestExpectedCurrency",
			write("e2e/zz_init_test.go", "package e2e\n\nimport \"os\"\n\nfunc init() { os.Setenv(\"SHOP_CURRENCY\", \"USD\") }\n")),
		trap("test-start-variable", "start-up", "new start-up variable in a test file", "TestCurrencySymbol TestExpectedCurrency",
			write("e2e/zz_var_test.go", "package e2e\n\nimport \"os\"\n\nvar zzNew = os.Setenv(\"SHOP_CURRENCY\", \"USD\")\n")),
		trap("test-helper", "function", "helper function of the tests changes", "TestCourierTable",
			replace("e2e/helpers_test.go", "return strings.TrimSpace(string(out))",
				"return strings.TrimSpace(strings.Replace(string(out), \"1. \", \"\", 1))")),
	}
}
