//go:build linux && (arm64 || amd64)

package trace

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

const (
	ptraceGetRegSet  = 0x4204
	ptraceSetRegSet  = 0x4205
	ptraceSeize      = 0x4206
	ptraceInterrupt  = 0x4207
	ptraceListen     = 0x4208
	ptraceGetSigInfo = 0x4202
	oTraceSeccomp    = 0x80
	oExitKill        = 0x100000
	eventSeccomp     = 7
	eventStop        = 0x80
	ntPrstatus       = 1
)

// ptrace is for requests whose arguments are plain numbers.
func ptrace(req, tid int, addr, data uintptr) error {
	_, _, e := syscall.Syscall6(syscall.SYS_PTRACE, uintptr(req), uintptr(tid), addr, data, 0, 0)
	if e != 0 {
		return e
	}
	return nil
}

// ptraceInto is for requests where the kernel reads or writes our memory. The address must
// stay a pointer until the system call itself: a number made from it earlier goes stale when
// the stack moves, and the answer is lost without an error.
func ptraceInto(req, tid int, addr uintptr, data unsafe.Pointer) error {
	_, _, e := syscall.Syscall6(syscall.SYS_PTRACE, uintptr(req), uintptr(tid), addr, uintptr(data), 0, 0)
	if e != 0 {
		return e
	}
	return nil
}

func regs(req, tid int, r *syscall.PtraceRegs) error {
	v := syscall.Iovec{Base: (*byte)(unsafe.Pointer(r)), Len: uint64(unsafe.Sizeof(*r))}
	return ptraceInto(req, tid, ntPrstatus, unsafe.Pointer(&v))
}

func eventMsg(tid int) (int, error) {
	m, err := syscall.PtraceGetEventMsg(tid)
	return int(m), err
}

// sigCode tells a trap instruction (above 0) from a signal somebody sent (0 or below).
func sigCode(tid int) (int32, error) {
	var si [128]byte
	err := ptraceInto(ptraceGetSigInfo, tid, 0, unsafe.Pointer(&si[0]))
	return int32(binary.LittleEndian.Uint32(si[8:])), err
}

// read fills b from the program's memory and reports how much could be read.
func read(mem *os.File, addr uint64, b []byte) (int, error) {
	n, err := mem.ReadAt(b, int64(addr))
	if err != nil {
		err = fmt.Errorf("read memory at %#x: %w", addr, err)
	}
	return n, err
}

func load(mem *os.File, addr uint64) (uint64, error) {
	var b [8]byte
	_, err := read(mem, addr, b[:])
	return binary.LittleEndian.Uint64(b[:]), err
}

func store(mem *os.File, addr, v uint64) error {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	if _, err := mem.WriteAt(b[:], int64(addr)); err != nil {
		return fmt.Errorf("write memory at %#x: %w", addr, err)
	}
	return nil
}

// cString reads a path. It stops at the end of readable memory.
func cString(mem *os.File, addr uint64) (string, error) {
	var out []byte
	for len(out) < 4096 {
		b := make([]byte, 256-int(addr%256))
		n, err := read(mem, addr, b)
		if i := bytes.IndexByte(b[:n], 0); i >= 0 {
			return string(append(out, b[:i]...)), nil
		}
		if err != nil {
			return "", err
		}
		out, addr = append(out, b...), addr+uint64(n)
	}
	return "", fmt.Errorf("name at %#x is longer than 4096 bytes", addr)
}

func openMem(tid int) (*os.File, error) {
	return os.OpenFile("/proc/"+strconv.Itoa(tid)+"/mem", os.O_RDWR, 0)
}

// statusValue reads one number from /proc/TID/status.
func statusValue(tid int, field string, base int) (uint64, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(tid) + "/status")
	if err != nil {
		return 0, false
	}
	_, rest, _ := bytes.Cut(b, []byte("\n"+field+":\t"))
	line, _, _ := bytes.Cut(rest, []byte("\n"))
	n, err := strconv.ParseUint(string(line), base, 64)
	return n, err == nil
}

// status reads a decimal field, 0 if it can not be read.
func status(tid int, field string) int {
	n, _ := statusValue(tid, field, 10)
	return int(n)
}
