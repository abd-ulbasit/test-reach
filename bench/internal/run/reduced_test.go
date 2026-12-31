package run

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"testreach/bench/internal/drive"
)

// For: a skip that hid a failure not reported, or a test that still fails in either of the
// reduced runs called hidden.
func TestReducedRunFindsWhatTheSkipHid(t *testing.T) {
	t.Parallel()
	// Runs 1 and 2 are the full ones, 3 and 4 the reduced ones.
	g := newRig(t,
		"TestLeaves", `touch "$S/disk"`,
		"TestAfterIt", `[ ! -e "$S/disk" ]`,
		"TestAgainInFirst", `[ $N -gt 3 ]`,
		"TestAgainInSecond", `[ $N = 3 ]`,
		"TestSkippedAndBroken", breaks)
	g.plan("isolated", "TestAfterIt", "TestAgainInFirst", "TestAgainInSecond")
	r := g.judged()
	same(t, "Failed", r.Failed, "TestAfterIt", "TestAgainInFirst", "TestAgainInSecond", "TestSkippedAndBroken")
	same(t, "Hidden", r.Hidden, "TestAfterIt")
	if !r.Reduced {
		t.Error("Reduced is false")
	}
}

// For: a line of the rule that is left out, a miss put under the wrong line, and a tool that
// fails with a line switched off counted as a miss.
func TestTeethAsksEveryRow(t *testing.T) {
	g := newRig(t, "TestA", passes, "TestB", passes)
	g.cfg.Rows = []string{"first", "keeps", "silent", "last"}
	plans := map[string][]string{"first": {"TestB"}, "keeps": {"TestA", "TestB"}, "last": {"TestA"}}
	for row, run := range plans {
		g.plan("isolated-"+row, run...)
	}
	g.plan("isolated", "TestA", "TestB")
	r := Result{Failed: []string{"TestA", "TestB"}}
	err := g.teeth(g.raw, &r, func(row string) (map[string]bool, []byte, error) {
		run, ok := plans[row]
		if !ok {
			run = []string{"TestA", "TestB"} // no answer: everything runs
		}
		selected := map[string]bool{}
		for _, n := range run {
			selected[n] = true
		}
		return selected, []byte(row), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Without) != 2 {
		t.Errorf("Without = %q", r.Without)
	}
	same(t, "without first", r.Without["first"], "TestA")
	same(t, "without last", r.Without["last"], "TestB")
	if got, err := os.ReadFile(filepath.Join(g.raw, "plan-without-last.json")); err != nil || string(got) != "last" {
		t.Errorf("plan of the row: %q %v", got, err)
	}
}

// For: a test dropped from, or a passing one added to, what failed and its output.
func TestFailuresKeepsEveryOne(t *testing.T) {
	results := []drive.Result{{Name: "a", Output: "1"}, {Name: "b", OK: true}, {Name: "c", Output: "3"}}
	same(t, "failures", failures(results), "a", "c")
	if got := outputs(results); len(got) != 2 || got["a"] != "1" || got["c"] != "3" {
		t.Errorf("outputs = %q", got)
	}
}

// For: a recording in which a test failed being used to aim and to judge.
func TestRecordingWithAFailureIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	for _, ok := range []bool{true, false} {
		if err := drive.Write(path, []drive.Result{{Name: "a", OK: true}, {Name: "b", OK: ok}}); err != nil {
			t.Fatal(err)
		}
		if err := recordedPassed(path); (err == nil) != ok {
			t.Errorf("all passed %v: %v", ok, err)
		}
	}
}

// For: a test program that cannot list giving no tests, so that nothing fails.
func TestListFailureKeepsTheTestsOfTheBase(t *testing.T) {
	g := newRig(t, "TestA", passes)
	g.baseTests = []drive.Test{{Name: "TestA", Bin: "/base/e2e"}, {Name: "TestB", Bin: "/base/e2e"}}
	write(t, filepath.Join(g.bin, "e2e"), "#!/bin/sh\nexit 2\n")
	tests, broken := g.tests(g.bin)
	if broken == nil {
		t.Error("nothing says that the list is the one of the base")
	}
	var names []string
	for _, x := range tests {
		names = append(names, x.Name)
		if x.Bin != filepath.Join(g.bin, "e2e") {
			t.Errorf("%s runs %s", x.Name, x.Bin)
		}
	}
	if !slices.Equal(names, []string{"TestA", "TestB"}) {
		t.Errorf("tests = %q", names)
	}
	if r := g.judged(); r.NoList == "" {
		t.Error("the result does not say that the new program could not list")
	}
}

// For: a version without any test, where nothing can break, counting as judged and clean.
func TestNoTestsIsAnError(t *testing.T) {
	g := newRig(t)
	if r, err := g.compared(); err == nil {
		t.Errorf("no tests at all, and the result is %+v", r)
	}
}

// For: a file outside the tree that the changed version has rewritten when the tool is asked again.
// Then another row catches the change, and no trap about such a file can show that its row matters.
func TestEveryQuestionFindsTheRecordedFile(t *testing.T) {
	g := newRig(t, "TestBroken", breaks)
	g.cfg.Rows = []string{"file"}
	g.baseSign = []byte("as recorded")
	log := filepath.Join(t.TempDir(), "seen")
	write(t, filepath.Join(g.bin, "payd"), "#!/bin/sh\necho changed >'"+g.signFile()+"'\n")
	tool, err := os.ReadFile(g.cfg.Tool.Path)
	if err != nil {
		t.Fatal(err)
	}
	look := "#!/bin/sh\n[ \"$1\" = plan ] && { cat '" + g.signFile() + "'; echo; } >>'" + log + "'\n"
	write(t, g.cfg.Tool.Path, look+strings.TrimPrefix(string(tool), "#!/bin/sh\n"))
	g.plan("isolated", "TestBroken")
	g.plan("isolated-file")
	g.plan("shared", "TestBroken")
	g.judged()
	seen, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(seen), "as recorded\n"); n < 3 || strings.Contains(string(seen), "changed") {
		t.Errorf("the tool found this file when it was asked:\n%s", seen)
	}
}
