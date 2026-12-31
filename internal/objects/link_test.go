package objects

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSplitEdge(t *testing.T) {
	const tagged = `type:*struct { In main.item "doc:\"in -> out\"" }`
	for line, want := range map[string][2]string{
		"a -> b":                              {"a", "b"},
		tagged + " -> type:main.item":         {tagged, "type:main.item"},
		"main.f -> " + tagged:                 {"main.f", tagged},
		`main.f -> go:string."\" -> \\"`:      {"main.f", `go:string."\" -> \\"`},
		`x <UsedInIface> -> y <UsedInIface>`:  {"x <UsedInIface>", "y <UsedInIface>"},
		`a -> type:.namedata.In.doc:"a -> b"`: {"a", `type:.namedata.In.doc:"a -> b"`},
	} {
		from, to, err := splitEdge(line)
		if err != nil || from != want[0] || to != want[1] {
			t.Errorf("%s: %q %q %v", line, from, to, err)
		}
	}
	// A tag need not be quoted text: its name is then in the line as it is.
	for _, line := range []string{"no arrow", `a -> type:.namedata.In.in -> out`, `type:.namedata.F.a"b -> c`, `a -> type:.namedata.F.a"b`} {
		if from, to, err := splitEdge(line); err == nil {
			t.Errorf("%s: read as %q %q", line, from, to)
		}
	}
}

