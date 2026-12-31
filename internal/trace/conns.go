//go:build linux && (arm64 || amd64)

package trace

import (
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"testreach/internal/record"
)

type listener struct {
	sp   *space
	ip   net.IP // nil for a unix socket
	addr string // port, or socket path
}

// network knows where recorded processes listen.
type network struct{ listeners []listener }

func (n *network) closed(sp *space) {
	n.listeners = slices.DeleteFunc(n.listeners, func(l listener) bool { return l.sp == sp })
}

// heard reports whether a recorded process listens where a stream connection goes.
func (n *network) heard(ip net.IP, addr string) bool {
	for _, l := range n.listeners {
		switch {
		case l.addr != addr || (ip == nil) != (l.ip == nil):
		case ip == nil, l.ip.Equal(ip) && ourHost(ip):
			return true
		case l.ip.IsUnspecified() && ourHost(ip) && (l.ip.To4() == nil || ip.To4() != nil):
			return true
		}
	}
	return false
}

func ourHost(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsUnspecified() {
		return true
	}
	addrs, _ := net.InterfaceAddrs()
	return slices.ContainsFunc(addrs, func(a net.Addr) bool {
		n, ok := a.(*net.IPNet)
		return ok && n.IP.Equal(ip)
	})
}

// dup gets our own descriptor for a socket of a traced process.
func dup(tgid, fd int) (int, error) {
	const pidfdOpen, pidfdGetfd = 434, 438
	p, _, e := syscall.Syscall(pidfdOpen, uintptr(tgid), 0, 0)
	if e != 0 {
		return -1, fmt.Errorf("pidfd_open: %w", e)
	}
	defer syscall.Close(int(p))
	n, _, e := syscall.Syscall(pidfdGetfd, p, uintptr(fd), 0)
	if e != 0 {
		return -1, e
	}
	return int(n), nil
}

// sockName is the address a listening socket is bound to, as the kernel stores it.
func sockName(fd int) ([]byte, error) {
	b := make([]byte, 128)
	n := uint32(len(b))
	_, _, e := syscall.Syscall(syscall.SYS_GETSOCKNAME, uintptr(fd), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	if e != 0 {
		return nil, fmt.Errorf("getsockname: %w", e)
	}
	return b[:min(n, 128)], nil
}

// address reads a socket address. ok is false for kinds that reach no other process.
func address(b []byte) (ip net.IP, addr string, ok bool, err error) {
	if len(b) < 2 {
		return nil, "", false, nil
	}
	switch family := binary.LittleEndian.Uint16(b); family {
	case syscall.AF_INET, syscall.AF_INET6:
		at, n := 4, 4
		if family == syscall.AF_INET6 {
			at, n = 8, 16
		}
		if len(b) < at+n {
			return nil, "", false, nil
		}
		ip = net.IP(slices.Clone(b[at : at+n]))
		if v4 := ip.To4(); v4 != nil {
			ip = v4
		}
		return ip, strconv.Itoa(int(binary.BigEndian.Uint16(b[2:]))), true, nil
	case syscall.AF_UNIX:
		name := string(b[2:])
		if strings.HasPrefix(name, "\x00") {
			return nil, "@" + name[1:], true, nil
		}
		name, _, _ = strings.Cut(name, "\x00")
		return nil, name, name != "", nil
	case syscall.AF_UNSPEC, syscall.AF_NETLINK:
		return nil, "", false, nil
	default:
		return nil, "", false, fmt.Errorf("socket family %d is not followed", family)
	}
}

func (t *tracer) socket(sp *space, tid int, c call, args [6]uint64) {
	fd := int(int32(args[0]))
	var err error
	switch c.kind {
	case kListen:
		err = t.listen(sp, tid, fd)
	case kConnect:
		err = t.reach(sp, tid, fd, args[1], args[2], true)
	case kSendto:
		err = t.reach(sp, tid, fd, args[4], args[5], false)
	case kSendmsg:
		err = t.message(sp, tid, fd, args[1])
	case kSendmmsg:
		for i := range min(args[2], 1024) {
			if err = t.message(sp, tid, fd, args[1]+64*i); err != nil {
				break
			}
		}
	}
	if err != nil {
		sp.proc.Stick("%s: %v", c.name, err)
	}
}

// message looks at the address inside a msghdr: a pointer and, after it, its length.
func (t *tracer) message(sp *space, tid, fd int, hdr uint64) error {
	name, err := load(sp.mem, hdr)
	if err != nil || name == 0 {
		return nil // no address, or the call itself will fail on this memory
	}
	n, err := load(sp.mem, hdr+8)
	if err != nil {
		return nil
	}
	return t.reach(sp, tid, fd, name, uint64(uint32(n)), false)
}

func (t *tracer) reach(sp *space, tid, fd int, at, n uint64, connect bool) error {
	b := make([]byte, min(n, 128))
	if _, err := read(sp.mem, at, b); err != nil {
		return nil // the call fails on this memory
	}
	ip, addr, ok, err := address(b)
	if !ok || err != nil {
		return err
	}
	stream := false
	if connect {
		s, err := dup(sp.tgid, fd)
		if err != nil {
			return nil // a bad descriptor
		}
		typ, _ := syscall.GetsockoptInt(s, syscall.SOL_SOCKET, syscall.SO_TYPE)
		syscall.Close(s)
		stream = typ != syscall.SOCK_DGRAM
	}
	if ip == nil {
		if !strings.HasPrefix(addr, "@") && !strings.HasPrefix(addr, "/") {
			addr = cwdJoin(tid, addr)
		}
		if addr == t.sock {
			return nil
		}
		sp.proc.Conn(record.Conn{Addr: addr, Recorded: stream && t.net.heard(nil, addr)})
		return nil
	}
	sp.proc.Conn(record.Conn{Addr: net.JoinHostPort(ip.String(), addr), Recorded: stream && t.net.heard(ip, addr)})
	return nil
}

func cwdJoin(tid int, name string) string {
	dir, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", tid))
	if err != nil {
		return name
	}
	return strings.TrimSuffix(dir, "/") + "/" + name
}

func (t *tracer) listen(sp *space, tid, fd int) error {
	s, err := dup(sp.tgid, fd)
	if err == syscall.EBADF {
		return nil
	}
	if err != nil {
		return err
	}
	defer syscall.Close(s)
	b, err := sockName(s)
	if err != nil {
		return err
	}
	ip, addr, ok, err := address(b)
	if !ok || err != nil {
		return err
	}
	if ip == nil && !strings.HasPrefix(addr, "@") && !strings.HasPrefix(addr, "/") {
		addr = cwdJoin(tid, addr)
	}
	if addr == "0" {
		return fmt.Errorf("listening on a port that is not chosen yet")
	}
	t.net.listeners = append(t.net.listeners, listener{sp, ip, addr})
	return nil
}
