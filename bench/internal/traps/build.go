package traps

import "testreach/bench/internal/change"

// build traps: what is not in any source file that a test uses, or in none at all.
func build() []change.Change {
	with := func(c change.Change, set func(*change.Change)) change.Change { set(&c); return c }
	return []change.Change{
		with(trap("x-value", "build-info", "the -X value", "TestVersion"),
			func(c *change.Change) { c.X = "1.5.0" }),
		trap("module-version", "build-info", "library version in the module list", "TestModuleVersion",
			replace("go.mod", "require example.com/shoplib v1.2.0", "require example.com/shoplib v1.3.0")),
		with(trap("build-flag", "build", "linker flag that strips the symbol table the server reads", "TestSymbols"),
			func(c *change.Change) { c.Ldflags = "-s" }),
		with(trap("build-tag", "build", "build tag switched on", "TestNoPromotion TestBuildFlags"),
			func(c *change.Change) { c.Tags = "promo" }),
		with(trap("env-server", "environment", "variable that the server reads by name", "TestRegion TestGreeting"),
			func(c *change.Change) { c.Env = map[string]string{"SHOP_REGION": "us"} }),
		with(trap("env-test", "environment", "variable that the test reads too", "TestExpectedCurrency TestReceiptPage"),
			func(c *change.Change) { c.Env = map[string]string{"SHOP_CURRENCY": "USD"} }),
		trap("line-shift", "line", "a comment line moves a runtime.Caller line", "TestErrorOrigin",
			replace("internal/diag/origin.go", "package diag\n", "// Origin.\npackage diag\n")),
		trap("line-shift-inside", "line", "a comment inside an earlier function moves the line", "TestErrorOrigin",
			replace("internal/diag/origin.go", "return filepath.Base(file), line", "// base name only\n\treturn filepath.Base(file), line")),
		trap("caller-file", "line", "renamed source file changes the name in an answer", "TestErrorOrigin",
			change.Edit{Op: change.Rename, Path: "internal/diag/origin.go", To: "internal/diag/raised.go"}),
		trap("new-test", "new-test", "a new test that fails", "TestZzNewWrong",
			write("e2e/zz_new_test.go", "package e2e\n\nimport \"testing\"\n\nfunc TestZzNewWrong(t *testing.T) { want(t, \"/fee/standard\", \"fee=1\") }\n")),
		trap("outside-server", "outside-server", "a service that is not recorded changes", "TestPayment",
			replace("cmd/payd/main.go", "const extra = 0", "const extra = -9900")),
		trap("outside-config", "outside-server", "settings of a service that is not recorded", "TestPayment",
			replace("deploy/pay.conf", "limit=10000", "limit=100")),
		with(trap("outside-only-file", "unread-file", "a file that only an unrecorded program reads", "TestDoorSign",
			replace("deploy/sign.txt", "Push", "Pull")),
			func(c *change.Change) { c.Strict = true }),
		with(trap("leftover-state", "", "a test leaves something in the server that breaks a later test", "TestGuestBGreeted",
			replace("internal/guest/guest.go", `names = append(names, r.URL.Query().Get("name"))`,
				`names = append(names, r.URL.Query().Get("name"))`+"\n\tword = \"go away\"")),
			func(c *change.Change) { c.Gap = "what an earlier test left behind in a shared server" }),
	}
}
