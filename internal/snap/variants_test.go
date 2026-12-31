package snap

// One edit each to a small project, and exactly which symbols differ. A symbol missing from
// an expectation is a change the rule would never hear of.

import (
	"slices"
	"testing"

	"testreach/internal/objects"
)

const (
	mainGo  = "cmd/main.go"
	cmdProg = "example.com/probe/cmd"
)

type variant struct {
	name  string
	base  []edit // applied to both versions
	edits []edit // applied to the new one
	want  []string
}

func change(file, old, new string) []edit { return []edit{{file, old, new}} }

// appendTo adds text at the end of a file of the base project.
func appendTo(file, last, text string) []edit { return []edit{{file, last, last + text}} }

const lastOfMain = "println(lib.Big(len(os.Args)))\n}\n"

var zzImport = []edit{
	{mainGo, "\"example.com/probe/asm\"", "_ \"example.com/probe/hack/zz\"; \"example.com/probe/asm\""},
	{"hack/zz/z.go", "if os.Getenv(\"ZZ2\") != \"\" {\n\t\tos.Exit(3)\n\t}", "println(os.Getpid())"},
}

var variants = []variant{
	{name: "used function body", edits: change(mainGo, "n*3 + 1", "n*3 + 2"), want: []string{
		"code func main.probeUsed"}},
	{name: "package string", edits: change(mainGo, `"hello"`, `"jello"`), want: []string{
		`added data go:string."jello"`, "code data main.probeS", `removed data go:string."hello"`}},
	{name: "new init", edits: appendTo(mainGo, lastOfMain, "\nfunc init() { probeSl[0] = \"c\" }\n"), want: []string{
		`added data go:string."c"`, "added func main.init.1", "code inittask main..inittask"}},
	{name: "field type", edits: change(mainGo, "A int    `", "A int64  `"), want: []string{
		"code type type:main.probeT"}},
	{name: "struct tag", edits: change(mainGo, `json:"b"`, `json:"c"`), want: []string{
		`added type type:.namedata.B.json:"c"`, "code type type:main.probeT", `removed type type:.namedata.B.json:"b"`}},
	{name: "unused function body", edits: change(mainGo, "n*11 + 5", "n*13 + 5")},
	{name: "comment lines", edits: change(mainGo, "import (", "// one\n// two\n\nimport ("), want: []string{
		"line func main.init", "line func main.init.0", "line func main.main", "line func main.probeTwo", "line func main.probeUsed", "line func main.readData",
		"line func main.readFiles", "line func main.readShared", "line func main.readSwap", "line func main.readTake"}},
	{name: "shared pointer against two equal objects", edits: change(mainGo, "var PB = PA", `var PB = &probeT{1, "x"}`), want: []string{
		"code data main.PA", "code data main.PB"}},
	{name: "slice element", edits: change(mainGo, `{"a", "b"}`, `{"a", "d"}`), want: []string{
		`added data go:string."d"`, "code data main.probeSl"}},
	{name: "map element", edits: change(mainGo, `"k2": 2`, `"k2": 3`), want: []string{
		"code func main.init"}},
	{name: "swapped calls", edits: change(mainGo, "probeUsed(3), probeTwo(4)", "probeTwo(4), probeUsed(3)"), want: []string{
		"code func main.init.0"}},
	// The instructions are the same bytes: only the name behind one address differs.
	{name: "reads another variable", edits: change(mainGo, "return takeA + takeB", "return takeB + takeA"), want: []string{
		"code func main.readTake"}},
	{name: "inlined function", edits: change(mainGo, "n + 7", "n + 8"), want: []string{
		"code func main.init.0"}},
	{name: "new method", edits: appendTo(mainGo, lastOfMain, "\nfunc (probeT) Hidden() int { return 1 }\n"), want: []string{
		"added type type:.namedata.Hidden.", "code type type:*main.probeT", "code type type:main.probeT"}},
	{name: "new unused function", edits: appendTo(mainGo, lastOfMain, "\nfunc probeUnused2(n int) int { return n * 17 }\n")},
	{name: "new import with init", edits: zzImport, want: []string{
		"added func example.com/probe/hack/zz.init.0", "added inittask example.com/probe/hack/zz..inittask", "code inittask main..inittask", "init-order"}},
	{name: "start-up order", base: []edit{{mainGo, "\"example.com/probe/asm\"", "_ \"example.com/probe/hack/za\"\n\t\"example.com/probe/hack/zz\"\n\t\"example.com/probe/asm\""}, {mainGo, "func main() {", "func main() {\n\t_ = zz.X"},
		{"hack/za/za.go", "", "package za\n\nimport \"os\"\n\nfunc init() { println(os.Getpid()) }\n"}, {"hack/zz/z.go", "func init() {", "var X int\n\nfunc init() {"}},
		edits: []edit{{"hack/za/za.go", `import "os"`, `import ("os"; _ "example.com/probe/hack/zz")`}},
		want:  []string{"code inittask example.com/probe/hack/za..inittask", "init-order"}},
	{name: "field order", edits: []edit{{mainGo, "\tA int    `json:\"a\"`\n\tB string `json:\"b\"`\n", "\tB string `json:\"b\"`\n\tA int    `json:\"a\"`\n"}, {mainGo, `probeT{1, "x"}`, `probeT{"x", 1}`}}, want: []string{
		"code data main.PA", "code data main.PB", "code type type:main.probeT", "code func main.readShared", "frame func main.readShared",
		// The compiler makes another equality function for the new layout.
		"added type type:.eq.SM8.arginfo1", "code func type:.eq.SM8", "frame func type:.eq.SM8", "line func type:.eq.SM8",
		"removed func type:.eq.M8S", "removed type type:.eq.M8S.arginfo1", "removed type type:.eqfunc.M8S",
		// Stack maps with equal content are merged under one of their names.
		"added data os.rootSymlink.stkobj", "code data main.readShared.stkobj", "removed data gclocals", "removed data runtime.freeUserArenaChunk.stkobj"}},
	{name: "renumbered unnamed symbols", edits: change(mainGo, `var probeS = "hello"`, `var unusedP = &probeT{9, "q"}; var probeS = "hello"`)},
	{name: "two variables swap values", edits: []edit{{mainGo, "var swapA = 11", "var swapA = 22"}, {mainGo, "var swapB = 22", "var swapB = 11"}}, want: []string{
		"code data main.swapA", "code data main.swapB"}},
	{name: "a variable takes the value of another", edits: change(mainGo, `"second"`, `"first"`), want: []string{
		"code data main.takeB", `removed data go:string."second"`}},
	{name: "embedded file content", edits: change("cmd/files/a.txt", "one", "two"), want: []string{
		`added data go:string."content two\n"`, "code data main.files.files", `removed data go:string."content one\n"`}},
	{name: "new embedded file", edits: change("cmd/files/b.txt", "", "more\n"), want: []string{
		`added data go:string."files/b.txt"`, `added data go:string."more\n"`, "code data main.files.files"}},
	{name: "assembly body", edits: change("asm/add_arm64.s", "ADD R1", "SUB R1"), want: []string{
		"code func example.com/probe/asm.Add"}},
	{name: "C code", base: change("cmd/x_linux_arm64.syso", "", "base"), edits: change("cmd/x_linux_arm64.syso", "", "changed"), want: []string{
		"unexplained main"}},
	{name: "library version", edits: change("go.mod", "v1.0.0", "v1.1.0"), want: []string{
		"code func example.com/dep.Value", "line-version func example.com/dep.Value", "modules"}},
	{name: "library version, same code", edits: change("go.mod", "v1.0.0", "v1.0.1"), want: []string{
		"line-version func example.com/dep.Value", "modules"}},
	{name: "generic function body in another package", edits: change("lib/lib.go", "a > b", "a < b"), want: []string{
		"code func example.com/probe/lib.Max[go.shape.int]"}},
	// Both have an inlined helper, and only its name differs. A stack walk reports it.
	{name: "the inlined helper is another function", base: []edit{
		{"lib/warn.go", "", "package lib\n\nimport \"runtime\"\n\nvar Last string\n\n//go:noinline\nfunc emit() {\n\tpc, _, _, _ := runtime.Caller(1)\n\tLast = runtime.FuncForPC(pc).Name()\n}\n\n//go:noinline\nfunc Warn() { warn() }; func warn() { emit() }\n"},
		{mainGo, "func main() {", "func main() {\n\tlib.Warn()"}},
		edits: change("lib/warn.go", "func Warn() { warn() }; func warn() { emit() }", "func Warn() { note() }; func note() { emit() }"), want: []string{
			"frame func example.com/probe/lib.Warn"}},
	// The machine code is the same: only what a stack walk reports differs.
	{name: "a call moves into an inlined helper", base: []edit{
		{"lib/warn.go", "", "package lib\n\nimport \"runtime\"\n\nvar Last string\n\n//go:noinline\nfunc emit() {\n\tpc, _, _, _ := runtime.Caller(2)\n\tLast = runtime.FuncForPC(pc).Name()\n}\n\n//go:noinline\nfunc Warn() { emit() }\n"},
		{mainGo, "func main() {", "func main() {\n\tlib.Warn()"}},
		edits: change("lib/warn.go", "func Warn() { emit() }", "func Warn() { warn() }; func warn() { emit() }"), want: []string{
			"frame func example.com/probe/lib.Warn", "line func example.com/probe/lib.Warn"}},
	// The name of an unnamed struct type holds its field tags, which can hold the arrow the
	// linker prints between two names.
	{name: "a field tag with an arrow", base: []edit{{"cmd/arrow.go", "", "package main\n\ntype item struct{ V int32 }\n\nvar out struct {\n\tIn item `doc:\"in -> out\"`\n}\n\nvar sink any\n\nfunc init() {\n\tsink = &out\n\tprintln(sink)\n}\n"}},
		edits: change("cmd/arrow.go", "V int32", "V uint32"), want: []string{"code type type:main.item"}},
}

