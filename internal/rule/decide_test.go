package rule

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"testreach/internal/objects"
	"testreach/internal/record"
	"testreach/internal/snap"
)

const (
	server = "shop/cmd/server"
	root   = "/src/shop"
)

func hash(s string) objects.Hash { return sha256.Sum256([]byte(s)) }

func fn(name, code string, refs ...string) objects.Symbol {
	return objects.Symbol{Key: name, Name: name, Pkg: "shop", Kind: objects.Func, Code: hash(name + code), Frame: hash("f"), Line: hash("l"), LineNV: hash("l"), Refs: refs}
}

func data(name, value string, refs ...string) objects.Symbol {
	return objects.Symbol{Key: name, Name: name, Pkg: "shop", Kind: objects.Data, Code: hash(name + value), Refs: refs}
}

func program(symbols ...objects.Symbol) *objects.Program {
	p := &objects.Program{Root: server, SHA256: "build 1", Body: "body 1", GoVersion: "go1.27.5", Symbols: map[string][]objects.Symbol{}, InitOrder: []string{"runtime", "shop"}, LinkVars: map[string]string{"shop.version": "1"}, Modules: []string{"lib v1"}, Unexplained: map[string]objects.Hash{"shop/c": hash("c")}}
	for _, s := range symbols {
		p.Symbols[s.Key] = append(p.Symbols[s.Key], s)
	}
	return p
}

// version is a small world: a server with a few functions, and a source tree.
func version() *snap.Snapshot {
	tasks := data("shop..inittask", "init.0")
	tasks.Kind = objects.InitTask
	list := data("main.tests", "TestA")
	list.Kind = objects.TestList
	return &snap.Snapshot{
		Version: 1, Commit: "old", Root: root, Tool: "tool",
		Programs: map[string]*objects.Program{server: program(
			fn("shop.start", "1"), fn("shop.handle", "1", "shop.prices"), fn("shop.other", "1", "shop.unused"), fn("shop.loop", "1"),
			fn("shop.about", "1", "runtime.modinfo", "shop.version"), fn("shop.never", "1"), fn("shop.tiny", "1"),
			data("shop.prices", "10", "shop.names"), data("shop.names", "tea"), data("shop.unused", "0"),
			data("runtime.modinfo", ""), data("shop.version", ""), tasks, list)},
		Compiled: map[string][]string{server: {"server.go", "go.mod"}},
		Tree: map[string]snap.Entry{
			".":              {Type: "dir", Names: []string{"data", "go.mod", "link", "notes.txt", "server.go"}},
			"data":           {Type: "dir", Names: []string{"a.txt", "b.txt"}},
			"data/a.txt":     {Type: "file", Size: 1, Hash: "a"},
			"data/b.txt":     {Type: "file", Size: 1, Hash: "b"},
			"link":           {Type: "link", Target: "data/a.txt"},
			"notes.txt":      {Type: "file", Size: 9, Hash: "notes"},
			"server.go":      {Type: "file", Size: 9, Hash: "go"},
			"go.mod":         {Type: "file", Size: 9, Hash: "mod"},
			"untouched.json": {Type: "file", Size: 9, Hash: "json"},
		},
		Build: map[string]string{"GOVERSION": "go1.27.5", "flags": "-trimpath", "k8s": "v1.37.0"},
		Env:   map[string]string{"SHOP_MODE": "x", "OTHER": "y"}, EnvWhole: true,
	}
}

// recording is two runs of one test, TestA, against a server that was started in the set-up.
func recording() []*record.Record {
	var out []*record.Record
	for _, id := range []string{"r1", "r2"} {
		progs := map[string]record.Program{"s": {Path: "/bin/server", Main: server, SHA256: "build 1", NoTrap: []string{"shop.tiny"}}}
		setup := &record.Record{Version: 1, Setup: true, Seq: 0, Run: id, Status: record.Pass, Programs: progs, Commit: "old", Root: root,
			Env:   map[string]string{"SHOP_MODE": "x", "OTHER": "y"},
			Procs: []record.Proc{{ID: 1, Program: "s", Exe: "/bin/server", Born: 0, Hit: []string{"shop.start", "shop.loop"}}}}
		first := &record.Record{Version: 1, Name: "TestA", Seq: 1, Run: id, Status: record.Pass, Millis: 100, Programs: progs, Commit: "old", Root: root,
			Env:   map[string]string{"SHOP_MODE": "x", "OTHER": "y"},
			Procs: []record.Proc{{ID: 1, Program: "s", Exe: "/bin/server", Born: 0, Hit: []string{"shop.handle"}, Live: []string{"shop.loop"}}}}
		out = append(out, setup, first)
	}
	return out
}

type world struct {
	old, new *snap.Snapshot
	recs     []*record.Record
	cfg      *Config
	in       Input
}

func newWorld() *world {
	w := &world{old: version(), new: version(), recs: recording(), cfg: &Config{Harmless: []Claim{{"docs/**", "text for people"}}, BuildInputs: []string{"Makefile"}, Isolated: "each test starts its own server", MinRecordings: 2}}
	w.new.Commit = "new"
	return w
}

// proc is the server as TestA saw it in both runs.
func (w *world) procs() []*record.Proc {
	return []*record.Proc{&w.recs[1].Procs[0], &w.recs[3].Procs[0]}
}

func (w *world) reads(f record.File) {
	for _, p := range w.procs() {
		p.Files = append(p.Files, f)
	}
}

// build gives a program that was changed the hashes of another build.
func (w *world) build() {
	o, n := w.old.Programs[server], w.new.Programs[server]
	if o != nil && n != nil && fmt.Sprint(o.Symbols, o.LinkVars, o.Modules, o.InitOrder, o.GoDebug, o.GoVersion, o.Unexplained) != fmt.Sprint(n.Symbols, n.LinkVars, n.Modules, n.InitOrder, n.GoDebug, n.GoVersion, n.Unexplained) {
		n.SHA256, n.Body = "build 2", "body 2"
	}
}

