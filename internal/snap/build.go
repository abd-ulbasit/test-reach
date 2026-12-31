package snap

// Builds each program with the go command and reads back what was linked into it.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"testreach/internal/objects"
)

// build is one program as the go command made it, and the archives it linked into it.
type build struct {
	program, symbols string
	archives         map[string]string // import path -> file
}

// compile makes the program. The archives are read from the link step of this very build, so
// what we describe is what was linked: go list can compile differently, for example without a
// profile no build has prepared yet, or a test main under another file name. A stripped
// program is made a second time with its symbol table.
func (t *taker) compile(what target, dir string) (build, error) {
	// The go command keeps its work folder here, with the archives that are not cached.
	work := filepath.Join(dir, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		return build{}, err
	}
	run := func(out, ldflags string) error {
		args := []string{"build"}
		if what.test {
			args = []string{"test", "-c"}
		}
		args = append(args, t.buildArgs(ldflags)...)
		cmd := exec.Command("go", append(args, "-work", "-o", out, what.pkg)...) // go test would pass "--" on to the tests
		cmd.Dir, cmd.Env = t.dir, append(slices.Clone(t.env), "GOTMPDIR="+filepath.Dir(out))
		if said, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("building %s: %w: %s", what.pkg, err, said)
		}
		return nil
	}
	b := build{program: filepath.Join(work, "program")}
	b.symbols = b.program
	if err := run(b.program, t.ldflags); err != nil {
		return build{}, err
	}
	var err error
	if b.archives, err = linkedArchives(work); err != nil {
		return build{}, fmt.Errorf("building %s: %w", what.pkg, err)
	}
	words, err := splitFlags(t.ldflags)
	if err != nil || !objects.Stripped(words) {
		return b, err
	}
	other := filepath.Join(dir, "symbols")
	if err := os.Mkdir(other, 0o700); err != nil {
		return build{}, err
	}
	b.symbols = filepath.Join(other, "program")
	return b, run(b.symbols, t.ldflags+" -s=false")
}

// linkedArchives reads the list of archives the go command gave its linker.
func linkedArchives(work string) (map[string]string, error) {
	found, err := filepath.Glob(filepath.Join(work, "go-build*", "*", "importcfg.link"))
	if err != nil || len(found) != 1 {
		return nil, fmt.Errorf("expected one list of linked archives in the work folder, found %d", len(found))
	}
	b, err := os.ReadFile(found[0])
	if err != nil {
		return nil, err
	}
	return parseImportcfg(string(b))
}

func parseImportcfg(text string) (map[string]string, error) {
	out := map[string]string{}
	for line := range strings.SplitSeq(text, "\n") {
		verb, rest, _ := strings.Cut(line, " ")
		switch verb {
		case "", "modinfo": // the module list is taken from go list
		case "packagefile":
			pkg, file, ok := strings.Cut(rest, "=")
			if !ok || file == "" || out[pkg] != "" {
				return nil, fmt.Errorf("cannot read the linker's list of archives at %q", line)
			}
			out[pkg] = file
		default:
			return nil, fmt.Errorf("the linker's list of archives holds %q, which we do not know", verb)
		}
	}
	return out, nil
}

// program builds one program as the go command does and describes it.
func (t *taker) program(s *Snapshot, what target, dir string) error {
	b, err := t.compile(what, dir)
	if err != nil {
		return err
	}
	in := objects.Input{Test: what.test, Program: b.program, Symbols: b.symbols, Main: b.archives[what.root.ImportPath]}
	if in.Main == "" {
		return fmt.Errorf("%s: the build linked no archive of the main package", what.root.ImportPath)
	}
	id, err := objects.BuildID("go", t.env, b.program)
	if err != nil {
		return err
	}
	mainID, err := objects.BuildID("go", t.env, in.Main)
	if err != nil {
		return err
	}
	if err := sameBuild(id, what.root.ImportPath, mainID); err != nil {
		return err
	}
	return t.load(s, what, b.archives, in)
}

// sameBuild checks that the archive of the main package is the one inside the program. A
// program's build id is "action/package action/package content/content"; the two in the middle
// are the build id of its main package.
func sameBuild(programID, root, archiveID string) error {
	parts := strings.Split(programID, "/")
	if len(parts) != 4 || archiveID == "" || parts[1]+"/"+parts[2] != archiveID {
		return fmt.Errorf("the archive of %s is not the one in the program (-buildid in the linker flags is not supported): the program has build id %q, the archive %q", root, programID, archiveID)
	}
	return nil
}
