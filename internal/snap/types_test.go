package snap

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"testreach/internal/objects"
)

var reflectTypes = []string{
	"int", "*uint8", "[]string", "[3]int32", "map[string]int", "chan<- int", "<-chan error", "func(int, ...string) (int, error)",
	"interface{}", "interface{ M() }", "struct{ A int `json:\"a\"` }", "struct{ a int; B []lib.T }", "struct{ lib.T; *bytes.Buffer }",
	"*json.Decoder", "json.Decoder", "[]time.Duration", "*template.Template", "unsafe.Pointer", "error",
	"lib.T", "*lib.T", "map[string]lib.T", "lib.G[int]", "*lib.G[lib.T]", "lib.P[string,*json.Decoder]", "[]lib.G[lib.G[int]]",
	"*yaml.Node", "*odd.Named",
}

func TestTypeStrings(t *testing.T) {
	t.Parallel()
	var vars, prints strings.Builder
	for i, typ := range reflectTypes {
		fmt.Fprintf(&vars, "var V%d any = (*%s)(nil)\n", i, typ)
		fmt.Fprintf(&prints, "\tfmt.Println(reflect.TypeOf(V%d).String())\n", i)
	}
	src := `package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"reflect"
	"time"
	"unsafe"

	"example.com/probe/go-odd"
	"example.com/probe/lib"
	"example.com/probe/yaml.v3"
)

` + vars.String() + `
func main() {
` + prints.String() + "}\n"
	p := newProject(t,
		edit{"types/main.go", "", src},
		edit{"lib/types.go", "", "package lib\n\ntype T struct{ a int }\ntype G[X any] struct{ x X }\ntype P[K comparable, V any] struct {\n\tk K\n\tv V\n}\n"},
		edit{"go-odd/odd.go", "", "package odd\n\ntype Named int\n"},
		edit{"yaml.v3/yaml.go", "", "package yaml\n\ntype Node struct{ a int }\n"})
	cmd := exec.Command("go", "run", "./types")
	cmd.Dir, cmd.Env = p.dir, append(os.Environ(), "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	out, err := cmd.CombinedOutput()
	must(t, wrap(err, out))
	want := strings.Split(strings.TrimSpace(string(out)), "\n")
	prog := p.take(Options{Packages: []string{"./types"}}).Programs["example.com/probe/types"]
	byName := 0
	for i := range reflectTypes {
		var name string
		for _, ref := range prog.Symbols[fmt.Sprintf("main.V%d<0>", i)][0].Refs {
			// The other type is the variable's own, any.
			if strings.HasPrefix(ref, "type:*") {
				name = prog.Symbols[ref][0].Name
			}
		}
		if got, ok := prog.TypeString(name); !ok || got != want[i] {
			t.Errorf("%s: Program.TypeString gives %q %v, reflect says %q", name, got, ok, want[i])
		}
		if got, ok := objects.TypeString(name); ok {
			byName++
			if got != want[i] {
				t.Errorf("%s: TypeString gives %q, reflect says %q", name, got, want[i])
			}
		}
	}
	if byName < 15 {
		t.Errorf("the name alone was enough for only %d types", byName)
	}
	for _, name := range []string{"type:.eq.main.T", "type:noalg.map.group[string]int", "main.x", "type:*example.com/a.T"} {
		if got, ok := objects.TypeString(name); ok {
			t.Errorf("%s gave %q", name, got)
		}
	}
}