func TestParseLinkerLines(t *testing.T) {
	lines := []string{
		"_ -> main.main",
		"go:main.inittasks -> b..inittask",
		"go:runtime.inittasks <UsedInIface> -> a..inittask <UsedInIface><ReflectMethod>",
		"main.main -> go:info.main.main",
		"main.main -> go:cuinfo.main",
	}
	res, p := &linked{keptNames: keptNames{}}, &Program{}
	if err := res.parse(strings.NewReader(strings.Join(lines, "\n")), p); err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(res.keptNames)); !slices.Equal(got, []string{"a..inittask", "b..inittask", "main.main"}) {
		t.Errorf("kept %q", got)
	}
	if !slices.Equal(p.InitOrder, []string{"b..inittask", "a..inittask"}) {
		t.Errorf("order %q", p.InitOrder)
	}
	for _, bad := range []string{"", "_ -> main.main", "go:main.inittasks -> a\nrest of a name"} {
		if err := res.parse(strings.NewReader(bad), &Program{}); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestSplitLinkFlags(t *testing.T) {
	vars, rest := SplitLinkFlags([]string{"-s", "-X", "a.b=1", "--X=c.d=x=y", "-X", "nodot=1", "-X=a.b", "-extldflags", "-X=e.f=1", "word", "-X"})
	if !maps.Equal(vars, map[string]string{"a.b": "1", "c.d": "x=y"}) {
		t.Errorf("-X: %v", vars)
	}
	want := []string{"-s", "-X", "nodot=1", "-X=a.b", "-extldflags", "-X=e.f=1", "word", "-X"}
	if !slices.Equal(rest, want) {
		t.Errorf("rest %q, want %q", rest, want)
	}
}

// Planted mistakes: each of these is a difference the fingerprint of a symbol must show.
func TestWhatAFingerprintHolds(t *testing.T) {
	v, err := versionFor("go1.27.5")
	if err != nil {
		t.Fatal(err)
	}
	const methodOff = 26 // objabi.R_METHODOFF
	fingerprint := func(change func(o *object)) Hash {
		raw := make([]byte, 15)
		raw[4], raw[5] = 4, methodOff
		o := &object{nd: 3, defs: 3,
			syms:   []objSym{{name: "type:p.T", typ: 3, size: 4, align: 4}, {name: "p.T.M", typ: 1, abi: 1}, {name: "p.T.N", typ: 1, abi: 1}},
			data:   [][]byte{{0, 0, 0, 0}, nil, nil},
			relocs: [][]reloc{{{raw: raw, siz: 4, sym: symRef{pkgSelf, 1}}}, nil, nil},
			auxs:   make([][]aux, 3)}
		change(o)
		e := &encoder{o: o, v: v, memo: map[int]*rec{}, depth: map[int]int{}}
		return e.content(0).Sum
	}
	base := fingerprint(func(*object) {})
	for what, change := range map[string]func(o *object){
		"the method a method table points at": func(o *object) { o.relocs[0][0].sym.idx = 2 },
		"alignment":                           func(o *object) { o.syms[0].align = 8 },
		"size":                                func(o *object) { o.syms[0].size = 8 },
		"kind":                                func(o *object) { o.syms[0].typ = 5 },
		"a flag":                              func(o *object) { o.syms[0].flag = 1 },
		"a flag that counts":                  func(o *object) { o.syms[0].flag2 = 1 << 2 },
		"bytes":                               func(o *object) { o.data[0] = []byte{1, 0, 0, 0} },
	} {
		if fingerprint(change) == base {
			t.Errorf("%s does not show", what)
		}
	}
	if fingerprint(func(o *object) { o.syms[0].flag2 = usedInIface | linkname | linknameStd }) != base {
		t.Error("the marks for the linker show")
	}
}

func TestCompareUnresolved(t *testing.T) {
	a, b := program(), program()
	a.Unresolved, b.Unresolved = []string{"x", "y"}, []string{"y", "z"}
	want := []string{"unresolved: x", "unresolved: z"}
	if got := Compare(a, b).Unexplained; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The linker reads directives for C from the text before the object. No symbol covers them.
func TestHeaderLinesOfAnObject(t *testing.T) {
	object := realArchive(t)
	a, err := parseArchive(object)
	if err != nil {
		t.Fatal(err)
	}
	body := a.objects[0].obj.b
	with := func(lines string) []foreign {
		header := "go object linux arm64 go1.27.5 X:x\nbuild id \"a/b\"\nmain\n" + lines + "\n!\n"
		got := &archive{}
		if err := got.add("_go_.o", append([]byte(header), body...)); err != nil {
			t.Fatal(err)
		}
		return got.foreign
	}
	if f := with(""); len(f) != 0 {
		t.Errorf("a plain header: %v", f)
	}
	one, two := with("\n$$  // cgo\n[[\"cgo_export_static\",\"a\"]]\n$$\n"), with("\n$$  // cgo\n[[\"cgo_export_static\",\"b\"]]\n$$\n")
	if len(one) != 1 || len(two) != 1 || one[0].Sum == two[0].Sum {
		t.Errorf("directives do not show: %v and %v", one, two)
	}
}

func TestCacheBelongsToTheProgram(t *testing.T) {
	dir := t.TempDir()
	file, cache := filepath.Join(dir, "p.a"), filepath.Join(dir, "cache")
	if err := os.WriteFile(file, realArchive(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readTable(file, "p", cache); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(b))
	entries, err := os.ReadDir(cache)
	if err != nil || len(entries) != 1 || !strings.Contains(entries[0].Name(), want) {
		t.Errorf("the cache file of another build of reach would be used: %v %v", entries, err)
	}
}

func TestStripped(t *testing.T) {
	for flags, want := range map[string]bool{"": false, "-w": false, "-s": true, "--s": true, "-s=true": true, "-s=false": false, "-s -s=0": false, "-X a.b=-s": false, "-extldflags -s": false, "-extldflags -s -s": true, "s": false} {
		if got := Stripped(strings.Fields(flags)); got != want {
			t.Errorf("Stripped(%q) = %v", flags, got)
		}
	}
}

func TestSplitLinkFlagsValues(t *testing.T) {
	for _, flag := range strings.Fields("B E H I L R T buildid buildmode extar extld extldflags importcfg installsuffix k libgcc linkmode o pluginpath r tmpdir") {
		words := []string{"-" + flag, "-X", "a.b=1"}
		if vars, rest := SplitLinkFlags(words[:2]); len(vars) != 0 || !slices.Equal(rest, words[:2]) {
			t.Errorf("-%s takes the next word: %v %v", flag, vars, rest)
		}
	}
}

func TestStrippedAfterOtherFlags(t *testing.T) {
	for _, words := range [][]string{{"-v", "-s"}, {"-extldflags=a", "-s"}} {
		if !Stripped(words) {
			t.Errorf("%q strips", words)
		}
	}
}

func TestParseLinkerLinesAtTheEdges(t *testing.T) {
	if _, _, err := splitEdge(" -> a -> b"); err == nil {
		t.Error("an arrow at the start was not counted")
	}
	res, p := &linked{keptNames: keptNames{}}, &Program{}
	long := strings.Repeat("x", 1<<17)
	if err := res.parse(strings.NewReader("go:main.inittasks -> a..inittask\n_ -> "+long+"\n"), p); err != nil || !res.keptNames[long] {
		t.Error("a long line:", err)
	}
}
