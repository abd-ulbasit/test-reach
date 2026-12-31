package traps

import "testreach/bench/internal/change"

// controls break nothing. A good rule skips most tests for them.
func controls() []change.Change {
	control := func(id, desc string, edits ...change.Edit) change.Change {
		return trap("control-"+id, "", desc, "", edits...)
	}
	return []change.Change{
		control("unused-function", "a function that nothing calls",
			write("internal/pricing/zz_new.go", "package pricing\n\nfunc zzUnused() int { return 1 }\n")),
		control("comment", "comment in a file without runtime.Caller",
			replace("internal/ship/ship.go", "// Cost of sending by post.", "// Cost of sending by post, per parcel.")),
		control("comment-shifting-log", "comment above a function that logs its line, which no test reads",
			replace("internal/pages/pages.go", "// page renders one", "// Another line.\n// page renders one")),
		control("docs", "a file for people", replace("docs/notes.md", "for people", "for readers")),
		control("new-docs", "a new file that nothing reads", write("docs/more.md", "More.\n")),
		control("new-test", "a new test that passes",
			write("e2e/zz_new_test.go", "package e2e\n\nimport \"testing\"\n\nfunc TestZzNewRight(t *testing.T) { want(t, \"/fee/standard\", \"fee=500\") }\n")),
		control("unused-fixture", "a file in a folder that nothing lists",
			write("fixtures/notes.txt", "Nothing reads this.\n")),
		control("rare-handler-same", "a rare handler rewritten with the same answer",
			replace("internal/info/info.go", `return manager + ": " + slogan, nil`, `return fmt.Sprint(manager, ": ", slogan), nil`)),
	}
}
