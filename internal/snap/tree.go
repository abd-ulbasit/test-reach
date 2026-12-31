package snap

// Reads the source tree: what git tracks, what is new and not ignored, and every compiled file
// even if ignored. Links are recorded with their target and never followed.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func exists(file string) bool {
	_, err := os.Lstat(file)
	return err == nil
}

// reading is the tree at one moment, with the time each file was last written: a file edited
// and put back while the compiler ran has the same content and another time.
type reading struct {
	tree    map[string]Entry
	written map[string]time.Time
}

func (t *taker) reading() (reading, error) {
	tree, err := t.tree()
	if err != nil {
		return reading{}, fmt.Errorf("reading the source tree %s: %w", t.root, err)
	}
	r := reading{tree, map[string]time.Time{}}
	for name, e := range tree {
		if e.Type != "file" {
			continue
		}
		info, err := os.Lstat(filepath.Join(t.root, filepath.FromSlash(name)))
		if err != nil {
			return reading{}, fmt.Errorf("reading the source tree %s: %w", t.root, err)
		}
		r.written[name] = info.ModTime()
	}
	return r, nil
}

// changed names the first path that differs between two readings, or nothing.
func (r reading) changed(later reading) string {
	paths := differing(r.tree, later.tree, sameEntry)
	paths = append(paths, differing(r.written, later.written, time.Time.Equal)...)
	if len(paths) == 0 {
		return ""
	}
	return slices.Min(paths)
}

func (t *taker) tree() (map[string]Entry, error) {
	tree := map[string]Entry{}
	if err := t.repository(tree, t.root); err != nil {
		return nil, err
	}
	for f := range t.files {
		if err := t.add(tree, f); err != nil {
			return nil, err
		}
	}
	return tree, nil
}

// repository adds the files of one git repository, and of submodules and repositories inside it.
func (t *taker) repository(tree map[string]Entry, dir string) error {
	out, err := t.run("git", "-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name == "" {
			continue
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		info, err := os.Lstat(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue // tracked and deleted
		}
		if err != nil {
			return err
		}
		if err := t.add(tree, file); err != nil {
			return err
		}
		if info.IsDir() && exists(filepath.Join(file, ".git")) {
			if err := t.repository(tree, file); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *taker) rel(file string) (string, error) {
	r, err := filepath.Rel(t.root, file)
	return filepath.ToSlash(r), err
}

// add records one path and, the first time it is seen, the folders above it.
func (t *taker) add(tree map[string]Entry, file string) error {
	rel, err := t.rel(file)
	if err != nil {
		return err
	}
	if _, ok := tree[rel]; ok {
		return nil
	}
	info, err := os.Lstat(file)
	if err != nil {
		return err
	}
	e := Entry{Exec: info.Mode()&0o111 != 0}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		e.Type, e.Exec = "link", false
		if e.Target, err = os.Readlink(file); err != nil {
			return err
		}
	case info.IsDir():
		e.Type, e.Exec = "dir", false
		if e.Names, err = names(file); err != nil {
			return err
		}
	case info.Mode().IsRegular():
		e.Type, e.Size = "file", info.Size()
		if e.Hash, err = fileHash(file); err != nil {
			return err
		}
	default:
		return errors.New(file + " is not a file, folder or link")
	}
	tree[rel] = e
	// Folders above a file of the tree. A path outside the root ends at its first ".." folder.
	if rel != "." && !strings.HasSuffix(rel, "..") {
		return t.add(tree, filepath.Dir(file))
	}
	return nil
}

// names are what listing the folder gives, ignored files included, without git's own folder.
func names(dir string) ([]string, error) {
	l, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range l {
		if d.Name() != ".git" {
			out = append(out, d.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}

func fileHash(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
