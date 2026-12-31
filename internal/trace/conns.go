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

	"testreach/internal/record"
)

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
		if err == syscall.EBADF {
			return nil // the call fails
		}
		if err != nil {
			return fmt.Errorf("its socket could not be looked at: %w", err)
		}
		typ, _ := syscall.GetsockoptInt(s, syscall.SOL_SOCKET, syscall.SO_TYPE)
		syscall.Close(s)
		stream = typ != syscall.SOCK_DGRAM
	}
	if ip == nil {
		return t.reachUnix(sp, tid, addr, stream)
	}
	c := record.Conn{Addr: net.JoinHostPort(ip.String(), addr)}
	if stream && ourHost(ip) {
		who, err := t.net.tcp(tid, ip, addr)
		if err != nil {
			return err
		}
		c.Recorded, c.Nobody = who == recorded, who == nobody && refused(tid, ip, addr)
	}
	sp.proc.Conn(c)
	return nil
}

// reachUnix: the socket may be a file. If it is not there, that is all the program learns.
func (t *tracer) reachUnix(sp *space, tid int, addr string, stream bool) error {
	c := record.Conn{Addr: addr}
	if strings.HasPrefix(addr, "@") {
		if stream {
			who, err := t.net.abstract(tid, addr)
			if err != nil {
				return err
			}
			c.Recorded, c.Nobody = who == recorded, who == nobody
		}
		sp.proc.Conn(c)
		return nil
	}
	if !strings.HasPrefix(addr, "/") {
		addr = cwdJoin(tid, addr)
		c.Addr = addr
	}
	if addr == t.sock {
		return nil
	}
	res, f, err := t.look(tid, record.Stat, addr, true)
	if err != nil {
		return err
	}
	if f.Missing {
		if !t.ignored(f) {
			t.note(sp, f, nil)
		}
		return nil
	}
	c.Recorded = stream && t.net.file(tid, inodeOf(res.Info))
	sp.proc.Conn(c)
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
		return fmt.Errorf("its socket could not be looked at: %w", err)
	}
	defer syscall.Close(s)
	var st syscall.Stat_t
	if err := syscall.Fstat(s, &st); err != nil {
		return fmt.Errorf("fstat of a socket: %w", err)
	}
	t.net.sockets[st.Ino] = true
	bound, err := boundFile(tid, st.Ino)
	if err != nil || bound == "" {
		return err
	}
	if !strings.HasPrefix(bound, "/") {
		bound = cwdJoin(tid, bound)
	}
	res, f, err := t.look(tid, record.Stat, bound, true)
	if err == nil && !f.Missing {
		t.net.files[inodeOf(res.Info)] = st.Ino
	}
	return err
}
