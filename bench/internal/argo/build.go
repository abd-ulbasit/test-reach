package argo

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"testreach/bench/internal/plant"
	"testreach/bench/internal/reach"
)

var programs = []string{"argocd", "e2e.test"}

// Base builds the unchanged version, keeps its programs and takes its snapshot.
func (m *Machine) Base() error {
	out, err := exec.Command("git", "-C", m.src(), "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("read the commit of the checkout: %w", err)
	}
	m.base = strings.TrimSpace(string(out))
	if err := m.Build(); err != nil {
		return err
	}
	for _, p := range programs {
		if err := copyFile(filepath.Join(m.src(), "dist", p), m.work("base", p)); err != nil {
			return err
		}
	}
	if err := m.snap(m.work("old.snap")); err != nil {
		return err
	}
	m.cache, err = files(os.Getenv("GOCACHE"))
	return err
}

// Build builds the two programs as the recorded ones were built.
func (m *Machine) Build() error {
	log := m.work("build.log")
	err := run(log, 40*time.Minute, m.src(), m.script("build.sh"))
	if err == nil {
		return nil
	}
	text := Tail(log, 4000)
	if strings.Contains(text, ".go:") && !strings.Contains(text, "no space left") {
		return fmt.Errorf("%w: %s", plant.ErrNoCompile, text)
	}
	return err
}

// Hash is the content of the server program, to see that a change was built.
func (m *Machine) Hash() (string, error) {
	out, err := exec.Command("sha256sum", filepath.Join(m.src(), "dist", "argocd")).Output()
	if err != nil {
		return "", err
	}
	hash, _, _ := strings.Cut(string(out), " ")
	return hash, nil
}

// snap runs study/argocd/plant.sh, which calls "reach snap" with the flags of snapshots.sh.
func (m *Machine) snap(out string) error {
	script := filepath.Join(m.Repo, "study", "argocd", "plant.sh")
	return run(m.work("snap.log"), 30*time.Minute, m.src(), script, "snap", m.Reach, m.work("start-env.txt"), out)
}

// Plan describes the version that is planted now and asks which tests to run.
func (m *Machine) Plan(tests []string) (p plant.Plans, err error) {
	snapshot := m.work("new.snap")
	defer os.Remove(snapshot) // large, and the answers are kept
	start := time.Now()
	if err := m.snap(snapshot); err != nil {
		return p, err
	}
	snapped := time.Since(start)
	list := m.work("tests.txt")
	if err := os.WriteFile(list, []byte(strings.Join(tests, "\n")+"\n"), 0o644); err != nil {
		return p, err
	}
	// One after the other: each reads two snapshots and many recordings, and three at once were
	// more than the machine has next to the servers. The one that decides comes first. If it runs
	// every test, nothing will be run and the other two are not needed.
	p.Both, err = m.ask(m.configs[1], snapshot, list, slices.Concat(m.recs[0], m.recs[1]), tests)
	if err != nil {
		return p, err
	}
	asked := 1
	if slices.ContainsFunc(tests, func(t string) bool { return !p.Both.Selected[t] }) {
		if p.A, err = m.ask(m.configs[0], snapshot, list, m.recs[0], tests); err != nil {
			return p, err
		}
		if p.B, err = m.ask(m.configs[0], snapshot, list, m.recs[1], tests); err != nil {
			return p, err
		}
		asked = 3
	}
	fmt.Printf("snapshot %.0f s, %d plans %.0f s\n", snapped.Seconds(), asked, (time.Since(start) - snapped).Seconds())
	return p, nil
}

func (m *Machine) ask(config, snapshot, list string, recs, tests []string) (plant.Answer, error) {
	a := plant.Answer{Selected: map[string]bool{}, Reasons: map[string][]string{}}
	plan, _, err := m.tool(config).Plan(m.work("old.snap"), snapshot, list, recs, "")
	var none reach.NoAnswer
	if errors.As(err, &none) {
		a.NoAnswer = err.Error()
		for _, t := range tests {
			a.Selected[t] = true
		}
		return a, nil
	}
	if err != nil {
		return a, err
	}
	a.Everything = plan.Everything
	for _, d := range plan.Tests {
		a.Selected[d.Test] = d.Run
		for _, r := range d.Reasons {
			a.Reasons[d.Test] = append(a.Reasons[d.Test], r.Row+" "+r.What)
		}
	}
	return a, nil
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	os.Remove(to)
	return os.WriteFile(to, data, 0o755)
}
