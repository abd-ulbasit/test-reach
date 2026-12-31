// Package arm writes a copy of a Go program with a trap at the entry of every function,
// and the index that lets the recorder undo each trap.
//
// If a function were left out of the index without being listed in NoTrap, it would run
// unseen and a change to it would skip tests that use it.
package arm

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"
	"slices"
	"sort"
	"strings"

	"testreach/internal/trace/isa"
)

// Arm reads the program at in and writes the armed copy to out and its index to out+Suffix.
func Arm(in, out string) (*Index, error) {
	ix, img, err := build(in)
	if err != nil {
		return nil, fmt.Errorf("arm %s: %w", in, err)
	}
	j, err := json.Marshal(ix)
	if err != nil {
		return nil, fmt.Errorf("arm %s: %w", in, err)
	}
	if err := os.WriteFile(out, img, 0o755); err != nil {
		return nil, fmt.Errorf("arm %s: %w", in, err)
	}
	if err := os.WriteFile(out+Suffix, j, 0o644); err != nil {
		return nil, fmt.Errorf("arm %s: %w", in, err)
	}
	return ix, nil
}

func build(in string) (*Index, []byte, error) {
	img, err := os.ReadFile(in)
	if err != nil {
		return nil, nil, err
	}
	if _, ok := Original(bytes.NewReader(img), int64(len(img))); ok {
		return nil, nil, fmt.Errorf("already armed")
	}
	info, err := buildinfo.ReadFile(in)
	if err != nil {
		return nil, nil, fmt.Errorf("no build information: %w", err)
	}
	if info.Path == "" {
		return nil, nil, fmt.Errorf("build information names no main package")
	}
	if v := info.GoVersion; !strings.HasPrefix(v, "go1.26") && !strings.HasPrefix(v, "go1.27") {
		return nil, nil, fmt.Errorf("built with %s: the stack layout is only known for go1.26 and go1.27", v)
	}
	// The recorder reads the arguments of a few functions, such as syscall.Getenv, when they are
	// called. With a profile the compiler copies even large functions into their callers, and
	// then nothing is called.
	if slices.ContainsFunc(info.Settings, func(s debug.BuildSetting) bool { return s.Key == "-pgo" }) {
		return nil, nil, fmt.Errorf("built with a profile, which can hide what the program asks for: build it with -pgo=off")
	}
	f, err := elf.NewFile(bytes.NewReader(img))
	if err != nil {
		return nil, nil, err
	}
	arch, ok := map[elf.Machine]isa.Arch{elf.EM_AARCH64: isa.ARM64, elf.EM_X86_64: isa.AMD64}[f.Machine]
	if !ok {
		return nil, nil, fmt.Errorf("machine %s is not supported", f.Machine)
	}
	text := f.Section(".text")
	if text == nil {
		return nil, nil, fmt.Errorf("no .text section")
	}
	all, vars, err := functions(f, text)
	if err != nil {
		return nil, nil, err
	}
	sum := sha256.Sum256(img)
	ix := &Index{Version: IndexVersion, Arch: string(arch), SHA256: hex.EncodeToString(sum[:]), GoVersion: info.GoVersion,
		Main: info.Path, Entry: f.Entry, TextEnd: text.Addr + text.Size, Vars: vars}
	plant(ix, img, text, arch, all)
	img = append(img, mark+ix.SHA256...)
	armed := sha256.Sum256(img)
	ix.ArmedSHA256 = hex.EncodeToString(armed[:])
	return ix, img, nil
}

// plant writes the traps into img and lists the functions.
func plant(ix *Index, img []byte, text *elf.Section, arch isa.Arch, all map[uint64]*found) {
	addrs := make([]uint64, 0, len(all))
	for a := range all {
		addrs = append(addrs, a)
	}
	slices.Sort(addrs)
	trap := arch.Trap()
	for i, a := range addrs {
		end := ix.TextEnd
		if i+1 < len(addrs) {
			end = addrs[i+1]
		}
		fn := Func{Addr: a, Names: all[a].names}
		off := a - text.Addr + text.Offset
		if all[a].inTab && trappable(all[a].size, end-a, uint64(len(trap))) && !arch.IsTrap(img[off:off+(end-a)]) && !enteredInside(fn.Names) {
			// Keep enough of the original to run the first instruction for a probe.
			fn.Orig = slices.Clone(img[off : off+min(end-a, 8)])
			copy(img[off:], trap)
		} else {
			ix.NoTrap = append(ix.NoTrap, fn.Names...)
		}
		ix.Funcs = append(ix.Funcs, fn)
	}
	sort.Strings(ix.NoTrap)
}

// trappable: a trap must not be longer than the function, nor the function reach into the
// next one. size is 0 if only Go's table knows the function.
func trappable(size, room, trap uint64) bool {
	return room >= trap && size <= room && (size == 0 || size >= trap)
}

// enteredInside names the functions that are called at places past their first instruction,
// where a trap at the entry would never be hit.
func enteredInside(names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool {
		return strings.HasPrefix(n, "runtime.duffzero") || strings.HasPrefix(n, "runtime.duffcopy")
	})
}
