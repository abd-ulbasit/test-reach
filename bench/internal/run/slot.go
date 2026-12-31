package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
	"testreach/bench/internal/reach"
)

// slot is one private copy of the project, with its own recordings. Recording and judging
// happen at the same paths, as they would in one CI checkout.
type slot struct {
	cfg       Config
	index     int
	dir, tree string
	baseTests []drive.Test // used when a change breaks the test program so that it cannot list
	baseSign  []byte       // the file the outside service prepared while recording
}

func newSlot(cfg Config, i int) *slot {
	dir := filepath.Join(cfg.Work, cfg.Project.Name, fmt.Sprintf("slot%d", i))
	return &slot{cfg: cfg, index: i, dir: dir, tree: filepath.Join(dir, "tree")}
}

func (s *slot) path(parts ...string) string {
	return filepath.Join(append([]string{s.dir}, parts...)...)
}

func (s *slot) recordings() []string { return []string{s.path("rec1"), s.path("rec2")} }

// prepare copies the sources and builds the unchanged version.
func (s *slot) prepare() error {
	p := s.cfg.Project
	if err := os.RemoveAll(s.dir); err != nil {
		return err
	}
	if err := os.MkdirAll(s.path("env"), 0o755); err != nil {
		return err
	}
	if err := s.strictHere(); err != nil {
		return err
	}
	if err := change.CopyTree(p.Source, s.tree); err != nil {
		return fmt.Errorf("copy the sources: %w", err)
	}
	if err := newRepository(s.tree); err != nil {
		return err
	}
	if err := p.Build(s.tree, s.path("bin", "plain"), change.Change{}); err != nil {
		return err
	}
	var err error
	s.baseTests, err = p.List(s.tree, s.path("bin", "plain"))
	return err
}

