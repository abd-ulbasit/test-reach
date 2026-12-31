package rule

import (
	"slices"
	"testing"

	"testreach/internal/record"
	"testreach/internal/snap"
)

func through(path, real, sha string, links ...string) record.File {
	f := record.File{Op: record.Open, Path: path, Real: real, SHA256: sha}
	for _, l := range links {
		f.Links = append(f.Links, record.Link{Path: l, Target: "somewhere"})
	}
	return f
}

// What a listing, a look at a file or a link gave while recording is not in the record. Only the
// version of the source ties it to the old snapshot.
func TestRecordingOfAnotherSource(t *testing.T) {
	every := func(w *world, f func(r *record.Record)) {
		for _, r := range w.recs {
			f(r)
		}
	}
	judge(t, []rowCase{
		{"another commit", RowUnknown, func(w *world) { w.recs[1].Commit = "older" }},
		{"no commit", RowUnknown, func(w *world) { w.recs[3].Commit = "" }},
		{"no commit in both", RowUnknown, func(w *world) {
			every(w, func(r *record.Record) { r.Commit = "" })
			w.old.Commit = ""
		}},
		{"no folder", RowUnknown, func(w *world) { w.recs[1].Root = "" }},
		{"edits that nobody committed, in both", RowUnknown, func(w *world) {
			every(w, func(r *record.Record) { r.Commit = "old" + record.Edited })
			w.old.Commit = "old" + record.Edited
		}},
		{"another folder", RowUnknown, func(w *world) { w.recs[1].Root = "/elsewhere" }},
		{"another folder, in a study", RowUnknown, func(w *world) { w.recs[1].Root, w.in.OtherBuild = "/elsewhere", true }},
		{"another commit, in a study", "", func(w *world) { w.recs[1].Commit, w.in.OtherBuild = "older", true }},
		{"an old recording without a folder, in a study", "", func(w *world) { w.recs[1].Commit, w.recs[1].Root, w.in.OtherBuild = "", "", true }},
	})
}

func TestLinksOutsideTheTree(t *testing.T) {
	same := func(w *world) { w.in.Outside = func(string) (string, bool) { return "one", true } }
	judge(t, []rowCase{
		{"from a link in the tree over one outside", RowUnknown, func(w *world) {
			w.reads(through(file("link"), "/etc/app/v1/conf", "one", file("link"), "/etc/app/current"))
			same(w)
		}},
		{"the same, but the image fixes what is outside", "", func(w *world) {
			w.reads(through(file("link"), "/etc/app/v1/conf", "one", file("link"), "/etc/app/current"))
			w.cfg.Outside = "one image"
		}},
		{"the same, but the run made that link", "", func(w *world) {
			f := through(file("link"), "/etc/app/v1/conf", "one", file("link"), "/etc/app/current")
			f.Links[1].Made = true
			w.reads(f)
			same(w)
		}},
		{"from outside over a link, the same file now", "", func(w *world) {
			w.reads(through("/etc/app/current/conf", "/etc/app/v1/conf", "one", "/etc/app/current"))
			same(w)
		}},
		{"from outside into the tree, to another file now", RowFile, func(w *world) {
			w.reads(through("/etc/app/conf", file("data/a.txt"), "a", "/etc/app/conf"))
			w.in.Outside = func(p string) (string, bool) { return "b", p == "/etc/app/conf" }
		}},
		{"from outside into the tree, the same file now", "", func(w *world) {
			w.reads(through("/etc/app/conf", file("data/a.txt"), "a", "/etc/app/conf"))
			w.in.Outside = func(p string) (string, bool) { return "a", p == "/etc/app/conf" }
		}},
	})
}

func TestLinkToARecordedProgram(t *testing.T) {
	judge(t, []rowCase{
		{"leads elsewhere now", RowLink, func(w *world) {
			f := through(file("link"), "/bin/server", "", file("link"))
			f.Op = record.Exec
			w.reads(f)
			w.entry("link", snap.Entry{Type: "link", Target: "/bin/other"})
		}},
	})
}

