package objects

// Runs the Go linker over the archives, for the two things only it knows: which names it keeps,
// and in which order packages initialise. The program it writes is read once and deleted.

import (
	"bufio"
	"bytes"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"testreach/internal/textid"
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
}

// Load reads the archives, links them and describes the program.
func Load(in Input) (*Program, error) {
	all := append([]Archive{{"main", in.Main}}, in.Deps...)
	slices.SortFunc(all, func(a, b Archive) int { return strings.Compare(a.Pkg, b.Pkg) })
	tables, pkgs, version, err := readTables(all, in.CacheDir)
	if err != nil {
		return nil, fmt.Errorf("reading the packages of %s: %w", in.Root, err)
	}
	p := &Program{Root: in.Root, GoVersion: version, GoDebug: in.GoDebug, Modules: slices.Sorted(slices.Values(in.Modules))}
	p.LinkVars, _ = SplitLinkFlags(in.LdFlags)
	kept, err := link(p, in)
	if err != nil {
		return nil, fmt.Errorf("linking %s: %w", in.Root, err)
	}
	if err := assemble(p, pkgs, tables, kept.keptNames); err != nil {
		return nil, fmt.Errorf("assembling %s: %w", in.Root, err)
	}
	p.addMissing(kept.functions)
	return p, nil
}

func readTables(all []Archive, cache string) (map[string]*table, []string, string, error) {
	out := make([]*table, len(all))
	errs := make([]error, len(all))
	var wg sync.WaitGroup
	busy := make(chan bool, 3)
	for i, a := range all {
		busy <- true
		wg.Add(1)
		go func() {
			defer func() { <-busy; wg.Done() }()
			out[i], errs[i] = readTable(a.File, a.Pkg, cache)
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

type keptNames map[string]bool

type linked struct {
	keptNames
	functions []string // functions in the linked program's symbol table
}

func link(p *Program, in Input) (*linked, error) {
	dir, err := os.MkdirTemp(in.TmpDir, "reach-link")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var cfg strings.Builder
	for _, a := range in.Deps {
		fmt.Fprintf(&cfg, "packagefile %s=%s\n", a.Pkg, a.File)
	}
	cfgFile, bin := filepath.Join(dir, "importcfg"), filepath.Join(dir, "program")
	if err := os.WriteFile(cfgFile, []byte(cfg.String()), 0o600); err != nil {
		return nil, err
	}
	// Build information is left out, so that it cannot differ between versions. The module
	// list is compared on its own.
	args := []string{"tool", "link", "-importcfg", cfgFile, "-buildmode=exe", "-w", "-buildid=reach", "-X=runtime.godebugDefault=" + in.GoDebug, "-dumpdep", "-o", bin}
	// The caller's flags, except that the symbol table stays: we read it, and -s changes
	// nothing else.
	cmd := exec.Command(in.Go, append(append(args, in.LdFlags...), "-s=false", in.Main)...)
	cmd.Env = in.Env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	res := &linked{keptNames: keptNames{}}
	parseErr := res.parse(out, p)
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("go tool link: %w: %s", err, stderr.String())
	}
	if parseErr != nil {
		return nil, parseErr
	}
	if res.functions, err = elfFunctions(bin); err != nil {
		return nil, fmt.Errorf("reading the linked program: %w", err)
	}
	if p.TextID, err = textid.Of(bin); err != nil {
		return nil, fmt.Errorf("identifying the linked program: %w", err)
	}
	return res, nil
}

var dumpFlags = []string{" <UsedInIface>", " <ReflectMethod>"}

func stripFlags(name string) string {
	for again := true; again; {
		again = false
		for _, f := range dumpFlags {
			if s, ok := strings.CutSuffix(name, f); ok {
				name, again = s, true
			}
		}
	}
	return name
}

// parse reads "from -> to" lines. Each name appears as "to" once, when the linker first keeps
// it, and the start-up records are first reached from the linker's ordered lists.
func (res *linked) parse(r io.Reader, p *Program) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<26)
	for sc.Scan() {
		from, to, ok := strings.Cut(sc.Text(), " -> ")
		if !ok {
			return fmt.Errorf("unexpected line from the linker: %q", sc.Text())
		}
		to = stripFlags(to)
		if strings.HasPrefix(from, "go:main.inittasks") || strings.HasPrefix(from, "go:runtime.inittasks") {
			p.InitOrder = append(p.InitOrder, to)
		}
		if !strings.HasPrefix(to, "go:info.") && !strings.HasPrefix(to, "go:cuinfo") { // debug data
			res.keptNames[strings.Clone(to)] = true
		}
	}
	if len(p.InitOrder) == 0 && sc.Err() == nil {
		return fmt.Errorf("the linker reported no start-up order")
	}
	return sc.Err()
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
