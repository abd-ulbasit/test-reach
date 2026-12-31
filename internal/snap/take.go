package snap

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"testreach/internal/objects"
	"testreach/internal/record"
)

// Options says what to describe and how the caller builds it.
type Options struct {
	Dir      string   // the source folder
	Packages []string // main packages
	Tests    []string // packages whose test binary is a program
	LdFlags  string
	Tags     string
	Flags    []string // further build flags, for example -gcflags=all=-N
	Env      []string // "NAME=value" the tests will get
	EnvFile  string   // the whole environment the tests start with, one NAME=value per line
	CacheDir string   // for archive tables; empty for no cache
	Settings string   // reach's settings file, may be empty
	Facts    []string // "NAME=value" about the test machine, such as the cluster version

	// compiled is for tests: it runs between compiling and the second reading of the tree.
	compiled func()
}

// version of the Snapshot format.
const version = 1

// buildEnv are the `go env` values that change what a build produces.
var buildEnv = []string{"GOVERSION", "GOOS", "GOARCH", "GOAMD64", "GOARM", "GOARM64", "GO386", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
	"GOEXPERIMENT", "GOFIPS140", "GOFLAGS", "CGO_ENABLED", "CC", "CXX", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_LDFLAGS"}

type taker struct {
	o         Options
	dir, root string
	ldflags   string   // the -ldflags the linker gets
	flags     []string // the other build flags
	env       []string // for the go command
	goEnv     map[string]string
	files     map[string]bool // every compiled file, by absolute path
}

// Take describes the source folder as it is now.
func Take(o Options) (*Snapshot, error) {
	dir, err := filepath.Abs(o.Dir)
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return nil, fmt.Errorf("finding the source folder %s: %w", o.Dir, err)
	}
	t := &taker{o: o, dir: dir, env: os.Environ(), files: map[string]bool{}}
	if t.root, err = t.git("rev-parse", "--show-toplevel"); err != nil {
		return nil, err
	}
	s := &Snapshot{Version: version, Root: t.root, Programs: map[string]*objects.Program{}, Compiled: map[string][]string{}, Env: map[string]string{}}
	if s.Commit, err = t.git("rev-parse", "HEAD"); err != nil {
		return nil, err
	}
	if edits, err := t.git("status", "--porcelain"); err != nil {
		return nil, err
	} else if edits != "" {
		s.Commit += record.Edited
	}
	if err := t.build(s); err != nil {
		return nil, err
	}
	if err := t.programs(s); err != nil {
		return nil, err
	}
	for _, kv := range o.Facts {
		name, value, ok := strings.Cut(kv, "=")
		if _, taken := s.Build[name]; !ok || value == "" || taken {
			return nil, fmt.Errorf("fact %q is not NAME=value with a new name and a value", kv)
		}
		s.Build[name] = value
	}
	if err := s.environment(o.EnvFile, o.Env); err != nil {
		return nil, err
	}
	if s.Tool, err = toolHash(o.Settings); err != nil {
		return nil, fmt.Errorf("hashing reach itself: %w", err)
	}
	return s, nil
}

// programs describes the programs and the tree. The tree is read before compiling and again
// after it: an edit in between would leave a snapshot of no version that ever was.
func (t *taker) programs(s *Snapshot) error {
	var targets []target
	for test, patterns := range [][]string{t.o.Packages, t.o.Tests} {
		for _, p := range patterns {
			found, err := t.targets(p, test == 1)
			if err != nil {
				return err
			}
			targets = append(targets, found...)
		}
	}
	if len(targets) == 0 {
		return errors.New("no program given: use -pkg or -test")
	}
	t.moduleFiles(t.files)
	before, err := t.reading()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "reach-build")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for i, what := range targets {
		sub := filepath.Join(dir, strconv.Itoa(i))
		if err := os.Mkdir(sub, 0o700); err != nil {
			return err
		}
		if err := t.program(s, what, sub); err != nil {
			return err
		}
		// Programs can be large, and the next one needs the room.
		if err := os.RemoveAll(sub); err != nil {
			return err
		}
	}
	if t.o.compiled != nil {
		t.o.compiled()
	}
	after, err := t.reading()
	if err != nil {
		return err
	}
	if changed := before.changed(after); changed != "" {
		return fmt.Errorf("%s changed while the programs were being compiled: take the snapshot again", changed)
	}
	s.Tree = after.tree
	return nil
}

func (t *taker) run(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = t.dir, t.env
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = fmt.Errorf("%w: %s", err, exit.Stderr)
		}
		return nil, fmt.Errorf("%s %s in %s: %w", name, strings.Join(args, " "), t.dir, err)
	}
	return out, nil
}

func (t *taker) git(args ...string) (string, error) {
	out, err := t.run("git", args...)
	return strings.TrimSuffix(string(out), "\n"), err
}

// build records how the programs are built. -trimpath and -buildvcs=false are always used, so
// that neither the folder nor the commit can make two equal builds differ. The programs under
// test must be built the same way.
func (t *taker) build(s *Snapshot) error {
	out, err := t.run("go", append([]string{"env", "-json"}, append(buildEnv, "GOCACHE", "GOWORK")...)...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, &t.goEnv); err != nil {
		return fmt.Errorf("reading go env: %w", err)
	}
	s.Build = map[string]string{}
	for _, k := range buildEnv {
		s.Build[k] = t.goEnv[k]
	}
	s.Build["workspace"] = "off"
	if w := t.goEnv["GOWORK"]; w != "" && w != "off" {
		s.Build["workspace"] = "on"
	}
	if t.ldflags, t.flags, err = linkerFlags(t.o.LdFlags, t.o.Flags); err != nil {
		return err
	}
	if s.Build["ldflags"], err = buildLdFlags(t.ldflags); err != nil {
		return err
	}
	s.Build["tags"] = t.o.Tags
	s.Build["flags"] = strings.Join(append([]string{"-trimpath", "-buildvcs=false"}, t.flags...), " ")
	return nil
}

func toolHash(settings string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, file := range []string{exe, settings} {
		if file == "" {
			continue
		}
		f, err := os.Open(file)
		if err != nil {
			return "", err
		}
		sum := sha256.New()
		_, err = io.Copy(sum, f)
		f.Close()
		if err != nil {
			return "", err
		}
		h.Write(sum.Sum(nil))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// sorted gives the keys of a set in order.
func sorted(m map[string]bool) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	slices.Sort(l)
	return l
}