// The default GODEBUG comes from go.mod and reaches the linker only as a flag.
func godebugVariants() []variant {
	base := change("go.mod", "go 1.26\n", "go 1.26\n\ngodebug panicnil=0\n")
	line := change("go.mod", "panicnil=0", "panicnil=1")
	return []variant{
		{name: "a godebug line", base: base, edits: line, want: []string{"godebug"}},
		{name: "a godebug line and a moved line", base: base, edits: append(change(mainGo, "import (", "// one\n\nimport ("), line...), want: []string{
			"godebug", "line func main.init", "line func main.init.0", "line func main.main", "line func main.probeTwo", "line func main.probeUsed", "line func main.readData",
			"line func main.readFiles", "line func main.readShared", "line func main.readSwap", "line func main.readTake"}},
	}
}

func differences(t *testing.T, v variant, o Options) []string {
	a := newProject(t, v.base...).take(o)
	b := newProject(t, append(slices.Clone(v.base), v.edits...)...).take(o)
	name := cmdProg
	if o.Tests != nil {
		name = "example.com/probe/t.test"
	}
	return describe(objects.Compare(a.Programs[name], b.Programs[name]))
}

func check(t *testing.T, got, want []string) {
	t.Helper()
	want = slices.Sorted(slices.Values(want))
	if !slices.Equal(got, want) {
		t.Errorf("differences:\n got %q\nwant %q", got, want)
	}
}

func TestVariants(t *testing.T) {
	for _, v := range append(godebugVariants(), variants...) {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			check(t, differences(t, v, Options{}), v.want)
		})
	}
}
