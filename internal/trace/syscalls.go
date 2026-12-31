//go:build linux && (arm64 || amd64)

package trace

import (
	"fmt"
	"os"
	"path"
	"strings"
	"syscall"

	"testreach/internal/record"
	"testreach/internal/trace/walk"
)

const (
	atFDCWD           = -100
	atSymlinkNoFollow = 0x100
	atSymlinkFollow   = 0x400
	atEmptyPath       = 0x1000
)

// syscall records one call the filter stopped, before the kernel does it.
func (t *tracer) syscall(th *thread) {
	sp := th.sp
	var r syscall.PtraceRegs
	data, err := eventMsg(th.tid)
	if err == nil {
		err = regs(ptraceGetRegSet, th.tid, &r)
	}
	if err != nil {
		sp.proc.Stick("a system call could not be read: %v", err)
		return
	}
	cpu := toCPU(&r)
	nr, args := hostArch.Syscall(&cpu)
	if data == foreignCall {
		sp.proc.Stick("system call %d was made in 32 bit mode and is not followed", nr)
		return
	}
	c, ok := syscalls[nr]
	if !ok {
		sp.proc.Stick("used system call %d, which is not followed", nr)
		return
	}
	switch c.kind {
	case kStrange:
		sp.proc.Stick("used %s, which is not followed", c.name)
	case kClone:
		sp.proc.Stick("started a process that can not be traced (CLONE_UNTRACED)")
	case kConnect, kSendto, kSendmsg, kSendmmsg, kListen:
		if sp.proc != nil {
			t.socket(sp, th.tid, c, args)
		}
	case kList:
		t.list(sp, th.tid, int(int32(args[0])))
	default:
		// The helper's own exec of the command still tells which script was run.
		if sp.proc != nil || c.kind == kExec {
			if err := t.paths(th, c, args); err != nil {
				sp.proc.Stick("%s: %v", c.name, err)
			}
		}
	}
}

// name reads the path argument and joins it with its folder. ok is false if the call works
// on an open descriptor instead.
func (t *tracer) name(th *thread, args [6]uint64, dir, at int, emptyOK bool) (string, bool, error) {
	if args[at] == 0 {
		return "", false, nil
	}
	s, err := cString(th.sp.mem, args[at])
	if err != nil || s == "" && emptyOK {
		return "", false, err
	}
	if s == "" {
		return "", false, nil // the kernel refuses it
	}
	if path.IsAbs(s) {
		return s, true, nil
	}
	link := fmt.Sprintf("/proc/%d/cwd", th.tid)
	if dir >= 0 && int32(args[dir]) != atFDCWD {
		link = fmt.Sprintf("/proc/%d/fd/%d", th.tid, int32(args[dir]))
	}
	base, err := os.Readlink(link)
	if os.IsNotExist(err) {
		return "", false, nil // a bad descriptor: the call fails without reading anything
	}
	if err != nil || !path.IsAbs(base) {
		return "", false, fmt.Errorf("folder of %q is unknown: %q %v", s, base, err)
	}
	// Not path.Join: ".." after a link must be resolved by the walk, not here.
	return strings.TrimSuffix(base, "/") + "/" + s, true, nil
}

func (t *tracer) paths(th *thread, c call, args [6]uint64) error {
	sp, tid := th.sp, th.tid
	var flags uint64
	if c.flags >= 0 {
		flags = args[c.flags]
	}
	name, ok, err := t.name(th, args, c.dir, c.path, c.kind == kStatAt && flags&atEmptyPath != 0)
	if !ok || err != nil {
		return err
	}
	if strings.HasPrefix(name, "/proc/") && strings.HasSuffix(name, "/environ") {
		sp.proc.Env(record.EnvRead{Name: "*", Value: "unknown: read through /proc"})
	}
	switch c.kind {
	case kOpen:
		t.open(sp, tid, name, flags)
	case kOpen2:
		how, err := load(sp.mem, args[2])
		if err != nil {
			return err
		}
		const inRoot = 0x10
		if resolve, err := load(sp.mem, args[2]+16); err != nil || resolve&inRoot != 0 {
			return fmt.Errorf("%s was opened with a folder as the root, which is not followed", name)
		}
		t.open(sp, tid, name, how)
	case kCreat:
		t.open(sp, tid, name, syscall.O_CREAT|syscall.O_WRONLY|syscall.O_TRUNC)
	case kStat, kLstat, kStatAt:
		follow := c.kind == kStat || c.kind == kStatAt && flags&atSymlinkNoFollow == 0
		t.file(sp, tid, record.Stat, name, follow)
	case kLink:
		t.file(sp, tid, record.Readlink, name, false)
	case kWatch:
		sp.watched[name] = true
		t.watch(sp, tid, name)
	case kExec:
		th.script = t.file(sp, tid, record.Exec, name, true)
	default:
		return t.change(th, c, args, name)
	}
	return nil
}

