package change

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// saved is what a path was before an edit touched it.
type saved struct {
	path   string
	absent bool
	link   string // target, for a symbolic link
	data   []byte
	mode   fs.FileMode
	isDir  bool
}

// Apply makes the edits under root and returns the way back. On an error nothing stays changed.
func Apply(root string, edits []Edit) (undo func() error, err error) {
	var log []saved
	undo = func() error { return restore(log) }
	for i, e := range edits {
		for _, rel := range touched(e) {
			if err := remember(root, rel, &log); err != nil {
				return nil, errors.Join(err, undo())
			}
		}
		if err := apply(root, e); err != nil {
			return nil, errors.Join(fmt.Errorf("edit %d (%s %s): %w", i, e.Op, e.Path, err), undo())
		}
	}
	return undo, nil
}

// touched is every path an edit may create, change or remove.
func touched(e Edit) []string {
	switch e.Op {
	case Rename:
		return []string{e.Path, e.To}
	case Copy:
		return []string{e.To}
	}
	return []string{e.Path}
}

// remember saves a path, and before it every folder that does not exist yet.
func remember(root, rel string, log *[]saved) error {
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("path %q leaves the tree", rel)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i := 1; i < len(parts); i++ {
		dir := filepath.Join(root, filepath.Join(parts[:i]...))
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			*log = append(*log, saved{path: dir, absent: true, isDir: true})
		}
	}
	s, err := look(filepath.Join(root, rel))
	if err != nil {
		return err
	}
	*log = append(*log, s)
	return nil
}

func look(path string) (saved, error) {
	s := saved{path: path}
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.absent = true
		return s, nil
	case err != nil:
		return s, err
	}
	s.mode = info.Mode()
	if info.Mode()&fs.ModeSymlink != 0 {
		s.link, err = os.Readlink(path)
	} else if info.Mode().IsRegular() {
		s.data, err = os.ReadFile(path)
	} else {
		return s, fmt.Errorf("%s: edits only touch files and links", path)
	}
	return s, err
}

func restore(log []saved) error {
	var errs []error
	for i := len(log) - 1; i >= 0; i-- {
		errs = append(errs, putBack(log[i]))
	}
	return errors.Join(errs...)
}

func putBack(s saved) error {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if s.absent {
		return nil
	}
	if s.link != "" {
		return os.Symlink(s.link, s.path)
	}
	if err := os.WriteFile(s.path, s.data, s.mode.Perm()); err != nil {
		return err
	}
	return os.Chmod(s.path, s.mode.Perm())
}

func apply(root string, e Edit) error {
	path := filepath.Join(root, e.Path)
	switch e.Op {
	case Write:
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(e.New), 0o644)
	case Delete:
		return os.Remove(path)
	case Rename:
		return os.Rename(path, filepath.Join(root, e.To))
	case Copy:
		return copyFile(path, filepath.Join(root, e.To))
	case Chmod:
		return os.Chmod(path, fs.FileMode(e.Mode))
	case Link:
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return os.Symlink(e.To, path)
	}
	return rewrite(path, e)
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, info.Mode().Perm())
}

// rewrite does the edits that change the content of an existing file.
func rewrite(path string, e Edit) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := Content(data, e)
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644) // keeps the mode of an existing file
}

// Content is the new content of a file after an Append, Replace, Sub or Byte edit.
func Content(data []byte, e Edit) ([]byte, error) {
	old, next := []byte(e.Old), []byte(e.New)
	switch e.Op {
	case Append:
		return append(bytes.Clone(data), next...), nil
	case Replace:
		if n := bytes.Count(data, old); n != 1 {
			return nil, fmt.Errorf("%q stands %d times, want 1", e.Old, n)
		}
		return bytes.Replace(data, old, next, 1), nil
	case Sub:
		if e.Off < 0 || e.Off+len(old) > len(data) || !bytes.Equal(data[e.Off:e.Off+len(old)], old) {
			return nil, fmt.Errorf("%q is not at byte %d", e.Old, e.Off)
		}
		out := append(bytes.Clone(data[:e.Off]), next...)
		return append(out, data[e.Off+len(old):]...), nil
	case Byte:
		if e.Off < 0 || e.Off >= len(data) {
			return nil, fmt.Errorf("byte %d is outside the file", e.Off)
		}
		out := bytes.Clone(data)
		out[e.Off] ^= 1
		return out, nil
	}
	return nil, fmt.Errorf("unknown edit %q", e.Op)
}