func (w *world) asks(names ...string) {
	for _, p := range w.procs() {
		for _, n := range names {
			p.Env = append(p.Env, record.EnvRead{Name: n})
		}
	}
}

func (w *world) decide(t *testing.T) *Plan {
	t.Helper()
	w.build()
	w.in.Old, w.in.New, w.in.Records, w.in.Config = w.old, w.new, w.recs, w.cfg
	if w.in.Outside == nil {
		w.in.Outside = func(string) (string, bool) { return "", false }
	}
	p, err := Decide(&w.in)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func file(rel string) string { return root + "/" + rel }

func open(rel, sha string) record.File {
	return record.File{Op: record.Open, Path: file(rel), Real: file(rel), SHA256: sha}
}

func (w *world) replace(s objects.Symbol) {
	w.new.Programs[server].Symbols[s.Key] = []objects.Symbol{s}
}

func (w *world) entry(p string, e snap.Entry) { w.new.Tree[p] = e }

// TestRow has one case per way a change can reach TestA (want is the row that must catch it), and
// one per change that cannot (want is empty).
func TestRow(t *testing.T) {
	judge(t, []rowCase{
		{"nothing changed", "", func(w *world) {}},
		{"function it entered", RowFunc, func(w *world) { w.replace(fn("shop.handle", "2", "shop.prices")) }},
		{"function that was running before", RowFunc, func(w *world) { w.replace(fn("shop.loop", "2")) }},
		{"function of the server start", RowFunc, func(w *world) { w.replace(fn("shop.start", "2")) }},
		{"function it never entered", "", func(w *world) { w.replace(fn("shop.other", "2", "shop.unused")) }},
		{"entered function is gone", RowFunc, func(w *world) { delete(w.new.Programs[server].Symbols, "shop.handle") }},
		{"function it entered under the name in the symbol table", RowFunc, func(w *world) {
			w.procs()[0].Hit = append(w.procs()[0].Hit, "shop.never.abi0")
			w.replace(fn("shop.never", "2"))
		}},
		{"frame data of an entered function", RowFunc, func(w *world) {
			s := fn("shop.handle", "1", "shop.prices")
			s.Frame = hash("other")
			w.replace(s)
		}},
		{"line of an entered function, not looked up", "", func(w *world) {
			s := fn("shop.handle", "1", "shop.prices")
			s.Line, s.LineNV = hash("other"), hash("other")
			w.replace(s)
		}},
		{"line that was looked up", RowLine, func(w *world) {
			for _, p := range w.procs() {
				p.Lines = []string{"shop.handle"}
			}
			s := fn("shop.handle", "1", "shop.prices")
			s.Line, s.LineNV = hash("other"), hash("other")
			w.replace(s)
		}},
		{"data two steps away", RowData, func(w *world) { w.replace(data("shop.names", "coffee")) }},
		{"data nobody here reaches", "", func(w *world) { w.replace(data("shop.unused", "1")) }},
		{"start-up list", RowInit, func(w *world) {
			s := data("shop..inittask", "init.0 init.1")
			s.Kind = objects.InitTask
			w.replace(s)
		}},
		{"start-up order", RowInit, func(w *world) { w.new.Programs[server].InitOrder = []string{"shop", "runtime"} }},
		{"list of tests", "", func(w *world) {
			s := data("main.tests", "TestA TestB")
			s.Kind = objects.TestList
			w.replace(s)
		}},
		{"unknown bytes", RowUnknown, func(w *world) { w.new.Programs[server].Unexplained["shop/c"] = hash("d") }},
		{"modules, not looked at", "", func(w *world) { w.new.Programs[server].Modules = []string{"lib v2"} }},
		{"modules, looked at", RowBuildInfo, func(w *world) {
			for _, p := range w.procs() {
				p.Hit = append(p.Hit, "shop.about")
			}
			w.new.Programs[server].Modules = []string{"lib v2"}
		}},
		{"-X value, looked at", RowData, func(w *world) {
			for _, p := range w.procs() {
				p.Hit = append(p.Hit, "shop.about")
			}
			w.new.Programs[server].LinkVars = map[string]string{"shop.version": "2"}
		}},
		{"recording of another build", RowUnknown, func(w *world) { w.old.Programs[server].SHA256 = "build 0" }},
		{"the program differs, and we found no difference", RowUnknown, func(w *world) { w.new.Programs[server].Body = "body 3" }},
		{"the program differs in its build id only", "", func(w *world) { w.new.Programs[server].SHA256 = "build 3" }},
		{"nobody hashed the programs", RowUnknown, func(w *world) { w.old.Programs[server].Body, w.new.Programs[server].Body = "", "" }},
		{"function that cannot be watched", RowFunc, func(w *world) { w.replace(fn("shop.tiny", "2")) }},
		{"recorded function that no snapshot knows", RowUnknown, func(w *world) { w.procs()[0].Hit = append(w.procs()[0].Hit, "shop.ghost") }},
		{"file it opened", RowFile, func(w *world) {
			w.reads(open("data/a.txt", "a"))
			w.entry("data/a.txt", snap.Entry{Type: "file", Size: 1, Hash: "A"})
		}},
		{"file it only asked the size of, same size, and another test reads it", "", func(w *world) {
			w.reads(record.File{Op: record.Stat, Path: file("data/a.txt"), Real: file("data/a.txt")})
			for _, i := range []int{1, 3} {
				other := *w.recs[i]
				other.Name, other.Seq = "TestB", 2
				other.Procs = []record.Proc{{ID: 9, Exe: "/bin/cat", Born: 2, Files: []record.File{{Op: record.Open, Path: file("data/a.txt"), Real: file("data/a.txt"), SHA256: "a"}}}}
				w.recs = append(w.recs, &other)
			}
			w.entry("data/a.txt", snap.Entry{Type: "file", Size: 1, Hash: "A"})
		}},
		{"executable bit of a file it asked about", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Stat, Path: file("data/a.txt"), Real: file("data/a.txt")})
			w.entry("data/a.txt", snap.Entry{Type: "file", Size: 1, Hash: "a", Exec: true})
		}},
		{"new file in a folder it listed", RowFolder, func(w *world) {
			w.reads(record.File{Op: record.List, Path: file("data"), Real: file("data")})
			w.entry("data", snap.Entry{Type: "dir", Names: []string{"a.txt", "b.txt", "c.txt"}})
			w.entry("data/c.txt", snap.Entry{Type: "file", Hash: "c"})
		}},
		{"new file that nobody asked for", RowUnread, func(w *world) {
			w.reads(open("data/a.txt", "a"))
			w.entry("data", snap.Entry{Type: "dir", Names: []string{"a.txt", "b.txt", "c.txt"}})
			w.entry("data/c.txt", snap.Entry{Type: "file", Hash: "c"})
		}},
		{"a missing file appears", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("data/c.txt"), Real: file("data/c.txt"), Missing: true})
			w.entry("data/c.txt", snap.Entry{Type: "file", Hash: "c"})
		}},
		{"file behind a link the test made", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/tmp/t1/x", Real: file("data/b.txt"), SHA256: "b", Links: []record.Link{{Path: "/tmp/t1/x", Target: file("data/b.txt")}}, Made: true})
			w.entry("data/b.txt", snap.Entry{Type: "file", Size: 1, Hash: "B"})
		}},
		{"link in the tree points elsewhere", RowLink, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("link"), Real: file("data/a.txt"), SHA256: "a", Links: []record.Link{{Path: file("link"), Target: "data/a.txt"}}})
			w.entry("link", snap.Entry{Type: "link", Target: "data/b.txt"})
		}},
		{"file made during the run", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/tmp/t1/out", Real: "/tmp/t1/out", SHA256: "z", Made: true})
		}},
		{"tracked file the run wrote over", RowFile, func(w *world) {
			f := open("data/a.txt", "zz")
			f.Made = true
			w.reads(f)
			w.entry("data/a.txt", snap.Entry{Type: "file", Size: 1, Hash: "A"})
		}},
		{"file in the tree that git does not know", RowUnknown, func(w *world) { w.reads(open("dist/tool", "t")) }},
		{"link in the tree to a file that git does not know", RowUnknown, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("link"), Real: file("dist/tool"), SHA256: "t", Links: []record.Link{{Path: file("link"), Target: "dist/tool"}}})
		}},
		{"link that git does not know, to a file that it knows", RowUnknown, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("l2"), Real: file("data/a.txt"), SHA256: "a", Links: []record.Link{{Path: file("l2"), Target: "data/a.txt"}}})
		}},
		{"link that git does not know, to a file that the run made", RowUnknown, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("l2"), Real: "/tmp/made", Made: true, Links: []record.Link{{Path: file("l2"), Target: "/tmp/made"}}})
		}},
		{"link that the run made, to a file that it made", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("l2"), Real: "/tmp/made", Made: true, Links: []record.Link{{Path: file("l2"), Target: "/tmp/made", Made: true}}})
		}},
		{"file through a link in the tree, nothing changed", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("link"), Real: file("data/a.txt"), SHA256: "a", Links: []record.Link{{Path: file("link"), Target: "data/a.txt"}}})
		}},
		{"link in the tree to a file outside that is different now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("link"), Real: "/etc/shop.conf", SHA256: "one", Links: []record.Link{{Path: file("link"), Target: "/etc/shop.conf"}}})
			w.in.Outside = func(string) (string, bool) { return "two", true }
		}},
		{"link in the tree to a file outside, the same now", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("link"), Real: "/etc/shop.conf", SHA256: "one", Links: []record.Link{{Path: file("link"), Target: "/etc/shop.conf"}}})
			w.in.Outside = func(p string) (string, bool) { return "one", p == "/etc/shop.conf" }
		}},
		{"file whose real place nobody could tell", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("data/a.txt"), SHA256: "a"})
		}},
		{"missing file outside the tree is a folder now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/none", Real: "/etc/none", Missing: true})
			w.in.Outside = func(string) (string, bool) { return "", true }
		}},
		{"folder outside the tree that was opened is gone", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/certs", Real: "/etc/certs"})
		}},
		{"link outside the tree leads to another file now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/current/conf", Real: "/etc/v1/conf", SHA256: "one", Links: []record.Link{{Path: "/etc/current", Target: "v1"}}})
			w.in.Outside = func(p string) (string, bool) {
				if p == "/etc/current/conf" {
					return "two", true
				}
				return "one", true
			}
		}},
		{"content that is not the old version's", RowUnknown, func(w *world) { w.reads(open("data/a.txt", "edited")) }},
		{"file that git ignores was missing and is there now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("data/z.tmp"), Real: file("data/z.tmp"), Missing: true})
			for _, v := range []*snap.Snapshot{w.old, w.new} {
				v.Tree["data"] = snap.Entry{Type: "dir", Names: []string{"a.txt", "b.txt", "z.tmp"}}
			}
		}},
		{"folder that git ignores was missing and is there now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Stat, Path: file("dist/x/y"), Real: file("dist/x/y"), Missing: true})
			for _, v := range []*snap.Snapshot{w.old, w.new} {
				v.Tree["."] = snap.Entry{Type: "dir", Names: []string{"data", "dist"}}
			}
		}},
		{"file that was missing when recorded is in both versions", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("data/a.txt"), Real: file("data/a.txt"), Missing: true})
		}},
		{"file below a file is still missing", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("data/a.txt/x"), Real: file("data/a.txt/x"), Missing: true})
		}},
		{"file below what is a link now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("link/x"), Real: file("link/x"), Missing: true})
		}},
		{"missing file, and the tree has no top folder", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("x"), Real: file("x"), Missing: true})
			delete(w.old.Tree, ".")
			delete(w.new.Tree, ".")
		}},
		{"file outside the tree that is different now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/shop.conf", Real: "/etc/shop.conf", SHA256: "one"})
			w.in.Outside = func(string) (string, bool) { return "two", true }
		}},
		{"file outside the tree, the same now", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/shop.conf", Real: "/etc/shop.conf", SHA256: "one"})
			w.in.Outside = func(string) (string, bool) { return "one", true }
		}},
		{"its own program read as a file", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/bin/server", Real: "/bin/server"})
			w.replace(fn("shop.never", "2"))
		}},
		{"variable it asked for", RowEnv, func(w *world) {
			w.asks("SHOP_MODE")
			w.new.Env["SHOP_MODE"] = "z"
		}},
		{"variable it asked for, with a value a script had changed", RowEnv, func(w *world) {
			for _, p := range w.procs() {
				p.Env = []record.EnvRead{{Name: "SHOP_MODE", Value: "x-from-script"}}
			}
			w.new.Env["SHOP_MODE"] = "z"
		}},
		{"variable that was empty and is now gone", RowEnv, func(w *world) {
			w.asks("EMPTY")
			w.recs[1].Env["EMPTY"], w.recs[3].Env["EMPTY"] = "", ""
		}},
		{"variable that one recording began with another value of", RowEnv, func(w *world) {
			w.asks("SHOP_MODE")
			w.recs[3].Env["SHOP_MODE"] = "q"
		}},
		{"variable it asked for stays, another one changes", "", func(w *world) {
			w.asks("SHOP_MODE", "NOT_SET")
			w.new.Env["OTHER"] = "z"
		}},
		{"variable it did not ask for", "", func(w *world) { w.new.Env["SHOP_MODE"] = "z" }},
		{"new variable for someone who reads them all", RowEnv, func(w *world) {
			w.asks("*")
			w.new.Env["NEW"] = "1"
		}},
		{"variable that is gone, for someone who reads them all", RowEnv, func(w *world) {
			w.asks("*")
			delete(w.new.Env, "OTHER")
		}},
		{"nothing changed for someone who reads them all", "", func(w *world) { w.asks("*") }},
		{"someone reads them all, and the snapshot does not have them all", RowEnv, func(w *world) {
			w.asks("*")
			w.new.EnvWhole = false
		}},
		{"variable that the snapshot says nothing about", RowEnv, func(w *world) {
			w.asks("NOT_SET")
			w.new.EnvWhole = false
		}},
		{"variable that the snapshot has, though not all of them", "", func(w *world) {
			w.asks("SHOP_MODE")
			w.new.EnvWhole = false
		}},
		{"a program we do not look inside may read every variable", RowEnv, func(w *world) {
			w.recs[1].Procs = append(w.recs[1].Procs, record.Proc{ID: 9, Exe: "/bin/sh", Born: 1})
			w.new.Env["OTHER"] = "z"
		}},
		{"build flags", RowBuild, func(w *world) { w.new.Build["flags"] = "-trimpath -race" }},
		{"another version of reach", RowBuild, func(w *world) { w.new.Tool = "tool2" }},
		{"input of the build", RowBuild, func(w *world) { w.entry("Makefile", snap.Entry{Type: "file", Hash: "m"}) }},
		{"file nobody read", RowUnread, func(w *world) { w.entry("notes.txt", snap.Entry{Type: "file", Size: 9, Hash: "n2"}) }},
		{"harmless file", "", func(w *world) { w.entry("docs/new.md", snap.Entry{Type: "file", Size: 9, Hash: "n2"}) }},
		{"test file that is not compiled", "", func(w *world) { w.entry("pkg/x_test.go", snap.Entry{Type: "file", Size: 9, Hash: "n2"}) }},
		{"type looked up by name comes", RowData, func(w *world) {
			for _, p := range w.procs() {
				p.Types = []string{"struct { A int }"}
			}
			s := data("type:struct { A int }", "t")
			s.Kind = objects.Type
			w.replace(s)
		}},
		{"type comes, and the list of all types was read", RowData, func(w *world) {
			w.procs()[1].Types = []string{"*"}
			s := data("type:[]shop.Tea", "t")
			s.Kind, s.Str = objects.Type, "[]shop.Tea"
			w.replace(s)
		}},
		{"type nobody looked up comes", "", func(w *world) {
			s := data("type:struct { A int }", "t")
			s.Kind = objects.Type
			w.replace(s)
		}},
		{"server nobody recorded, another one is declared", RowServer, func(w *world) {
			w.procs()[1].Conns = []record.Conn{{Addr: "10.0.0.9:443"}}
			w.cfg.Servers = []Server{{Addr: "10.0.0.1:6443", Key: "k8s", Why: "pinned", Files: []string{}}}
		}},
		{"server that is declared without its version in the snapshot", RowServer, func(w *world) {
			w.procs()[1].Conns = []record.Conn{{Addr: "10.0.0.9:443"}}
			w.cfg.Servers = []Server{{Addr: "10.0.0.9:443", Key: "not there", Why: "pinned", Files: []string{}}}
		}},
		{"server nobody recorded", RowServer, func(w *world) { w.procs()[1].Conns = []record.Conn{{Addr: "10.0.0.9:443"}} }},
		{"nobody listened", "", func(w *world) { w.procs()[1].Conns = []record.Conn{{Addr: "127.0.0.1:81", Nobody: true}} }},
		{"declared server", "", func(w *world) {
			w.procs()[1].Conns = []record.Conn{{Addr: "10.0.0.9:443"}}
			w.cfg.Servers = []Server{{"10.0.0.9:443", "k8s", "the test cluster, version in the build description", []string{"cluster.yaml"}}}
		}},
		{"file that only an outside server reads", RowBuild, func(w *world) {
			w.cfg.Servers = []Server{{"10.0.0.9:443", "k8s", "the test cluster", []string{"cluster.yaml"}}}
			w.entry("cluster.yaml", snap.Entry{Type: "file", Hash: "c"})
		}},
		{"tool that ran in the set-up only", RowFunc, func(w *world) {
			for _, i := range []int{0, 2} {
				w.recs[i].Procs = append(w.recs[i].Procs, record.Proc{ID: 5, Program: "s", Ended: true, Hit: []string{"shop.never"}})
			}
			w.replace(fn("shop.never", "2"))
		}},
		{"record of a server's start is missing", RowUnknown, func(w *world) { w.recs = append(w.recs[1:2], w.recs[2:]...) }},
		{"program without a name", RowUnknown, func(w *world) {
			w.recs[1].Programs = map[string]record.Program{"s": w.recs[1].Programs["s"], "x": {Path: "/bin/x"}}
			w.recs[1].Procs = append(w.recs[1].Procs, record.Proc{ID: 9, Program: "x", Born: 1})
		}},
		{"program that only one version has", RowBuild, func(w *world) { w.new.Programs["shop/cmd/new"] = program() }},
		{"program that no version has", RowUnknown, func(w *world) { delete(w.old.Programs, server); delete(w.new.Programs, server) }},
		{"GODEBUG", RowBuild, func(w *world) { w.new.Programs[server].GoDebug = "x=1" }},
		{"Go version of one program", RowBuild, func(w *world) { w.new.Programs[server].GoVersion = "go1.27.6" }},
		{"changed function that an entered one may jump into", RowData, func(w *world) {
			for _, v := range []*snap.Snapshot{w.old, w.new} {
				v.Programs[server].Symbols["shop.handle"] = []objects.Symbol{fn("shop.handle", "1", "shop.other")}
			}
			w.replace(fn("shop.other", "2", "shop.unused"))
		}},
		{"changed data behind a function that cannot be watched", RowData, func(w *world) {
			for _, v := range []*snap.Snapshot{w.old, w.new} {
				v.Programs[server].Symbols["shop.tiny"] = []objects.Symbol{fn("shop.tiny", "1", "shop.unused")}
			}
			w.replace(data("shop.unused", "1"))
		}},
		{"type that an entered function uses", RowData, func(w *world) {
			s := data("shop.prices", "11", "shop.names")
			s.Kind = objects.Type
			w.replace(s)
		}},
		{"symbol of a new kind", RowUnknown, func(w *world) {
			s := data("shop.unused", "1")
			s.Kind = 99
			w.replace(s)
		}},
		{"-X value of a variable we cannot find", RowBuildInfo, func(w *world) { w.new.Programs[server].LinkVars["shop.typo"] = "2" }},
		{"-X value nobody looked at", "", func(w *world) { w.new.Programs[server].LinkVars["shop.version"] = "2" }},
		{"-X value, in a program that was read as a file", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/bin/server", Real: "/bin/server"})
			w.new.Programs[server].LinkVars["shop.version"] = "2"
		}},
		{"modules, in a program that was read as a file", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/bin/server", Real: "/bin/server"})
			w.new.Programs[server].Modules = []string{"lib v2"}
		}},
		{"its own program read as a file, nothing changed", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/bin/server", Real: "/bin/server"})
		}},
		{"its own program only started and looked at", "", func(w *world) {
			w.reads(record.File{Op: record.Exec, Path: "/bin/server", Real: "/bin/server"})
			w.reads(record.File{Op: record.Stat, Path: "/bin/server", Real: "/bin/server"})
			w.replace(fn("shop.never", "2"))
		}},
		{"file it opened stays the same", "", func(w *world) {
			w.reads(open("data/a.txt", "a"))
			w.entry("docs/new.md", snap.Entry{Type: "file", Size: 9, Hash: "n2"})
		}},
		{"empty folder it asked about becomes an empty file", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Stat, Path: file("e"), Real: file("e")})
			w.old.Tree["e"] = snap.Entry{Type: "dir"}
			w.entry("e", snap.Entry{Type: "file"})
		}},
		{"executable bit of a file nobody read", RowUnread, func(w *world) {
			w.entry("untouched.json", snap.Entry{Type: "file", Size: 9, Hash: "json", Exec: true})
		}},
		{"new folder with nothing that counts", "", func(w *world) {
			w.entry("pkg", snap.Entry{Type: "dir", Names: []string{"x_test.go"}})
			w.entry("pkg/x_test.go", snap.Entry{Type: "file", Size: 9, Hash: "n2"})
		}},
		{"missing file in the tree is still missing", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: file("data/c.txt"), Real: file("data/c.txt"), Missing: true})
		}},
		{"missing file outside the tree is still missing", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/none", Real: "/etc/none", Missing: true})
		}},
		{"missing file outside the tree is there now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/none", Real: "/etc/none", Missing: true})
			w.in.Outside = func(string) (string, bool) { return "one", true }
		}},
		{"folder outside the tree was looked at: we cannot tell what was seen", RowUnknown, func(w *world) {
			w.reads(record.File{Op: record.Stat, Path: "/src", Real: "/src"})
			w.in.Outside = func(string) (string, bool) { return "", true }
		}},
		{"folder outside the tree was listed", RowUnknown, func(w *world) {
			w.reads(record.File{Op: record.List, Path: "/etc/certs", Real: "/etc/certs"})
			w.in.Outside = func(string) (string, bool) { return "", true }
		}},
		{"link outside the tree was read", RowUnknown, func(w *world) {
			w.reads(record.File{Op: record.Readlink, Path: "/etc/l", Real: "/etc/l"})
			w.in.Outside = func(string) (string, bool) { return "one", true }
		}},
		{"outside program that was started is different now", RowFile, func(w *world) {
			w.reads(record.File{Op: record.Exec, Path: "/bin/git", Real: "/bin/git", SHA256: "one"})
			w.in.Outside = func(string) (string, bool) { return "two", true }
		}},
		{"outside files are fixed by the image", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/etc/shop.conf", Real: "/etc/shop.conf", SHA256: "one"})
			w.cfg.Outside = "the image is part of the build description"
		}},
		{"file that a recorded process made", "", func(w *world) {
			w.reads(record.File{Op: record.Open, Path: "/tmp/made", Real: "/tmp/made", SHA256: "one", Made: true})
		}},
		{"changed type that was looked up by name", RowData, func(w *world) {
			for _, p := range w.procs() {
				p.Types = []string{"[]shop.Tea"}
			}
			for i, v := range []*snap.Snapshot{w.old, w.new} {
				s := data("type:[]shop.Tea", []string{"t1", "t2"}[i])
				s.Kind, s.Str = objects.Type, "[]shop.Tea"
				v.Programs[server].Symbols[s.Key] = []objects.Symbol{s}
			}
		}},
		{"type that is gone and was looked up by name", RowData, func(w *world) {
			for _, p := range w.procs() {
				p.Types = []string{"[]shop.Tea"}
			}
			s := data("type:[]shop.Tea", "t")
			s.Kind, s.Str = objects.Type, "[]shop.Tea"
			w.old.Programs[server].Symbols[s.Key] = []objects.Symbol{s}
		}},
		{"other type than the one that was looked up by name", "", func(w *world) {
			for _, p := range w.procs() {
				p.Types = []string{"[]shop.Tea"}
			}
			s := data("type:[]shop.Milk", "t")
			s.Kind, s.Str = objects.Type, "[]shop.Milk"
			w.replace(s)
		}},
		{"warning in one recording", RowWarning, func(w *world) { w.recs[3].Warnings = []string{"lost a process"} }},
		{"warning in the set-up", RowWarning, func(w *world) { w.recs[2].Warnings = []string{"lost a process"} }},
		{"failed when recorded", RowLastResult, func(w *world) { w.recs[1].Status = record.Fail }},
		{"recorded once", RowNew, func(w *world) { w.recs = w.recs[:2] }},
	})
}

