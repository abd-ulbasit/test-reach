//go:build linux && (arm64 || amd64)

package trace

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	retAllow      = 0x7fff0000
	retTrace      = 0x7ff00000
	foreignCall   = 1 // data of a stop for a system call in another processor mode
	cloneUntraced = 0x00800000
)

// filter stops the program for the calls the recorder reads, and for each one that nobody has
// called harmless: a call that is new to us must give a warning.
func filter() []syscall.SockFilter {
	ld := func(off uint32) syscall.SockFilter { return syscall.SockFilter{Code: 0x20, K: off} }
	jump := func(code uint16, k uint32, t, f uint8) syscall.SockFilter {
		return syscall.SockFilter{Code: code, K: k, Jt: t, Jf: f}
	}
	jeq := func(k uint32, t, f uint8) syscall.SockFilter { return jump(0x15, k, t, f) }
	ret := func(k uint32) syscall.SockFilter { return syscall.SockFilter{Code: 0x06, K: k} }
	const arg0, arg4lo, arg4hi = 16, 48, 52
	p := []syscall.SockFilter{ld(4), jeq(auditArch, 1, 0), ret(retTrace | foreignCall), ld(0)}
	if x32Bit != 0 {
		p = append(p, jump(0x35, x32Bit, 0, 1), ret(retTrace|foreignCall))
	}
	for _, nr := range tracedNumbers() {
		switch syscalls[nr].kind {
		case kSendto: // only with an address
			p = append(p, jeq(uint32(nr), 0, 6), ld(arg4lo), jeq(0, 0, 2), ld(arg4hi), jeq(0, 1, 0), ret(retTrace), ret(retAllow))
		case kClone: // only when it would escape
			p = append(p, jeq(uint32(nr), 0, 4), ld(arg0), jump(0x45, cloneUntraced, 0, 1), ret(retTrace), ret(retAllow))
		default:
			p = append(p, jeq(uint32(nr), 0, 1), ret(retTrace))
		}
	}
	for _, r := range harmless {
		p = append(p, jump(0x35, uint32(r[0]), 0, 2), jump(0x25, uint32(r[1]), 1, 0), ret(retAllow))
	}
	return append(p, ret(retTrace))
}

// installFilter puts the filter on the calling thread. Children and exec keep it.
func installFilter() error {
	f := filter()
	prog := syscall.SockFprog{Len: uint16(len(f)), Filter: &f[0]}
	const setSeccomp, modeFilter, setNoNewPrivs = 22, 2, 38
	set := func() syscall.Errno {
		_, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, setSeccomp, modeFilter, uintptr(unsafe.Pointer(&prog)))
		return e
	}
	e := set()
	if e == syscall.EACCES { // not privileged: give up gaining privileges first
		syscall.RawSyscall(syscall.SYS_PRCTL, setNoNewPrivs, 1, 0)
		e = set()
	}
	if e != 0 {
		return fmt.Errorf("install system call filter: %w", e)
	}
	return nil
}
