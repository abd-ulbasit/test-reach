package rule

import (
	"slices"
	"strings"
	"testing"

	"testreach/internal/record"
	"testreach/internal/snap"
)

// family is a run in which TestA starts a daemon and TestB uses it. The daemon (9) came from a
// helper (8), which has ended, and the helper from the server (1), which was there from the start.
func family(w *world) {
	for _, i := range []int{1, 3} {
		first := w.recs[i]
		first.Procs[0].Hit = []string{"shop.handle"}
		first.Procs = append(first.Procs,
			record.Proc{ID: 8, Parent: 1, Program: "s", Exe: "/bin/server", Born: 1, Ended: true, Hit: []string{"shop.never"}},
			record.Proc{ID: 9, Parent: 8, Program: "s", Exe: "/bin/server", Born: 1, Hit: []string{"shop.other"}})
		later := *first
		later.Name, later.Seq = "TestB", 2
		later.Procs = []record.Proc{{ID: 9, Parent: 8, Program: "s", Exe: "/bin/server", Born: 1, Hit: []string{"shop.other"}}}
		w.recs = append(w.recs, &later)
	}
}

// A daemon goes on with what the processes it came from have read, long after they ended.
func TestParentsOfADaemonCount(t *testing.T) {
	for _, c := range []struct {
		name, changed string
		want          bool
	}{
		{"what the helper did", "shop.never", true},
		{"what the server did before it started the helper", "shop.handle", true},
		{"what nobody of the family did", "shop.about", false},
	} {
		w := newWorld()
		family(w)
		w.replace(fn(c.changed, "2"))
		if got := w.decide(t).Tests[1].Run; got != c.want {
			t.Errorf("%s: TestB runs = %v, want %v", c.name, got, c.want)
		}
	}
}

// If the server had been recorded without the helper it started, nobody could say what came along.
func TestMissingParentRuns(t *testing.T) {
	w := newWorld()
	family(w)
	first := w.recs[1]
	first.Procs = slices.DeleteFunc(first.Procs, func(p record.Proc) bool { return p.ID == 8 })
	got := w.decide(t).Tests[1]
	if !got.Run || got.Reasons[0].Row != RowUnknown || !strings.Contains(got.Reasons[0].What, "process 8") {
		t.Errorf("TestB: %+v, want it to run because process 8 is missing", got)
	}
}

// The runtime looks at the length of the module list and at nothing else, in every program.
func TestRuntimeKeepsTheModuleList(t *testing.T) {
	for _, c := range []struct {
		name, function string
		want           []Reason
	}{
		{"the runtime", "runtime.schedinit", nil},
		{"somebody else", "runtime.schedinitx", []Reason{{RowBuildInfo, "runtime.schedinitx"}}},
	} {
		w := newWorld()
		for _, v := range []*snap.Snapshot{w.old, w.new} {
			s := fn(c.function, "1", "runtime.modinfo")
			v.Programs[server].Symbols[s.Key] = append(v.Programs[server].Symbols[s.Key], s)
		}
		for _, p := range w.procs() {
			p.Hit = append(p.Hit, c.function)
		}
		w.new.Programs[server].Modules = []string{"lib v2"}
		if got := w.decide(t).Tests[0].Reasons; !slices.Equal(got, c.want) {
			t.Errorf("%s: reasons are %q, want %q", c.name, got, c.want)
		}
	}
}

// What was read in a folder that the recorder left out is unknown.
func TestIgnoredFolders(t *testing.T) {
	for _, c := range []struct {
		name, folder, outside string
		want                  bool
	}{
		{"outside, and the settings speak for it", "/logs", "one image", false},
		{"outside, and nobody speaks for it", "/logs", "", true},
		{"in the source tree", root + "/logs", "one image", true},
		{"the source tree is in it", "/", "one image", true},
	} {
		w := newWorld()
		w.cfg.Outside = c.outside
		w.recs[1].Ignored = []string{c.folder}
		if got := w.decide(t).Tests[0]; got.Run != c.want {
			t.Errorf("%s: runs = %v because of %q, want %v", c.name, got.Run, got.Reasons, c.want)
		}
	}
}

func TestHolds(t *testing.T) {
	for _, c := range []struct {
		folder, path string
		want         bool
	}{
		{"/src", "/src", true}, {"/src", "/src/a/b", true}, {"/src", "/src/..a", true}, {"/", "/etc", true},
		{"/src", "/", false}, {"/src", "/srcs/a", false}, {"/src/a", "/src/b", false}, {"/src", "/etc/hosts", false},
		{"/src", "a", false}, {"src", "/src/a", false}, // one is absolute and the other is not
	} {
		if got := holds(c.folder, c.path); got != c.want {
			t.Errorf("%s holds %s: %v", c.folder, c.path, got)
		}
	}
}