// rowCase is one change and the row that must make TestA run, or "" if it must be skipped.
type rowCase struct {
	name string
	want Row
	edit func(w *world)
}

func judge(t *testing.T, cases []rowCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			c.edit(w)
			got := w.decide(t).Tests[0]
			if c.want == "" {
				if got.Run {
					t.Fatalf("runs because of %v, want a skip", got.Reasons)
				}
				return
			}
			if !got.Run {
				t.Fatalf("skipped, want it to run because of %q", c.want)
			}
			for _, r := range got.Reasons {
				if r.Row == c.want {
					return
				}
			}
			t.Fatalf("runs because of %v, want row %q", got.Reasons, c.want)
		})
	}
}

func TestNewTestRuns(t *testing.T) {
	w := newWorld()
	w.in.Tests = []string{"TestA", "TestB"}
	p := w.decide(t)
	if len(p.Tests) != 2 || p.Tests[0].Test != "TestA" || p.Tests[0].Run || p.Tests[1].Test != "TestB" || !p.Tests[1].Run {
		t.Fatalf("got %+v, want TestA skipped and TestB run", p.Tests)
	}
}

// The plan must be readable by a person: sorted, without repeats, with a word on every difference.
func TestPlanIsCompleteAndSorted(t *testing.T) {
	w := newWorld()
	w.in.Tests = []string{"TestZ", "TestA", "TestB"}
	w.new.Build["flags"], w.new.Tool = "-race", "tool2"
	w.replace(fn("shop.start", "2"))
	w.replace(fn("shop.handle", "2", "shop.prices"))
	w.entry("docs/new.md", snap.Entry{Type: "file"})
	w.entry("pkg/x_test.go", snap.Entry{Type: "file"})
	w.entry("server.go", snap.Entry{Type: "file", Size: 9, Hash: "go2"})
	p := w.decide(t)
	names := ""
	for _, d := range p.Tests {
		names += d.Test + " "
	}
	if names != "TestA TestB TestZ " {
		t.Errorf("tests are in the order %s", names)
	}
	want := []Reason{{RowBuild, "flags: \"-trimpath\" became \"-race\""}, {RowBuild, "the snapshots were made by different versions of reach or with different settings"}, {RowFunc, "shop.handle"}, {RowFunc, "shop.start"}}
	if !slices.Equal(p.Tests[0].Reasons, want) {
		t.Errorf("reasons are %q\nwant %q", p.Tests[0].Reasons, want)
	}
	if len(p.Everything) != 2 {
		t.Errorf("everything runs because of %q, want two reasons", p.Everything)
	}
	accounted := map[string]int{}
	for _, d := range p.Accounted {
		accounted[string(d.Row)+" "+d.What] = d.Tests
		if d.Tests == 0 && d.Why == "" {
			t.Errorf("no word on why %s %s reaches no test", d.Row, d.What)
		}
	}
	if accounted["function shop.start"] != 1 {
		t.Errorf("accounted for: %v, want shop.start to reach one test", accounted)
	}
	for _, want := range []string{"unread-file docs/new.md", "unread-file pkg/x_test.go", "function server.go"} {
		if _, ok := accounted[want]; !ok {
			t.Errorf("accounted for: %v, %s is missing", accounted, want)
		}
	}
	if !slices.IsSortedFunc(p.Accounted, func(a, b Difference) int { return strings.Compare(string(a.Row)+a.What, string(b.Row)+b.What) }) {
		t.Errorf("accounted for, not in order: %+v", p.Accounted)
	}
}

