//go:build linux

package trace_test

import (
	"debug/elf"
	"debug/gosym"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestAgainstCoverage compares with Go's coverage counters, a method that shares nothing
// with the recorder. The program is built without inlining, so every function that coverage
// saw running must have been entered.
func TestAgainstCoverage(t *testing.T) {
	r := newRun(t)
	cov := r.dir + "/cov"
	os.Mkdir(cov, 0o755)
	t.Setenv("GOCOVERDIR", cov)
	r.record([]string{"-name", "n"}, r.armed("big"))
	r.noWarnings()
	p := r.one(r.named("n"), "big")
	// The two name functions differently (linknames, receivers), so compare by place.
	entered := map[uint64]bool{}
	entry, table := symbols(t, env(t, "REACH_TD")+"/big")
	for _, n := range append(p.Hit, p.Live...) {
		entered[entry[n]] = true
	}
	code := map[string][]start{}
	for _, f := range table.Funcs {
		file, line, _ := table.PCToLine(f.Entry)
		code[short(file)] = append(code[short(file)], start{line, entered[f.Entry], strings.Contains(f.Name, ".func")})
	}
	for _, fns := range code {
		slices.SortFunc(fns, func(a, b start) int { return a.line - b.line })
	}
	list := exec.Command(env(t, "REACH_TD")+"/covdata", "func", "-i="+cov)
	out, err := list.Output()
	if err != nil {
		t.Fatalf("covdata: %v", err)
	}
	total, missed := 0, []string{}
	line := regexp.MustCompile(`^(.*\.go):(\d+):\s+(\S+)\s+([\d.]+)%`)
	for _, l := range strings.Split(string(out), "\n") {
		m := line.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if pct, _ := strconv.ParseFloat(m[4], 64); pct == 0 {
			continue
		}
		total++
		if n, _ := strconv.Atoi(m[2]); !enteredAt(code[short(m[1])], n) {
			missed = append(missed, m[1]+":"+m[2]+" "+m[3])
		}
	}
	slices.Sort(missed)
	t.Logf("coverage says %d functions ran, %d are not in the record; record has %d", total, len(missed), len(p.Hit))
	if total < 500 {
		t.Errorf("only %d functions ran: the comparison is not working", total)
	}
	for _, n := range missed {
		t.Errorf("ran but not recorded: %s", n)
	}
}

// start is the line of a "func" in one file, and whether the recorder saw that function entered.
type start struct {
	line             int
	entered, closure bool
}

// enteredAt tells whether the function that holds a line was entered. The coverage tool gives
// the line of a function's first statement. A closure that starts on that very line may be
// part of the statement, so then the function around it is asked too.
func enteredAt(fns []start, line int) bool {
	at := 0 // where the function that holds the line starts
	for _, f := range slices.Backward(fns) {
		switch {
		case f.line > line:
		case f.line < at:
			return false
		case f.entered:
			return true
		case f.line < line || !f.closure:
			at = f.line
		}
	}
	return false
}

func TestEnteredAt(t *testing.T) {
	fns := []start{{line: 3}, {line: 5, entered: true}, {line: 5}, {line: 9}, {line: 10}, {line: 11, closure: true}, {line: 20, entered: true}, {line: 21, closure: true}}
	for line, want := range map[int]bool{3: false, 4: false, 5: true, 8: true, 9: false, 10: false, 11: false, 12: false, 20: true, 21: true, 99: false} {
		if got := enteredAt(fns, line); got != want {
			t.Errorf("line %d: %v", line, got)
		}
	}
}

// short is the last folder and the file.
func short(file string) string { return path.Join(path.Base(path.Dir(file)), path.Base(file)) }

func symbols(t *testing.T, bin string) (map[string]uint64, *gosym.Table) {
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	entry := map[string]uint64{}
	var text uint64
	for _, s := range syms {
		entry[s.Name] = s.Value
		if s.Name == "runtime.text" {
			text = s.Value
		}
	}
	data, err := f.Section(".gopclntab").Data()
	if err != nil {
		t.Fatal(err)
	}
	table, err := gosym.NewTable(nil, gosym.NewLineTable(data, text))
	if err != nil {
		t.Fatal(err)
	}
	return entry, table
}
