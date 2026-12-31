package traps

import "testreach/bench/internal/change"

// code traps: the body of a function changes.
func code() []change.Change {
	return []change.Change{
		trap("rare-handler", "function", "a handler that few tests use", "TestCouriers TestCourierTable",
			replace("internal/pricing/pricing.go", `strings.Join(couriers, ",")`, `strings.Join(couriers, ";")`)),
		trap("library-body", "function", "library function body", "TestDiscount",
			replace("shoplib/money/money.go", "cents >= 1000", "cents > 2000")),
		trap("client-body", "function", "function of the client, a process per call", "TestCourierTable",
			replace("cmd/shopctl/main.go", `"%d. %s\n", i+1`, `"%d) %s\n", i+1`)),
		trap("worker-body", "function", "function of the worker", "TestWorkerResize",
			replace("cmd/shopworker/main.go", "n/2", "n/4")),
		trap("loop-only", "function", "function that only the old loop runs", "TestStats",
			replace("internal/jobs/loop.go", "6 * 7", "6 * 8")),
		trap("timer-only", "function", "function that only a timer runs", "TestReminder",
			replace("internal/jobs/jobs.go", `"reminded "+who`, `"told "+who`)),
		trap("generic-body", "function", "generic function", "TestProductCount",
			replace("internal/catalog/catalog.go", "total += v", "total += v + 1")),
		trap("assembly-body", "function", "assembly body", "TestChecksum TestParcelCode",
			replace("internal/checksum/add_arm64.s", "ADD R1, R0, R0", "SUB R1, R0, R0"),
			replace("internal/checksum/add_amd64.s", "ADDQ BX, AX", "SUBQ BX, AX")),
		trap("constant", "function", "constant in a comparison", "TestWeightLimit",
			replace("internal/pricing/pricing.go", "weightLimit = 30", "weightLimit = 29")),
		trap("struct-tag", "data", "struct tag read by encoding/json", "TestProductJSON",
			replace("internal/catalog/catalog.go", `json:"price_cents"`, `json:"price"`)),
		trap("reflect-method", "data", "new method seen by reflection", "TestActions",
			appendTo("internal/ops/ops.go", "\n// Abort stops.\nfunc (Actions) Abort() string { return \"aborted\" }\n")),
		trap("interface-method", "data", "new method satisfies an interface", "TestShipPost",
			appendTo("internal/ship/ship.go", "\n// Insurance of a parcel.\nfunc (Post) Insurance() int { return 20 }\n")),
		trap("inlined-helper", "function", "a helper that is inlined changes the name runtime.Caller(2) gives", "TestAuditName",
			replace("internal/audit/audit.go", "func Note() { emit() }",
				"func Note() { note() }\n\nfunc note() { emit() }")),
		trap("struct-of", "unknown", "an unused function mentions a type that reflect.StructOf builds", "TestShape",
			write("internal/shape/extra.go", "package shape\n\nimport (\n\t\"fmt\"\n\t\"time\"\n)\n\n"+
				"//go:noinline\nfunc extra() {\n\tfmt.Println(struct {\n\t\ttime.Time\n\t\tN int\n\t}{})\n}\n")),
		trap("kept-loader", "function", "loader of a value that the server keeps", "TestKeptTitleFirst TestKeptTitleLater",
			replace("internal/kept/kept.go", `strings.ToUpper("corner shop")`, `strings.ToUpper("the shop")`)),
		trap("cached-type", "data", "struct tag of a type that encoding/json has cached", "TestBadgeFirst TestBadgeLater",
			replace("internal/kept/kept.go", `json:"who"`, `json:"name"`)),
	}
}
