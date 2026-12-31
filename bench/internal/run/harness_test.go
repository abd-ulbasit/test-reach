package run

// A small project made of shell scripts, so that the judge can be run without Linux, without a
// build and without the real tool. The tests, the servers and "reach plan" all answer as told.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"testreach/bench/internal/change"
	"testreach/bench/internal/project"
	"testreach/bench/internal/reach"
)

type rig struct {
	*slot
	t                        *testing.T
	bin, raw, answers, state string
	names                    []string
}

var slotNumber atomic.Int32

// freeSlot gives a slot number whose server port nobody listens on.
func freeSlot(t *testing.T) int {
	for range 500 {
		i := 300 + int(slotNumber.Add(1))
		l, err := net.Listen("tcp", (&slot{index: i}).addr(0))
		if err == nil {
			l.Close()
			return i
		}
	}
	t.Fatal("no free port")
	return 0
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// newRig makes the project. tests are pairs of a name and the shell lines of that test; they run
// in this order. In the lines, $S is a folder for what tests leave behind: "$S/server" is gone
// when a server starts again, "$S/disk" when the next run of all tests starts, and $N is the
// number of that run, from 1.
func newRig(t *testing.T, tests ...string) *rig {
	t.Helper()
	root := t.TempDir()
	g := &rig{t: t, bin: filepath.Join(root, "new"), raw: filepath.Join(root, "raw"),
		answers: filepath.Join(root, "answers"), state: filepath.Join(root, "state")}
	for i := 0; i < len(tests); i += 2 {
		g.names = append(g.names, tests[i])
		write(t, filepath.Join(root, "tests", tests[i]), tests[i+1]+"\n")
	}
	write(t, filepath.Join(root, "list"), strings.Join(g.names, "\n")+"\n")
	for _, d := range []string{g.state, g.raw, g.answers} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sh := func(path, body string) { write(t, path, "#!/bin/sh\nS='"+g.state+"'\n"+body+"\n") }
	sh(filepath.Join(g.bin, "shopd"), `rm -f "$S/server"`)
	sh(filepath.Join(g.bin, "shopworker"), "")
	sh(filepath.Join(g.bin, "shopctl"), "")
	sh(filepath.Join(g.bin, "payd"), `rm -f "$S/disk"; echo . >>"$S/runs"`)
	sh(filepath.Join(g.bin, "e2e"), fmt.Sprintf(`[ "$1" = -test.list ] && exec cat '%[1]s/list'
name=${2#?}; name=${name%%?}
N=$(($(wc -l <"$S/runs")))
. "%[1]s/tests/$name"`, root))
	tool := filepath.Join(root, "reach")
	sh(tool, fmt.Sprintf(`[ "$1" = plan ] || exit 0
row= cfg=
while [ $# -gt 0 ]; do case "$1" in -without) row=$2;; -config) cfg=$2;; esac; shift; done
mode=isolated; grep -q Isolated "$cfg" || mode=shared
f='%s'/$mode${row:+-$row}.json
[ -f "$f" ] || { echo "no plan for $mode $row" >&2; exit 1; }
cat "$f"`, g.answers))
	settings := filepath.Join(root, "settings.json")
	write(t, settings, `{"Isolated":true,"Keep":1}`)

	cfg := Config{Project: project.Shop(""), Work: filepath.Join(root, "work"), Out: filepath.Join(root, "out"),
		Tool: reach.Tool{Path: tool, Config: settings}}
	g.slot = newSlot(cfg, freeSlot(t))
	for _, d := range []string{g.path("env"), filepath.Join(g.tree, "e2e")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

// plan sets the answer for "isolated" or "shared" settings, or "isolated-ROW" and "shared-ROW"
// for a line of the rule switched off: the named tests run, the others are skipped. An answer
// that is not set means that the tool fails.
func (g *rig) plan(which string, run ...string) { g.fullPlan(which, nil, run...) }

func (g *rig) fullPlan(which string, everything []string, run ...string) {
	p := reach.Plan{Old: "a", New: "b", Everything: everything}
	for _, n := range g.names {
		p.Tests = append(p.Tests, reach.Decision{Test: n, Run: slices.Contains(run, n)})
	}
	data, err := json.Marshal(p)
	if err != nil {
		g.t.Fatal(err)
	}
	write(g.t, filepath.Join(g.answers, which+".json"), string(data))
}

func (g *rig) compared() (Result, error) {
	r := Result{Change: change.Change{ID: "c"}, Status: "ok"}
	err := g.compare(g.raw, g.bin, r.Change, &r)
	return r, err
}

func (g *rig) judged() Result {
	g.t.Helper()
	r, err := g.compared()
	if err != nil {
		g.t.Fatal(err)
	}
	return r
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}