// base arms and records the unchanged version twice, checks that all its tests pass without
// the recorder, and snapshots it.
func (s *slot) base() error {
	if err := s.prepare(); err != nil {
		return err
	}
	if err := s.arm(s.path("bin", "plain")); err != nil {
		return err
	}
	for i, dir := range s.recordings() {
		if err := s.record(dir, i); err != nil {
			return fmt.Errorf("recording %d: %w", i+1, err)
		}
	}
	var err error
	if s.baseSign, err = os.ReadFile(s.signFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, fresh := range []bool{true, false} {
		truth, err := s.execute(s.path("base-run"), s.path("bin", "plain"), s.baseTests, change.Change{}, fresh)
		if err != nil {
			return err
		}
		if bad := failures(truth); len(bad) > 0 {
			return fmt.Errorf("tests fail without any change, fresh servers %v: %v: %s", fresh, bad, outputs(truth)[bad[0]])
		}
	}
	for _, strict := range s.cfg.settingsKinds() {
		if err := s.snap(s.oldSnap(strict), change.Change{Strict: strict}); err != nil {
			return err
		}
	}
	return nil
}

func (s *slot) oldSnap(strict bool) string {
	if strict {
		return s.path("old.strict.snap")
	}
	return s.path("old.snap")
}

// install puts the programs of one build where they run from.
func (s *slot) install(bin string) error {
	if err := os.RemoveAll(s.runDir()); err != nil {
		return err
	}
	return os.CopyFS(s.runDir(), os.DirFS(bin))
}

// arm puts the programs where they run from and arms the recorded ones there.
func (s *slot) arm(plain string) error {
	if err := s.install(plain); err != nil {
		return err
	}
	for _, name := range s.cfg.Project.Recorded {
		out := filepath.Join(s.runDir(), name)
		if err := os.Remove(out); err != nil {
			return err
		}
		if err := s.cfg.Tool.Arm(filepath.Join(plain, name), out); err != nil {
			return err
		}
	}
	return nil
}

func (s *slot) snap(out string, c change.Change) error {
	p := s.cfg.Project
	envFile := out + ".env"
	if err := s.writeEnv(envFile, c); err != nil {
		return err
	}
	tool := s.cfg.toolFor(c)
	return tool.Snap(reach.SnapSpec{Out: out, Dir: s.tree, Pkgs: p.Pkgs, Tests: p.Tests,
		Ldflags: p.Ldflags(c), Tags: c.Tags, EnvFile: envFile})
}

// spec is one run of every test with the programs installed.
func (s *slot) spec(work string, tests []drive.Test, c change.Change) drive.Spec {
	p := s.cfg.Project
	moved := make([]drive.Test, len(tests))
	for i, t := range tests {
		t.Bin = filepath.Join(s.runDir(), filepath.Base(t.Bin))
		moved[i] = t
	}
	return drive.Spec{Servers: p.Servers(s.tree, s.runDir(), s.addr(0)), Tests: moved, Env: s.env(c),
		Empty: s.folders(), Work: work, Out: work + ".json"}
}

// startOutside starts the program that the recorder never sees, with the same environment.
func (s *slot) startOutside(c change.Change) (stop func(), err error) {
	name := s.cfg.Project.Outside
	if name == "" {
		return func() {}, nil
	}
	cmd := exec.Command(filepath.Join(s.runDir(), name))
	cmd.Dir, cmd.Env = s.tree, s.env(c) // it reads its settings from the source tree
	if err := cmd.Start(); err != nil {
		return func() {}, fmt.Errorf("start %s: %w", name, err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	drive.Await(s.addr(1), done, 3*time.Second)
	return func() { cmd.Process.Kill(); <-done }, nil
}

// execute runs every test for real, with the programs of one build and without the recorder.
// fresh: each test gets servers of its own, as while recording.
func (s *slot) execute(work, bin string, tests []drive.Test, c change.Change, fresh bool) ([]drive.Result, error) {
	if err := os.RemoveAll(work); err != nil {
		return nil, err
	}
	if err := s.install(bin); err != nil {
		return nil, err
	}
	stop, err := s.startOutside(c)
	defer stop()
	if err != nil {
		return nil, err
	}
	spec := s.spec(work, tests, c)
	spec.Fresh = fresh && len(spec.Servers) > 0
	return drive.Run(spec)
}

// record runs every test under the recorder, which gets exactly the fixed environment, with
// armed programs and fresh servers for each. The second recording takes another order.
func (s *slot) record(dir string, n int) error {
	stop, err := s.startOutside(change.Change{})
	defer stop()
	if err != nil {
		return err
	}
	work := s.path(fmt.Sprintf("record%d", n+1))
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	spec := s.spec(work, s.baseTests, change.Change{})
	if n > 0 {
		r := rand.New(rand.NewPCG(uint64(s.cfg.Seed), uint64(n)))
		r.Shuffle(len(spec.Tests), func(i, j int) { spec.Tests[i], spec.Tests[j] = spec.Tests[j], spec.Tests[i] })
	}
	spec.Reach, spec.Fresh = s.cfg.Tool.Path, len(spec.Servers) > 0
	specFile := work + ".spec.json"
	if err := writeJSON(specFile, spec); err != nil {
		return err
	}
	// Nothing is left out. What the recorder does not see, the rule has to run or the settings have
	// to speak for, and then the change that a trap is about is not what gets judged.
	command := []string{s.cfg.Self, "drive", specFile}
	if err := s.cfg.Tool.Record(dir, s.tree, command, s.env(change.Change{})); err != nil {
		return err
	}
	return recordedPassed(spec.Out)
}

func recordedPassed(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var results []drive.Result
	if err := json.Unmarshal(data, &results); err != nil {
		return err
	}
	if bad := failures(results); len(bad) > 0 {
		return fmt.Errorf("tests fail under the recorder: %s: %s", strings.Join(bad, " "), outputs(results)[bad[0]])
	}
	return nil
}

func failures(results []drive.Result) []string {
	var out []string
	for _, r := range results {
		if !r.OK {
			out = append(out, r.Name)
		}
	}
	return out
}

func outputs(results []drive.Result) map[string]string {
	out := map[string]string{}
	for _, r := range results {
		if !r.OK {
			out[r.Name] = r.Output
		}
	}
	return out
}
