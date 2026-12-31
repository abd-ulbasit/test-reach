//go:build linux && (arm64 || amd64)

package trace

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"

	"testreach/internal/record"
	"testreach/internal/trace/book"
	"testreach/internal/trace/walk"
)

type pendingFile struct {
	f   record.File
	sum book.Sum
}

// made is what recorded processes created: reading it back is not reading an input.
type made map[string]bool

func (m made) forget(p string) {
	delete(m, p)
	for k := range m {
		if strings.HasPrefix(k, p+"/") {
			delete(m, k)
		}
	}
}

func rootOf(tid int) string { return "/proc/" + strconv.Itoa(tid) + "/root" }

// look follows name, as thread tid sees it, and returns the entry to record.
func (t *tracer) look(tid int, op record.Op, name string, follow bool) (walk.Result, record.File, error) {
	res, err := walk.Walk(rootOf(tid), name, strconv.Itoa(tid), follow)
	f := record.File{Op: op, Path: name, Real: res.Real, Missing: res.Missing, Made: t.made[res.Real]}
	for _, l := range res.Links {
		f.Links = append(f.Links, record.Link{Path: l.Path, Target: l.Target, Made: t.made[l.Path]})
	}
	return res, f, err
}

func (t *tracer) ignored(f record.File) bool {
	under := func(p string) bool {
		for _, pre := range append([]string{"/proc", "/sys", "/dev", path.Dir(t.sock)}, t.opts.Ignore...) {
			pre = strings.TrimSuffix(pre, "/")
			if p == pre || strings.HasPrefix(p, pre+"/") {
				return true
			}
		}
		return false
	}
	if f.Path == "/proc/self/exe" {
		return false
	}
	// A link out of an ignored place into one that counts is still an input.
	return under(f.Path) && (len(f.Links) == 0 || under(f.Real))
}

// file records one path. content is set for a plain file that is opened or run.
func (t *tracer) file(sp *space, tid int, op record.Op, name string, follow bool) *pendingFile {
	res, f, err := t.look(tid, op, name, follow)
	if err != nil {
		sp.proc.Stick("%s %s: %v", op, name, err)
		return nil
	}
	if t.ignored(f) {
		return nil
	}
	var sum book.Sum
	if (op == record.Open && !f.Made || op == record.Exec) && !f.Missing && res.Info.Mode().IsRegular() {
		sum = t.content(tid, f, res.Info)
	}
	sp.proc.File(f, sum)
	return &pendingFile{f, sum}
}

// content is not asked for a file that the run made itself: it follows from what its writer used,
// and a database that is being written changes while we read it.
func (t *tracer) content(tid int, f record.File, info fs.FileInfo) book.Sum {
	if info.Size() > maxHashed {
		return failed(fmt.Errorf("%s is over %d MB and was not hashed", f.Real, maxHashed>>20))
	}
	h, err := os.OpenFile(rootOf(tid)+f.Real, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return failed(fmt.Errorf("hash %s: %w", f.Real, err))
	}
	return t.files.sum(h, f.Real)
}

// open records an open call, before it happens.
func (t *tracer) open(sp *space, tid int, name string, flags uint64) {
	const oPath = 0x200000
	noFollow := flags&syscall.O_NOFOLLOW != 0 || flags&(syscall.O_CREAT|syscall.O_EXCL) == syscall.O_CREAT|syscall.O_EXCL
	if flags&oPath != 0 {
		t.file(sp, tid, record.Stat, name, !noFollow)
		return
	}
	res, f, err := t.look(tid, record.Open, name, !noFollow)
	if err != nil {
		sp.proc.Stick("open %s: %v", name, err)
		return
	}
	if t.ignored(f) {
		return
	}
	mode := flags & syscall.O_ACCMODE
	creates := flags&syscall.O_CREAT != 0 && f.Missing
	trunc := flags&syscall.O_TRUNC != 0 && !f.Missing
	writes := mode != syscall.O_RDONLY || creates || trunc
	entry := func(op record.Op, sum book.Sum) {
		g := f
		g.Op = op
		sp.proc.File(g, sum)
	}
	switch {
	case f.Missing && !creates:
		entry(record.Open, nil)
		return
	case creates:
		if flags&syscall.O_TRUNC == 0 {
			entry(record.Stat, nil) // it looked whether the file was there
		}
	case trunc:
	case mode != syscall.O_WRONLY:
		var sum book.Sum
		if res.Info.Mode().IsRegular() && !f.Made {
			sum = t.content(tid, f, res.Info)
		}
		entry(record.Open, sum)
	default:
		entry(record.Stat, nil) // writing into a file that has to be there
	}
	if writes {
		entry(record.Write, nil)
		t.written[f.Real] = true
		if creates || trunc {
			t.made[f.Real] = true
		}
	}
}
