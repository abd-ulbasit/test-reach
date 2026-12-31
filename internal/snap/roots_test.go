package snap

import (
	"slices"
	"testing"

	"testreach/internal/objects"
)

// A folder may be called my.test. Its program is not a test binary, and its variables called
// tests or benchmarks are ordinary variables.
func TestProgramNamedLikeATestBinary(t *testing.T) {
	t.Parallel()
	main := edit{"my.test/main.go", "", "package main\n\nvar tests = []string{\"a\"}\n\nvar benchmarks = 1\n\nfunc main() { println(tests[0], benchmarks) }\n"}
	o := Options{Packages: []string{"./my.test"}}
	const name = "example.com/probe/my.test"
	a := newProject(t, main).take(o).Programs[name]
	b := newProject(t, main, edit{"my.test/main.go", `{"a"}`, `{"b"}`}, edit{"my.test/main.go", "benchmarks = 1", "benchmarks = 2"}).take(o).Programs[name]
	got := describe(objects.Compare(a, b))
	for _, want := range []string{"code data main.tests", "code data main.benchmarks"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
}
