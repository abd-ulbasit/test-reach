package run

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
	"testreach/bench/internal/project"
	"testreach/bench/internal/reach"
)

// slot is one private copy of the project, with its own recordings. Recording and judging
// happen at the same paths, as they would in one CI checkout.
type slot struct {
	cfg       Config
	dir, tree string
	baseTests []drive.Test // used when a change breaks the test program so that it cannot list
}

func newSlot(cfg Config, i int) *slot {
	dir := filepath.Join(cfg.Work, cfg.Project.Name, fmt.Sprintf("slot%d", i))
	return &slot{cfg: cfg, dir: dir, tree: filepath.Join(dir, "tree")}
}

func (s *slot) path(parts ...string) string {
	return filepath.Join(append([]string{s.dir}, parts...)...)
}

func (s *slot) recordings() []string { return []string{s.path("rec1"), s.path("rec2")} }

// base copies, builds, arms, records twice and snapshots the unchanged project.
func (s *slot) base() error {
	p := s.cfg.Project
	if err := os.RemoveAll(s.dir); err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if err := change.CopyTree(p.Source, s.tree); err != nil {
		return fmt.Errorf("copy the sources: %w", err)
	}
	none := change.Change{}
	plain, armed := s.path("bin", "plain"), s.path("bin", "armed")
	if err := p.Build(s.tree, plain, none); err != nil {
		return err
	}
	tests, err := p.List(s.tree, plain)
	if err != nil {
		return err
	}
	s.baseTests = tests
	if err := s.arm(plain, armed); err != nil {
		return err
	}
	for i, dir := range s.recordings() {
		if err := s.record(dir, armed, i); err != nil {
			return fmt.Errorf("recording %d: %w", i+1, err)
		}
	}
	truth, err := s.execute(s.path("base-run"), plain, tests, none)
	if err != nil {
		return err
	}
	if bad := failures(truth); len(bad) > 0 {
		return fmt.Errorf("tests fail without any change: %v: %s", bad, outputs(truth)[bad[0]])
	}
	return s.snap(s.path("old.snap"), none)
}

func (s *slot) arm(plain, armed string) error {
	p := s.cfg.Project
	if err := os.CopyFS(armed, os.DirFS(plain)); err != nil {
		return err
	}
	for _, name := range p.Recorded {
		out := filepath.Join(armed, name)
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
	return s.cfg.Tool.Snap(reach.SnapSpec{Out: out, Dir: s.tree, Pkgs: p.Pkgs, Tests: p.Tests,
		Ldflags: p.Ldflags(c), Tags: c.Tags, Env: p.Vars(c)})
}

// spec is one run of every test with the programs in bin.
func (s *slot) spec(work, bin string, tests []drive.Test, c change.Change, outside string) drive.Spec {
	p := s.cfg.Project
	env := []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
	env = append(env, p.Vars(c)...)
	if p.Name == "shop" {
		env = append(env, project.ShopEnv(bin, s.cfg.GoEnv)...)
	}
	if outside != "" {
		env = append(env, "PAY_ADDR="+outside, "PAY_SIGN="+s.path("outside.sign"))
	}
	return drive.Spec{Servers: p.Servers(s.tree, bin), Tests: tests, Env: env, Work: work,
		Parallel: min(p.Parallel, s.cfg.Jobs), Out: work + ".json"}
}

// startOutside starts the program that the recorder never sees.
func (s *slot) startOutside(bin string) (addr string, stop func(), err error) {
	name := s.cfg.Project.Outside
	if name == "" {
		return "", func() {}, nil
	}
	file := s.path("outside.addr")
	os.Remove(file)
	cmd := exec.Command(filepath.Join(bin, name), file, s.path("outside.sign"))
	cmd.Dir = s.tree // it reads its settings from the source tree
	if err := cmd.Start(); err != nil {
		return "", func() {}, fmt.Errorf("start %s: %w", name, err)
	}
	stop = func() { cmd.Process.Kill(); cmd.Wait() }
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if b, err := os.ReadFile(file); err == nil && len(b) > 0 {
			return string(b), stop, nil
		}
	}
	return "127.0.0.1:1", stop, nil
}

// execute runs every test for real, without the recorder.
func (s *slot) execute(work, bin string, tests []drive.Test, c change.Change) ([]drive.Result, error) {
	if err := os.RemoveAll(work); err != nil {
		return nil, err
	}
	outside, stop, err := s.startOutside(bin)
	defer stop()
	if err != nil {
		return nil, err
	}
	return drive.Run(s.spec(work, bin, tests, c, outside))
}

// record runs every test under the recorder, with armed programs and fresh servers for each.
// The second recording takes the tests in another order.
func (s *slot) record(dir, armed string, n int) error {
	outside, stop, err := s.startOutside(armed)
	defer stop()
	if err != nil {
		return err
	}
	tests := make([]drive.Test, len(s.baseTests))
	for i, t := range s.baseTests {
		t.Bin = filepath.Join(armed, filepath.Base(t.Bin))
		tests[i] = t
	}
	if n > 0 {
		r := rand.New(rand.NewPCG(uint64(s.cfg.Seed), uint64(n)))
		r.Shuffle(len(tests), func(i, j int) { tests[i], tests[j] = tests[j], tests[i] })
	}
	work := s.path(fmt.Sprintf("record%d", n+1))
	spec := s.spec(work, armed, tests, change.Change{}, outside)
	spec.Reach, spec.Fresh = s.cfg.Tool.Path, len(spec.Servers) > 0
	specFile := work + ".spec.json"
	if err := writeJSON(specFile, spec); err != nil {
		return err
	}
	ignore := []string{s.path("bin"), "/proc", "/sys"}
	if err := s.cfg.Tool.Record(dir, ignore, []string{s.cfg.Self, "drive", specFile}); err != nil {
		return err
	}
	data, err := os.ReadFile(spec.Out)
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
