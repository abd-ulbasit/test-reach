package arm

import (
	"debug/elf"
	"slices"
	"testing"

	"testreach/internal/trace/isa"
)

// A function that gets no trap is listed, so that a change in it runs every user. duffzero and
// duffcopy are called in their middle, where a trap at the start is never hit.
func TestFunctionsWithoutATrapAreListed(t *testing.T) {
	text := &elf.Section{SectionHeader: elf.SectionHeader{Addr: 0x1000, Offset: 0}}
	img := make([]byte, 64)
	ix := &Index{TextEnd: 0x1040}
	plant(ix, img, text, isa.ARM64, map[uint64]*found{
		0x1000: {names: []string{"main.ok"}, inTab: true, size: 16},
		0x1010: {names: []string{"main.short"}, inTab: true, size: 2},
		0x1020: {names: []string{"runtime.duffzero"}, inTab: true, size: 16},
		0x1030: {names: []string{"runtime.duffcopy"}, inTab: true, size: 16},
	})
	want := []string{"main.short", "runtime.duffcopy", "runtime.duffzero"}
	if !slices.Equal(ix.NoTrap, want) {
		t.Errorf("listed as without a trap: %q, want %q", ix.NoTrap, want)
	}
	for _, f := range ix.Funcs {
		if (f.Orig == nil) != slices.Contains(want, f.Names[0]) {
			t.Errorf("%s: trap %v", f.Names[0], f.Orig != nil)
		}
	}
}
