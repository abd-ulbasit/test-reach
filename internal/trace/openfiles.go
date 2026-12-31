//go:build linux && (arm64 || amd64)

package trace

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	"testreach/internal/record"
	"testreach/internal/trace/book"
)

// openFiles records what a living process holds open or has mapped. Reading through such a
// handle leaves no system call that the recorder stops at.
func (t *tracer) openFiles(sp *space) {
	dir := "/proc/" + strconv.Itoa(sp.tgid)
	fds, err := os.ReadDir(dir + "/fd")
	if err != nil {
		if status(sp.tgid, "Tgid") != 0 { // still there, so this is a loss
			sp.proc.Stick("its open files could not be listed: %v", err)
		}
		return
	}
	for _, fd := range fds {
		link := dir + "/fd/" + fd.Name()
		name, err := os.Readlink(link)
		if err != nil || !strings.HasPrefix(name, "/") {
			continue // closed meanwhile, or a pipe, socket or the like
		}
		info, err := os.ReadFile(dir + "/fdinfo/" + fd.Name())
		_, rest, _ := bytes.Cut(info, []byte("flags:\t"))
		line, _, _ := bytes.Cut(rest, []byte("\n"))
		flags, err2 := strconv.ParseUint(string(line), 8, 64)
		if err == nil && err2 == nil && flags&syscall.O_ACCMODE == syscall.O_WRONLY {
			continue // nothing can be read through it
		}
		t.held(sp, name, link)
	}
	maps, err := os.ReadFile(dir + "/maps")
	if err != nil {
		sp.proc.Stick("its mapped files could not be listed: %v", err)
		return
	}
	done := map[string]bool{}
	for _, line := range strings.Split(string(maps), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 || f[4] == "0" || !strings.HasPrefix(f[5], "/") {
			continue
		}
		name := strings.Join(f[5:], " ")
		if !done[name] {
			done[name] = true
			t.held(sp, name, "")
		}
	}
}

// held records one file or folder. link is a descriptor that leads to the very file, or "".
func (t *tracer) held(sp *space, name, link string) {
	real, deleted := strings.CutSuffix(name, " (deleted)")
	open := link
	if open == "" {
		open = rootOf(sp.tgid) + real
	}
	f := record.File{Op: record.Open, Path: real, Real: real, Made: t.made[real], Missing: deleted}
	if t.ignored(f) {
		return
	}
	info, err := os.Stat(open)
	if err != nil {
		if !f.Made {
			sp.proc.Stick("%s is in use but can not be read: %v", name, err)
		}
		return
	}
	var sum book.Sum
	switch {
	case info.IsDir():
		f.Op = record.List
	case !info.Mode().IsRegular():
		return
	case info.Size() > maxHashed:
		if !f.Made {
			sum = failed(fmt.Errorf("%s is over %d MB and was not hashed", real, maxHashed>>20))
		}
	default:
		h, err := os.OpenFile(open, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			sum = failed(fmt.Errorf("hash %s: %w", real, err))
		} else {
			sum = t.files.sum(h, real)
		}
	}
	sp.proc.File(f, sum)
}
