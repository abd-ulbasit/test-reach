package change

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// CopyTree copies a source tree with its links and modes. dst must not exist.
func CopyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		s, err := look(path)
		if err != nil {
			return err
		}
		s.path = to
		return putBack(s)
	})
}

// Sync makes tree equal to pristine again and says which paths it had to repair. A test or a
// build may leave things behind; they must not be part of the next change.
func Sync(pristine, tree string) (repaired []string, err error) {
	err = filepath.WalkDir(tree, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir // the runner keeps the versions in it
		}
		rel, _ := filepath.Rel(tree, path)
		if _, err := os.Lstat(filepath.Join(pristine, rel)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		repaired = append(repaired, rel)
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return repaired, fmt.Errorf("remove extra files in %s: %w", tree, err)
	}
	more, err := putMissing(pristine, tree)
	return append(repaired, more...), err
}

func putMissing(pristine, tree string) (repaired []string, err error) {
	err = filepath.WalkDir(pristine, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(pristine, path)
		to := filepath.Join(tree, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		want, err := look(path)
		if err != nil {
			return err
		}
		have, err := look(to)
		if err == nil && same(want, have) {
			return nil
		}
		repaired = append(repaired, rel)
		want.path = to
		return putBack(want)
	})
	return repaired, err
}

func same(a, b saved) bool {
	return a.absent == b.absent && a.mode == b.mode && a.link == b.link && bytes.Equal(a.data, b.data)
}
