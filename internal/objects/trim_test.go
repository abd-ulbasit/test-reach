package objects

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"
)

// Trimming saves memory and nothing else: the program is the same, and what the linker did not
// keep is gone from the tables.
func TestTrim(t *testing.T) {
	in := smallProgram(t, "1")
	all := append([]Archive{{"main", in.Main}}, in.Deps...)
	slices.SortFunc(all, func(a, b Archive) int { return strings.Compare(a.Pkg, b.Pkg) })
	var linked Program // link gives the start-up order, which assemble wants
	kept, err := link(&linked, in)
	if err != nil {
		t.Fatal(err)
	}
	whole := map[string]*table{}
	var pkgs []string
	for _, a := range all {
		if whole[a.Pkg], err = readTable(a.File, a.Pkg, ""); err != nil {
			t.Fatal(err)
		}
		pkgs = append(pkgs, a.Pkg)
	}
	trimmed, _, _, err := readTables(all, kept.keptNames, "")
	if err != nil {
		t.Fatal(err)
	}
	want, got := linked, linked
	got.InitOrder = slices.Clone(linked.InitOrder)
	if err := assemble(&want, pkgs, whole, kept.keptNames, false); err != nil {
		t.Fatal(err)
	}
	if err := assemble(&got, pkgs, trimmed, kept.keptNames, false); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(&want, &got) {
		t.Error("trimmed tables give another program")
	}
	unused := func(s rawSym) bool { return s.Name == "main.unused" }
	if !slices.ContainsFunc(whole["main"].Syms, unused) || slices.ContainsFunc(trimmed["main"].Syms, unused) {
		t.Error("main.unused must be in the whole table and not in the trimmed one")
	}
	for pkg, table := range trimmed {
		for _, s := range table.Syms {
			if !kept.keptNames[s.Name] {
				t.Fatalf("%s keeps %s, which the linker did not", pkg, s.Name)
			}
		}
	}
}

// A name must not be a piece of an archive, or the whole archive stays in memory.
func TestNamesAreCopies(t *testing.T) {
	archive := strings.Repeat("name", 2)
	one := names{}
	first := one.one(archive[:4])
	second := one.one(archive[4:])
	if unsafe.StringData(first) == unsafe.StringData(archive) || unsafe.StringData(first) != unsafe.StringData(second) {
		t.Error("names are not one copy of their own")
	}
}
