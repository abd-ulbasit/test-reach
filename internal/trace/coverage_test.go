//go:build linux

package trace_test

import (
	"debug/elf"
	"debug/gosym"
	"os"
	"os/exec"
	"path"
	"regexp"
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
	// The two name functions differently (linknames, receivers), so compare where each
	// function is written: the file and line of its "func".
	hit := map[string]bool{}
	entry, table := symbols(t, env(t, "REACH_TD")+"/big")
	for _, n := range append(p.Hit, p.Live...) {
		if a, ok := entry[n]; ok {
			file, line, _ := table.PCToLine(a)
			hit[place(file, line)] = true
		}
	}
	list := exec.Command(env(t, "REACH_TD")+"/covdata", "func", "-i="+cov)
	out, err := list.Output()
	if err != nil {
		t.Fatalf("covdata: %v", err)
	}
	ran, missed := 0, []string{}
	line := regexp.MustCompile(`^(.*\.go):(\d+):\s+(\S+)\s+([\d.]+)%`)
	for _, l := range strings.Split(string(out), "\n") {
		m := line.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if pct, _ := strconv.ParseFloat(m[4], 64); pct == 0 {
			continue
		}
		ran++
		n, _ := strconv.Atoi(m[2])
		if !hit[place(m[1], n)] {
			missed = append(missed, m[1]+":"+m[2]+" "+m[3])
		}
	}
	t.Logf("coverage says %d functions ran, %d are not in the record; record has %d", ran, len(missed), len(p.Hit))
	if ran < 500 {
		t.Errorf("only %d functions ran: the comparison is not working", ran)
	}
	for _, n := range missed {
		t.Errorf("ran but not recorded: %s", n)
	}
}

// place is the last folder, file and line.
func place(file string, line int) string {
	return path.Join(path.Base(path.Dir(file)), path.Base(file)) + ":" + strconv.Itoa(line)
}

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
