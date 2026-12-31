// Package walk follows a path the way the kernel would, noting every link on the way.
//
// It exists because a test depends on each link it passed, not only on the file it reached.
// If it were wrong, a changed link would not make the test run again.
package walk

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"
)

// Link is one symbolic link that was passed.
type Link struct{ Path, Target string }

// Result is where a path led.
type Result struct {
	Real    string
	Links   []Link
	Missing bool
	Info    fs.FileInfo // of Real, nil if missing
}

const maxLinks = 40

// Walk resolves the absolute path name. root is put in front of every name that is read
// ("/proc/123/root" to see what that process sees), self replaces /proc/self, and
// followLast says whether a link in the last place is followed.
func Walk(root, name, self string, followLast bool) (Result, error) {
	var res Result
	if !path.IsAbs(name) {
		return res, fmt.Errorf("walk %q: not absolute", name)
	}
	if strings.HasSuffix(name, "/") {
		followLast = true
	}
	rest := strings.Split(name, "/")
	at := "/"
	for len(rest) > 0 {
		part := rest[0]
		rest = rest[1:]
		switch {
		case part == "" || part == ".":
			continue
		case part == "..":
			at = path.Dir(at)
			continue
		case at == "/proc" && (part == "self" || part == "thread-self") && self != "":
			part = self
		}
		next := path.Join(at, part)
		info, err := os.Lstat(root + next)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			res.Missing = true
			res.Real = path.Join(append([]string{next}, rest...)...)
			return res, nil
		}
		if err != nil {
			return res, fmt.Errorf("walk %q: %w", name, err)
		}
		last := strings.Trim(strings.Join(rest, ""), ".") == "" && len(rest) == 0
		if info.Mode()&fs.ModeSymlink == 0 || last && !followLast {
			at, res.Info = next, info
			continue
		}
		target, err := os.Readlink(root + next)
		if err != nil {
			return res, fmt.Errorf("walk %q: %w", name, err)
		}
		if handle(next) {
			target, deleted := strings.CutSuffix(target, " (deleted)")
			if !path.IsAbs(target) { // a pipe or a socket: it has no path
				res.Real, res.Info = next, info
				return res, nil
			}
			if deleted {
				res.Real, res.Missing = path.Join(append([]string{target}, rest...)...), true
				return res, nil
			}
			at = target
			continue
		}
		if res.Links = append(res.Links, Link{next, target}); len(res.Links) > maxLinks {
			return res, fmt.Errorf("walk %q: more than %d links", name, maxLinks)
		}
		if path.IsAbs(target) {
			at = "/"
		}
		rest = append(strings.Split(target, "/"), rest...)
	}
	res.Real = at
	info, err := os.Lstat(root + at)
	if err != nil {
		return res, fmt.Errorf("walk %q: %w", name, err)
	}
	res.Info = info
	return res, nil
}

// handle reports whether a path is one of the links in /proc by which a process reaches what it
// already holds: its folder, its root, its program or an open file. They change from process to
// process, so they are not noted as links. What they lead to is.
func handle(p string) bool {
	parts := strings.Split(p, "/") // "", "proc", number, ...
	if len(parts) < 4 || parts[1] != "proc" {
		return false
	}
	own := parts[3:]
	if own[0] == "task" && len(own) > 2 {
		own = own[2:]
	}
	switch own[0] {
	case "cwd", "root", "exe":
		return len(own) == 1
	case "fd":
		return len(own) == 2
	}
	return false
}
