//go:build linux && (arm64 || amd64)

package trace

import (
	"bytes"
	"debug/elf"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"syscall"

	"testreach/internal/record"
	"testreach/internal/trace/book"
)

// openFiles records what a living process holds open or has mapped. Reading through such a
// handle leaves no system call that the recorder stops at. start: this is what the caller of
// reach handed to the command.
func (t *tracer) openFiles(sp *space, start bool) {
	for name := range sp.watched {
		t.watch(sp, sp.tgid, name)
	}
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
		pipe := strings.HasPrefix(name, "pipe:") || strings.HasPrefix(name, "socket:")
		if err != nil || !strings.HasPrefix(name, "/") && !pipe {
			continue // closed meanwhile, or a timer or the like
		}
		info, err := os.ReadFile(dir + "/fdinfo/" + fd.Name())
		_, rest, _ := bytes.Cut(info, []byte("flags:\t"))
		line, _, _ := bytes.Cut(rest, []byte("\n"))
		flags, err2 := strconv.ParseUint(string(line), 8, 64)
		if err == nil && err2 == nil && flags&syscall.O_ACCMODE == syscall.O_WRONLY {
			continue // nothing can be read through it
		}
		switch {
		case !pipe:
			t.held(sp, name, link)
		case start: // later on, pipes and sockets come from recorded calls
			sp.proc.Stick("its descriptor %s is a %s from outside: what comes through it is not recorded", fd.Name(), name)
		}
	}
	maps, err := os.ReadFile(dir + "/maps")
	if err != nil {
		sp.proc.Stick("its mapped files could not be listed: %v", err)
		return
	}
	exe := "" // no name of a file
	if sp.prog != nil {
		exe, _ = os.Readlink(dir + "/exe")
	}
	from, to := image(dir)
	done := map[string]bool{}
	for _, line := range strings.Split(string(maps), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 || f[4] == "0" || !strings.HasPrefix(f[5], "/") {
			continue
		}
		name := strings.Join(f[5:], " ")
		if at := firstOf(f[0]); name == exe && from <= at && at < to {
			continue // the kernel put the program there to run it, and its functions are recorded
		}
		if !done[name] {
			done[name] = true
			t.held(sp, name, "")
		}
	}
}

// image is where the kernel loaded the program of a process. The program can also map its own file
// as data; that lies elsewhere. If the place can not be told it is empty, and all mappings count.
func image(procDir string) (from, to uint64) {
	f, err := elf.Open(procDir + "/exe")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	by := bias(procDir, f.Entry)
	from = math.MaxUint64
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD {
			from, to = min(from, p.Vaddr+by), max(to, p.Vaddr+p.Memsz+by)
		}
	}
	page := uint64(os.Getpagesize())
	return from / page * page, to
}

// firstOf is the first address of a line in /proc/PID/maps, or 0.
func firstOf(addresses string) uint64 {
	first, _, _ := strings.Cut(addresses, "-")
	n, _ := strconv.ParseUint(first, 16, 64)
	return n
}

// held records one file or folder. link is a descriptor that leads to the very file, or "".
func (t *tracer) held(sp *space, name, link string) {
	real, deleted := strings.CutSuffix(name, " (deleted)")
	open := link
	if open == "" {
		open = rootOf(sp.tgid) + real
	}
	f := record.File{Op: record.Open, Path: real, Real: real, Made: t.made[real]}
	if t.ignored(f) {
		return
	}
	info, err := os.Stat(open)
	if deleted { // the name may belong to another file now
		f.Made = err == nil && t.gone[inodeOf(info)]
	}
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
	case f.Made: // see content
	case info.Size() > maxHashed:
		sum = failed(fmt.Errorf("%s is over %d MB and was not hashed", real, maxHashed>>20))
	default:
		h, err := os.OpenFile(open, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			sum = failed(fmt.Errorf("hash %s: %w", real, err))
		} else {
			sum = t.files.sum(h, real)
		}
	}
	sp.proc.File(f, sum)
	if !deleted {
		for _, g := range t.through[real] {
			g.Op = f.Op
			sp.proc.File(g, sum)
		}
	}
}