// change records the calls that make, move or remove names.
func (t *tracer) change(th *thread, c call, args [6]uint64, name string) error {
	sp, tid := th.sp, th.tid
	switch c.kind {
	case kChange:
		_, _, err := t.write1(sp, tid, name, true)
		return err
	case kMkdir:
		return t.create(sp, tid, name)
	case kRemove:
		res, f, err := t.write1(sp, tid, name, false)
		if err == nil && !f.Missing {
			t.gone[inodeOf(res.Info)] = f.Made
			t.made.forget(f.Real)
		}
		return err
	}
	to, ok, err := t.name(th, args, c.dir2, c.path2, false)
	if !ok || err != nil {
		return err
	}
	if c.kind == kSymlink { // name is the link's text, to is where the link is made
		return t.create(sp, tid, to)
	}
	var flags uint64
	if c.name == "renameat2" {
		flags = args[4]
	}
	return t.rename(sp, tid, c.kind, name, to, flags)
}

// write1 records that a path is written to, made or removed.
func (t *tracer) write1(sp *space, tid int, name string, follow bool) (walk.Result, record.File, error) {
	res, f, err := t.look(tid, record.Write, name, follow)
	if err == nil && !t.ignored(f) {
		sp.proc.File(f, nil)
	}
	return res, f, err
}

// create records a call that makes a name and is refused if there is one: the program then
// learns that it was there, and made nothing.
func (t *tracer) create(sp *space, tid int, name string) error {
	_, f, err := t.look(tid, record.Write, name, false)
	if err != nil {
		return err
	}
	if !f.Missing {
		f.Op = record.Stat
	} else {
		t.made[f.Real] = true
	}
	if !t.ignored(f) {
		sp.proc.File(f, nil)
	}
	return nil
}

// rename also does hard links: both give a file a second name, and a rename takes the first away.
func (t *tracer) rename(sp *space, tid int, k kind, from, to string, flags uint64) error {
	const noReplace, exchange = 1, 2
	if flags&exchange != 0 {
		return fmt.Errorf("two names were exchanged, which is not followed: %s and %s", from, to)
	}
	src := t.file(sp, tid, record.Stat, from, false)
	res, dst, err := t.look(tid, record.Write, to, false)
	if err != nil {
		return err
	}
	if !dst.Missing && (k == kHard || flags&noReplace != 0) {
		dst.Op = record.Stat // refused
	}
	if !t.ignored(dst) {
		sp.proc.File(dst, nil)
	}
	if src == nil || src.f.Missing || dst.Op == record.Stat {
		return nil
	}
	if !dst.Missing {
		t.gone[inodeOf(res.Info)] = dst.Made
	}
	if k == kRename {
		t.write1(sp, tid, from, false)
		t.made.move(src.f.Real, dst.Real)
		t.written.move(src.f.Real, dst.Real)
	} else {
		t.made[dst.Real], t.written[dst.Real] = src.f.Made, t.written[src.f.Real]
	}
	if src.f.Made {
		return nil
	}
	return t.leaves(sp, tid, from)
}

// leaves counts a file as read when it gets another name. Whoever reads it by that name leaves an
// entry that does not say where the content came from. It runs before the call, so the file is
// still there.
func (t *tracer) leaves(sp *space, tid int, from string) error {
	res, f, err := t.look(tid, record.Open, from, false)
	if err != nil {
		return err
	}
	if !f.Missing && res.Info.IsDir() {
		return fmt.Errorf("a folder that was there before the run got another name, and the files in it are not followed: %s", from)
	}
	t.file(sp, tid, record.Open, from, false)
	return nil
}

func (t *tracer) list(sp *space, tid, fd int) {
	if sp.proc == nil {
		return
	}
	name, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%d", tid, fd))
	if os.IsNotExist(err) {
		return
	}
	if err != nil || !path.IsAbs(name) {
		sp.proc.Stick("a folder was listed but its name is unknown: %q %v", name, err)
		return
	}
	t.file(sp, tid, record.List, strings.TrimSuffix(name, " (deleted)"), false)
}

// watch records that a program asked to be told of changes at a path. It learns the names of new
// files in a folder that way, so this counts as listing it.
func (t *tracer) watch(sp *space, tid int, name string) {
	if t.file(sp, tid, record.Stat, name, true) == nil {
		return
	}
	res, f, err := t.look(tid, record.List, name, true)
	if err == nil && !f.Missing && res.Info.IsDir() {
		sp.proc.File(f, nil)
	}
}
