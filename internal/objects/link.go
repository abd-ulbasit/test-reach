package objects

// Runs the Go linker over the archives, for the two things only it knows: which names it keeps,
// and in which order packages initialise. The program it writes is read once and deleted.

import (
	"debug/elf"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Archive is one compiled package.
type Archive struct{ Pkg, File string }

// Input is what one program is made of.
type Input struct {
	Root     string    // import path of the main package
	Main     string    // its archive
	Deps     []Archive // every other package
	GoDebug  string    // default GODEBUG of the program
	Modules  []string  // "path version sum"
	LdFlags  []string  // the caller's -ldflags, split
	Go       string    // the go command
	Env      []string  // environment for the linker: GOOS, GOARCH, GOTOOLCHAIN and so on
	CacheDir string    // where tables are cached; empty for no cache
	TmpDir   string    // for the linker's output
	Test     bool      // the program is a test binary
	Program  string    // the program as the go command built it
	// Symbols is Program with a symbol table, a second build if Program is stripped.
	Symbols string
}

// Load reads the archives, links them and describes the program.
func Load(in Input) (*Program, error) {
	all := append([]Archive{{"main", in.Main}}, in.Deps...)
	slices.SortFunc(all, func(a, b Archive) int { return strings.Compare(a.Pkg, b.Pkg) })
	p := &Program{Root: in.Root, GoDebug: in.GoDebug, Modules: slices.Sorted(slices.Values(in.Modules))}
	p.LinkVars, _ = SplitLinkFlags(in.LdFlags)
	// Linking comes before reading: the linker of a large program needs gigabytes, and so do the
	// tables, if they hold more than what it keeps.
	kept, err := link(p, in)
	if err != nil {
		return nil, fmt.Errorf("linking %s: %w", in.Root, err)
	}
	kept.addFunctions()
	tables, pkgs, version, err := readTables(all, kept.keptNames, in.CacheDir)
	if err != nil {
		return nil, fmt.Errorf("reading the packages of %s: %w", in.Root, err)
	}
	p.GoVersion = version
	if err := assemble(p, pkgs, tables, kept.keptNames, in.Test); err != nil {
		return nil, fmt.Errorf("assembling %s: %w", in.Root, err)
	}
	p.addMissing(kept.functions)
	return p, nil
}

func readTables(all []Archive, kept keptNames, cache string) (map[string]*table, []string, string, error) {
	out := make([]*table, len(all))
	errs := make([]error, len(all))
	var wg sync.WaitGroup
	one := names{}
	var trimming sync.Mutex
	busy := make(chan bool, 3)
	for i, a := range all {
		busy <- true
		wg.Add(1)
		go func() {
			defer func() { <-busy; wg.Done() }()
			t, err := readTable(a.File, a.Pkg, cache)
			if err == nil {
				trimming.Lock()
				t.trim(kept, one)
				trimming.Unlock()
			}
			out[i], errs[i] = t, err
		}()
	}
	wg.Wait()
	tables := map[string]*table{}
	var pkgs []string
	version := ""
	for i, a := range all {
		if errs[i] != nil {
			return nil, nil, "", errs[i]
		}
		if tables[a.Pkg] != nil {
			return nil, nil, "", fmt.Errorf("two archives for package %s", a.Pkg)
		}
		if version != "" && out[i].GoVersion != version {
			return nil, nil, "", fmt.Errorf("archives of two Go versions: %s and %s", version, out[i].GoVersion)
		}
		version = out[i].GoVersion
		tables[a.Pkg] = out[i]
		pkgs = append(pkgs, a.Pkg)
	}
	return tables, pkgs, version, nil
}

// valueFlags are the linker flags that take their value as the next word, so that a value
// that looks like -X is not read as one.
var valueFlags = map[string]bool{"B": true, "E": true, "H": true, "I": true, "L": true, "R": true, "T": true, "buildid": true,
	"buildmode": true, "extar": true, "extld": true, "extldflags": true, "importcfg": true, "installsuffix": true, "k": true,
	"libgcc": true, "linkmode": true, "o": true, "pluginpath": true, "r": true, "tmpdir": true}

// SplitLinkFlags parts linker flags, one word each, into the -X values and all the rest, the
// way the linker's flag parsing reads them. An -X it cannot read stays in the rest.
func SplitLinkFlags(flags []string) (vars map[string]string, rest []string) {
	vars = map[string]string{}
	for i := 0; i < len(flags); i++ {
		word := flags[i]
		flag, value, joined := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-"), "=")
		separate := !joined && i+1 < len(flags)
		switch {
		case !strings.HasPrefix(word, "-"):
		case flag == "X" && (joined || separate):
			if separate {
				value = flags[i+1]
			}
			name, v, ok := strings.Cut(value, "=")
			if ok && strings.Contains(name, ".") {
				vars[name] = v
			} else {
				rest = append(rest, flags[i:i+1]...)
				if separate {
					rest = append(rest, value)
				}
			}
			if separate {
				i++
			}
			continue
		case valueFlags[flag] && separate:
			rest = append(rest, word, flags[i+1])
			i++
			continue
		}
		rest = append(rest, word)
	}
	return vars, rest
}

// Stripped says whether linker flags leave the symbol table out. The last -s wins.
func Stripped(flags []string) bool {
	_, rest := SplitLinkFlags(flags)
	out := false
	for i := 0; i < len(rest); i++ {
		if !strings.HasPrefix(rest[i], "-") {
			continue
		}
		switch name, value, joined := strings.Cut(strings.TrimLeft(rest[i], "-"), "="); {
		case name == "s":
			out = value != "false" && value != "0"
		case valueFlags[name] && !joined:
			i++
		}
	}
	return out
}

func elfFunctions(file string) ([]string, error) {
	f, err := elf.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) == elf.STT_FUNC {
			out = append(out, s.Name)
		}
	}
	return out, nil
}

// addFunctions keeps every function of the linked program, also those that no kept symbol points
// at: the linker puts runtime.mapinitnoop in place of start-up code it leaves out.
func (l *linked) addFunctions() {
	for _, f := range l.functions {
		l.keptNames[PlainName(f)] = true
	}
}

// addMissing records functions of the linked program that no symbol describes. The recorder
// could see one of them run, so one that appears or goes must be visible.
func (p *Program) addMissing(functions []string) {
	for _, f := range functions {
		if !p.Has(f) {
			p.Unresolved = append(p.Unresolved, PlainName(f))
		}
	}
	p.index = nil
	slices.Sort(p.Unresolved)
	p.Unresolved = slices.Compact(p.Unresolved)
}