// Libraries ask for the module list while they start. The rule must name who asked, so that one of
// them can be excused, and must not go quiet when it cannot name anyone.
func TestWhoAskedForTheModuleList(t *testing.T) {
	asks := fn("shop.asks", "1")
	asks.Calls = []string{readBuildInfo}
	info := fn(readBuildInfo, "1")
	info.Calls = []string{modinfo}
	table := data("shop.table", "1")
	table.Calls = []string{readBuildInfo}
	for _, c := range []struct {
		name    string
		symbols []objects.Symbol
		hit     []string
		want    []Reason
	}{
		{"named", nil, []string{"shop.asks", readBuildInfo, modinfo}, []Reason{{RowBuildInfo, "shop.asks"}}},
		{"asked, but by nobody we know", nil, []string{readBuildInfo, modinfo}, []Reason{{RowBuildInfo, "someone we cannot name"}}},
		{"only the inner one was seen", nil, []string{modinfo}, []Reason{{RowBuildInfo, "someone we cannot name"}}},
		{"the caller ran, but did not ask", nil, []string{"shop.asks"}, nil},
		{"a pointer in a table that nobody owns", []objects.Symbol{table}, nil, []Reason{{RowBuildInfo, "someone we cannot name asks for the module list of " + server}}},
	} {
		w := newWorld()
		for _, v := range []*snap.Snapshot{w.old, w.new} {
			for _, s := range append(c.symbols, asks, info, fn(modinfo, "1", "runtime.modinfo")) {
				v.Programs[server].Symbols[s.Key] = []objects.Symbol{s}
			}
		}
		for _, p := range w.procs() {
			p.Hit = append(p.Hit, c.hit...)
		}
		w.new.Programs[server].Modules = []string{"lib v2"}
		if got := w.decide(t).Tests[0].Reasons; !slices.Equal(got, c.want) {
			t.Errorf("%s: reasons are %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTimeIsTheMeanOfTheRecordings(t *testing.T) {
	w := newWorld()
	w.recs[1].Millis, w.recs[3].Millis = 100, 300
	if got := w.decide(t).Tests[0].Millis; got != 200 {
		t.Errorf("TestA takes %d ms, want 200", got)
	}
}

func TestTwoRecordsWithOneNumber(t *testing.T) {
	w := newWorld()
	w.recs = append(w.recs, w.recs[1])
	w.in.Old, w.in.New, w.in.Records, w.in.Config = w.old, w.new, w.recs, w.cfg
	if _, err := Decide(&w.in); err == nil {
		t.Error("one record given twice was accepted")
	}
}

// A server started in the middle of the run counts its start for later tests too.
func TestStartOfALaterServerCounts(t *testing.T) {
	w := newWorld()
	for _, i := range []int{1, 3} {
		progs := w.recs[i].Programs
		w.recs[i].Procs = append(w.recs[i].Procs, record.Proc{ID: 7, Program: "s", Exe: "/bin/server", Born: 1, Hit: []string{"shop.never"}})
		later := &record.Record{Version: 1, Name: "TestB", Seq: 2, Run: w.recs[i].Run, Status: record.Pass, Programs: progs,
			Procs: []record.Proc{{ID: 7, Program: "s", Exe: "/bin/server", Born: 1, Hit: []string{"shop.other"}}}}
		w.recs = append(w.recs, later)
	}
	w.replace(fn("shop.never", "2"))
	p := w.decide(t)
	if !p.Tests[1].Run {
		t.Fatal("TestB used a server whose start code changed, and was skipped")
	}
	w.new = version()
	w.recs[1].Warnings = []string{"lost a process"}
	if !w.decide(t).Tests[1].Run {
		t.Fatal("the record in which the server of TestB started has a warning, and TestB was skipped")
	}
}

func TestCarryCountsEarlierWork(t *testing.T) {
	for _, carry := range []bool{false, true} {
		w := newWorld()
		w.in.Carry = carry
		for _, i := range []int{1, 3} {
			later := *w.recs[i]
			later.Name, later.Seq = "TestB", 2
			later.Procs = []record.Proc{{ID: 1, Program: "s", Exe: "/bin/server", Born: 0, Hit: []string{"shop.other"}}}
			w.recs = append(w.recs, &later)
		}
		w.replace(fn("shop.handle", "2", "shop.prices")) // only TestA enters it
		if got := w.decide(t).Tests[1].Run; got != carry {
			t.Errorf("carry %v: TestB runs = %v", carry, got)
		}
	}
}

func TestExceptionsAndSwitchedOffRows(t *testing.T) {
	w := newWorld()
	w.cfg.Ignore = []Exception{{Row: RowFunc, What: "shop.handle", Why: "test"}}
	w.replace(fn("shop.handle", "2", "shop.prices"))
	if w.decide(t).Tests[0].Run {
		t.Error("the exception was not used")
	}
	w.cfg.Ignore = nil
	w.in.Without = RowFunc
	if w.decide(t).Tests[0].Run {
		t.Error("the row was not switched off")
	}
	w.in.Without = RowBuild
	w.new.Tool = "tool2"
	p := w.decide(t)
	if len(p.Everything) != 0 || !slices.Equal(p.Tests[0].Reasons, []Reason{{RowFunc, "shop.handle"}}) {
		t.Errorf("without the build row: everything %q, TestA %q", p.Everything, p.Tests[0].Reasons)
	}
}

// The list of changed data behind a function is cut short. What the user excused must not fill it
// up and push out what counts.
func TestExcusedDataHidesNothingElse(t *testing.T) {
	w := newWorld()
	w.cfg.Ignore = []Exception{{Row: RowData, What: "junk.*", Why: "test"}}
	refs := []string{"shop.zz"}
	for i := range 9 {
		name := fmt.Sprintf("junk.%d", i)
		refs = append(refs, name)
		w.old.Programs[server].Symbols[name] = []objects.Symbol{data(name, "1")}
		w.replace(data(name, "2"))
	}
	for _, v := range []*snap.Snapshot{w.old, w.new} {
		v.Programs[server].Symbols["shop.handle"] = []objects.Symbol{fn("shop.handle", "1", refs...)}
	}
	if d := w.decide(t).Tests[0]; d.Run {
		t.Fatalf("runs because of %q, all of it excused", d.Reasons)
	}
	w.old.Programs[server].Symbols["shop.zz"] = []objects.Symbol{data("shop.zz", "1")}
	w.replace(data("shop.zz", "2"))
	if d := w.decide(t).Tests[0]; !slices.Equal(d.Reasons, []Reason{{RowData, "shop.zz"}}) {
		t.Errorf("reasons are %q, want the one that is not excused", d.Reasons)
	}
}

// Two changed types may be printed alike, or not be printable at all. Excusing one says nothing
// about the other.
func TestExcusedTypeHidesNothingElse(t *testing.T) {
	for _, printed := range []string{"[]shop.Tea", ""} {
		w := newWorld()
		w.cfg.Ignore = []Exception{{Row: RowData, What: "type:b, looked up by name", Why: "test"}, {Row: RowData, What: "type:b, perhaps looked up by name", Why: "test"}}
		for _, p := range w.procs() {
			p.Types = []string{"[]shop.Tea"}
		}
		for _, name := range []string{"type:a", "type:b"} {
			s := data(name, "1")
			s.Kind, s.Str = objects.Type, printed
			w.replace(s)
		}
		if got := w.decide(t).Tests[0]; len(got.Reasons) != 1 || !strings.HasPrefix(got.Reasons[0].What, "type:a") {
			t.Errorf("printed %q: reasons are %q, want type:a", printed, got.Reasons)
		}
	}
}

// The names inside a type are pieces of their own. Nobody can look one up as a type, and the
// type they belong to has changed too.
func TestNamePieceIsNotLookedUp(t *testing.T) {
	w := newWorld()
	for _, p := range w.procs() {
		p.Types = []string{"[]shop.Tea"}
	}
	for _, name := range []string{"type:.namedata.Price-", "type:.importpath.shop."} {
		s := data(name, "1")
		s.Kind = objects.Type
		w.replace(s)
	}
	if got := w.decide(t).Tests[0]; got.Run {
		t.Errorf("runs because of %q", got.Reasons)
	}
}

// An exception is for one row and one name. Anything wider would hide a real reason.
func TestExceptionHidesNothingElse(t *testing.T) {
	for _, e := range []Exception{{Row: RowLine, What: "shop.handle", Why: "other row"}, {Row: RowFunc, What: "shop.start", Why: "other name"}} {
		w := newWorld()
		w.cfg.Ignore = []Exception{e}
		w.replace(fn("shop.handle", "2", "shop.prices"))
		if !w.decide(t).Tests[0].Run {
			t.Errorf("the exception for %s %s (%s) also hid the changed function shop.handle", e.Row, e.What, e.Why)
		}
	}
}

// A new test is still new when another row is switched off, and only then.
func TestNewTestWithoutARow(t *testing.T) {
	for without, want := range map[Row]bool{RowFunc: true, RowNew: false} {
		w := newWorld()
		w.in.Tests, w.in.Without = []string{"TestA", "TestB"}, without
		if got := w.decide(t).Tests[1].Run; got != want {
			t.Errorf("without %q: the new test runs = %v, want %v", without, got, want)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		{"docs/**", "docs/a/b.md", true}, {"docs/**", "docs", true}, {"docs/**", "docs2/a", false}, {"docs/**", "x/docs/a", false},
		{"*.md", "a.md", true}, {"*.md", "x/a.md", false},
		{"**/*.md", "a.md", true}, {"**/*.md", "x/y/a.md", true}, {"**/*.md", "x/a.md/b", false}, {"**/*.md", "x/a.mdx", false},
		{"Makefile", "Makefile", true}, {"Makefile", "x/Makefile", false}, {"[", "[", false},
	} {
		if got := match(c.pattern, c.path); got != c.want {
			t.Errorf("match(%q, %q) = %v", c.pattern, c.path, got)
		}
	}
}

func TestSettingsMustBeComplete(t *testing.T) {
	for _, s := range []string{`{}`, `{"BuildInputs":["**/["],"MinRecordings":1}`, `{"BuildInputs":[],"MinRecordings":0}`, `{"BuildInputs":["["],"MinRecordings":1}`, `{"BuildInputs":[],"MinRecordings":1,"Harmless":[{"Path":"docs/**"}]}`, `{"BuildInputs":[],"MinRecordings":1,"Typo":true}`,
		`{"BuildInputs":[],"MinRecordings":1,"Servers":[{"Addr": "", "Key": "k", "Why": "w", "Files": []}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Servers":[{"Addr": "a", "Key": "", "Why": "w", "Files": []}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Servers":[{"Addr": "a", "Key": "k", "Why": "", "Files": []}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Servers":[{"Addr": "a", "Key": "k", "Why": "w"}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Servers":[{"Addr": "a", "Key": "k", "Why": "w", "Files": ["["]}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Ignore":[{"Row": "", "What": "x", "Why": "w"}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Ignore":[{"Row": "line", "What": "", "Why": "w"}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Ignore":[{"Row": "line", "What": "x", "Why": ""}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Harmless":[{"Path": "", "Why": "w"}]}`,
		`{"BuildInputs":[],"MinRecordings":1,"Harmless":[{"Path": "x", "Why": ""}]}`} {
		if _, err := ReadConfig(strings.NewReader(s)); err == nil {
			t.Errorf("settings %s were accepted", s)
		}
	}
	for _, s := range []string{`{"BuildInputs":[],"MinRecordings":1}`,
		`{"BuildInputs":[],"MinRecordings":1,"Servers":[{"Addr": "a", "Key": "k", "Why": "w", "Files": ["a/**"]}]}`, `{"BuildInputs":[],"MinRecordings":1,"Ignore":[{"Row": "line", "What": "x", "Why": "w"}]}`, `{"BuildInputs":[],"MinRecordings":1,"Harmless":[{"Path": "x", "Why": "w"}]}`} {
		if _, err := ReadConfig(strings.NewReader(s)); err != nil {
			t.Errorf("settings %s: %v", s, err)
		}
	}
}

func TestSameAnswerEveryTime(t *testing.T) {
	want := ""
	for i := range 20 {
		w := newWorld()
		w.replace(data("shop.names", "coffee"))
		w.replace(fn("shop.start", "2"))
		w.new.Env["A"], w.new.Env["B"] = "1", "2"
		var b strings.Builder
		for _, r := range w.decide(t).Tests[0].Reasons {
			b.WriteString(string(r.Row) + " " + r.What + "\n")
		}
		if i > 0 && b.String() != want {
			t.Fatalf("answer changed from run to run:\n%s\n%s", want, b.String())
		}
		want = b.String()
	}
}
