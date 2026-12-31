// Package argo is the real machine of the planted-bug study: a throwaway Linux runner with
// Argo CD's checkout, its module cache and a cluster, set up by study/argocd/run.
//
// It exists so that a change is built, described and tested exactly as the recorded version
// was. If it built or started anything another way, the recordings would not fit, or a test
// would break for a reason that is not the planted change. It changes the machine it runs on.
package argo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"testreach/bench/internal/reach"
)

// Config says where things are.
type Config struct {
	Root  string    // holds the checkout argo-cd, the module cache gomod and the scratch folder work
	Repo  string    // checkout of this repository
	Reach string    // the reach program
	Out   string    // results and logs
	Recs  [2]string // folders with one recording per test: the deciding order and the other
}

// Machine implements plant.Machine.
type Machine struct {
	Config
	env     []string // the whole environment of servers and tests
	recs    [2][]string
	configs [2]string // settings for one order's recordings and for both
	base    string    // commit of the unchanged checkout
	cache   map[string]bool

	id   string // of the change that is planted
	undo func() error
}

func (m *Machine) src() string { return filepath.Join(m.Root, "argo-cd") }
func (m *Machine) work(p ...string) string {
	return filepath.Join(append([]string{m.Root, "work", "plant"}, p...)...)
}
func (m *Machine) script(name string) string {
	return filepath.Join(m.Repo, "study", "argocd", "run", name)
}

// New reads the environment, the recordings and the settings.
func New(c Config) (*Machine, error) {
	m := &Machine{Config: c}
	if err := os.MkdirAll(m.work("base"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.Out, 0o755); err != nil {
		return nil, err
	}
	out, err := exec.Command(m.script("start-env.sh")).Output()
	if err != nil {
		return nil, fmt.Errorf("read the start environment: %w", err)
	}
	m.env = strings.Split(strings.TrimSpace(string(out)), "\n")
	if err := os.WriteFile(m.work("start-env.txt"), out, 0o644); err != nil {
		return nil, err
	}
	for i, dir := range c.Recs {
		if m.recs[i], err = Recordings(dir); err != nil {
			return nil, err
		}
	}
	return m, m.settings()
}

// Recordings lists the finished recordings under dir, one folder per test. An unfinished one
// is left out, so that its test has no record and runs.
func Recordings(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read recordings: %w", err)
	}
	var out []string
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if _, err := os.Stat(filepath.Join(path, "INCOMPLETE")); e.IsDir() && os.IsNotExist(err) {
			out = append(out, path)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no finished recording under %s", dir)
	}
	return out, nil
}

// settings writes the study's settings twice: as they are, and satisfied with one recording.
func (m *Machine) settings() error {
	original := filepath.Join(m.Repo, "study", "argocd", "settings.json")
	data, err := os.ReadFile(original)
	if err != nil {
		return err
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("read %s: %w", original, err)
	}
	s["MinRecordings"] = 1
	if data, err = json.MarshalIndent(s, "", " "); err != nil {
		return err
	}
	m.configs = [2]string{m.work("settings-one.json"), original}
	return os.WriteFile(m.configs[0], data, 0o644)
}

func (m *Machine) tool(config string) reach.Tool { return reach.Tool{Path: m.Reach, Config: config} }

// run runs a command with its output in a file. A file, not a pipe: the servers that up.sh
// leaves behind would hold a pipe open and the wait would never end.
func run(log string, limit time.Duration, dir string, name string, args ...string) error {
	f, err := os.Create(log)
	if err != nil {
		return err
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, f, f
	cmd.WaitDelay = 30 * time.Second
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, Tail(log, 1500))
	}
	return nil
}

// Tail is the end of a file, for an error message or a saved log.
func Tail(path string, n int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	if len(data) > n {
		data = data[len(data)-n:]
	}
	return string(data)
}