// A record holds the programs it saw running. A test may read one that only another test starts.
func TestProgramReadByATestThatDoesNotRunIt(t *testing.T) {
	const tool = "example.com/tool"
	for _, c := range []struct {
		name     string
		old, new string // hashes of the two builds, "none" if the snapshots do not have it
		run      bool
	}{{"changed", "1", "2", true}, {"the same", "1", "1", false}, {"both unknown", "", "", true}, {"in no snapshot", "none", "none", true}} {
		w := newWorld()
		w.cfg.Outside = "one image"
		w.reads(record.File{Op: record.Open, Path: "/bin/tool", Real: "/bin/tool", SHA256: "x"})
		for _, i := range []int{1, 3} {
			other := *w.recs[i]
			other.Name, other.Seq, other.Procs = "TestB", 2, nil
			other.Programs = map[string]record.Program{"t": {Path: "/bin/tool", Main: tool}}
			w.recs = append(w.recs, &other)
		}
		if c.old != "none" {
			w.old.Programs[tool], w.new.Programs[tool] = program(), program()
			w.old.Programs[tool].SHA256, w.new.Programs[tool].SHA256 = c.old, c.new
		}
		if got := w.decide(t).Tests[0]; got.Run != c.run {
			t.Errorf("%s: run = %v because of %v", c.name, got.Run, got.Reasons)
		}
	}
}

func TestWhoSpeaksForAFile(t *testing.T) {
	look := func(op record.Op) func(w *world) {
		return func(w *world) {
			w.reads(record.File{Op: op, Path: file("notes.txt"), Real: file("notes.txt")})
			w.entry("notes.txt", snap.Entry{Type: "file", Size: 9, Hash: "other, of one size"})
		}
	}
	judge(t, []rowCase{
		{"only looked at, and another reader may exist", RowUnread, look(record.Stat)},
		{"opened", RowFile, look(record.Open)},
		{"git's own folder", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file(".git/shallow"), Real: file(".git/shallow"), Missing: true})
		}},
		{"the recording that began with another value is not the last one", RowEnv, func(w *world) {
			w.asks("SHOP_MODE")
			w.recs[1].Env["SHOP_MODE"] = "q"
		}},
	})
}

// Names that only the linker knows have nothing to compare. They must not make every test run,
// and one that comes or goes must.
func TestNamesTheLinkerMakes(t *testing.T) {
	const mark = "go:textfipsstart"
	enter := func(w *world) {
		for _, p := range w.procs() {
			p.Hit = append(p.Hit, mark)
		}
	}
	judge(t, []rowCase{
		{"in both versions", "", func(w *world) {
			enter(w)
			w.old.Programs[server].Unresolved, w.new.Programs[server].Unresolved = []string{mark}, []string{mark}
		}},
		{"gone now", RowUnknown, func(w *world) {
			enter(w)
			w.old.Programs[server].Unresolved = []string{mark}
		}},
		{"not in the old version", RowUnknown, func(w *world) {
			enter(w)
			w.new.Programs[server].Unresolved = []string{mark}
		}},
	})
}

// Whoever excuses the variable that holds the module list has not excused those who ask for it.
func TestExcusedModuleListStillNamesWhoAsked(t *testing.T) {
	w := newWorld()
	w.cfg.Ignore = []Exception{{Row: RowData, What: moduleList, Why: "test"}}
	for _, p := range w.procs() {
		p.Hit = append(p.Hit, "shop.about")
	}
	w.new.Programs[server].Modules = []string{"lib v2"}
	if got := w.decide(t).Tests[0].Reasons; !slices.Contains(got, Reason{RowBuildInfo, "shop.about"}) {
		t.Errorf("reasons are %q", got)
	}
}

// A server that an earlier test started brings along what the recorder said about that time.
func TestWarningWhileAnEarlierTestStartedTheServer(t *testing.T) {
	for _, warned := range []bool{false, true} {
		w := newWorld()
		for _, i := range []int{1, 3} {
			later := *w.recs[i]
			later.Name, later.Seq = "TestB", 2
			later.Procs = []record.Proc{{ID: 5, Exe: "/bin/helper", Born: 1}}
			w.recs[i].Procs = append(w.recs[i].Procs, record.Proc{ID: 5, Exe: "/bin/helper", Born: 1})
			if warned {
				w.recs[i].Warnings = []string{"lost a process"}
			}
			w.recs = append(w.recs, &later)
		}
		if got := w.decide(t).Tests[1]; got.Test != "TestB" || got.Run != warned {
			t.Errorf("warned %v: %s runs = %v because of %v", warned, got.Test, got.Run, got.Reasons)
		}
	}
}
