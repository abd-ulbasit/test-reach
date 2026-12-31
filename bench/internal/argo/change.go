package argo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"testreach/bench/internal/change"
)

// Apply plants the change, keeps its diff, and commits what is in the checkout, as every
// version that reach describes is a commit.
func (m *Machine) Apply(c change.Change) error {
	m.id = c.ID
	if err := os.MkdirAll(m.logs(), 0o755); err != nil {
		return err
	}
	if len(c.Env) > 0 || c.Tags != "" || c.Ldflags != "" || c.X != "" {
		return fmt.Errorf("change %s alters the environment or the build, which this study does not do", c.ID)
	}
	paths := touched(c.Edits)
	if err := writable(m.Root, paths); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "diff")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := keep(m.Root, filepath.Join(tmp, "a"), paths); err != nil {
		return err
	}
	if m.undo, err = change.Apply(m.Root, c.Edits); err != nil {
		return err
	}
	if err := keep(m.Root, filepath.Join(tmp, "b"), paths); err != nil {
		return err
	}
	diff := exec.Command("diff", "-urN", "a", "b")
	diff.Dir = tmp
	text, _ := diff.Output() // ends with 1 when there is a difference
	if err := os.WriteFile(filepath.Join(m.logs(), "change.diff"), text, 0o644); err != nil {
		return err
	}
	return m.commit(c.ID, paths)
}

func (m *Machine) logs() string { return filepath.Join(m.Out, "logs", m.id) }

func touched(edits []change.Edit) []string {
	var out []string
	for _, e := range edits {
		out = append(out, e.Path)
		if e.Op == change.Rename || e.Op == change.Copy {
			out = append(out, e.To)
		}
	}
	return out
}

// writable lets the owner write the files: Go leaves those of the module cache read-only, also
// with -modcacherw, which only keeps the folders open.
func writable(root string, paths []string) error {
	for _, p := range paths {
		path := filepath.Join(root, p)
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.Chmod(path, info.Mode().Perm()|0o200); err != nil {
			return err
		}
	}
	return nil
}

// keep copies what exists of the paths into dir.
func keep(root, dir string, paths []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, p := range paths {
		data, err := os.ReadFile(filepath.Join(root, p))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		to := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (m *Machine) git(args ...string) error {
	all := append([]string{"-C", m.src(), "-c", "user.name=John Doe", "-c", "user.email=john.doe@example.com"}, args...)
	if out, err := exec.Command("git", all...).CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return nil
}

func (m *Machine) commit(message string, paths []string) error {
	add := []string{"add", "-A", "-f", "--"}
	n := len(add)
	for _, p := range paths {
		if rel, ok := strings.CutPrefix(p, "argo-cd/"); ok {
			add = append(add, rel)
		}
	}
	if len(add) > n {
		if err := m.git(add...); err != nil {
			return err
		}
	}
	return m.git("commit", "-q", "--allow-empty", "--no-verify", "-m", message)
}

// Undo takes the change out, brings the checkout back to the recorded commit and puts the
// unchanged programs back.
func (m *Machine) Undo() error {
	if m.undo == nil {
		return nil
	}
	// The servers and tests run as root and may own files in the checkout.
	owner := fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
	if out, err := exec.Command("sudo", "chown", "-R", owner, m.src()).CombinedOutput(); err != nil {
		return fmt.Errorf("take the checkout back: %w: %s", err, out)
	}
	err := m.undo()
	m.undo = nil
	for _, args := range [][]string{{"reset", "-q", "--mixed", m.base}, {"checkout", "-q", "--", "."}, {"clean", "-qfd"}} {
		err = errors.Join(err, m.git(args...))
	}
	for _, p := range programs {
		err = errors.Join(err, copyFile(m.work("base", p), filepath.Join(m.src(), "dist", p)))
	}
	return errors.Join(err, m.prune())
}

func files(dir string) (map[string]bool, error) {
	out := map[string]bool{}
	if dir == "" {
		return out, nil
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out[path] = true
		}
		return err
	})
	return out, err
}

// prune keeps the disk from filling: it drops what the build cache got after the first build.
func (m *Machine) prune() error {
	var st syscall.Statfs_t
	if err := syscall.Statfs(m.Root, &st); err != nil {
		return err
	}
	if uint64(st.Bavail)*uint64(st.Bsize) > 8<<30 || len(m.cache) == 0 {
		return nil
	}
	now, err := files(os.Getenv("GOCACHE"))
	for path := range now {
		if !m.cache[path] {
			os.Remove(path)
		}
	}
	fmt.Println("dropped new build cache entries, at", time.Now().Format(time.TimeOnly))
	return err
}
