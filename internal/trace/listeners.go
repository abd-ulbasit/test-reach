//go:build linux && (arm64 || amd64)

package trace

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// network knows on which sockets recorded processes listen. A socket is known by its inode, not
// by its address or by the process that opened it: a server goes to the background and another
// process has the socket then, or it gives the port back and somebody else takes it.
type network struct {
	sockets map[uint64]bool
	files   map[inode]uint64 // the file of a unix socket -> that socket
}

// who listens at an address. The zero value is the one that makes a test run.
type who int

const (
	outsider who = iota
	recorded
	nobody
)

// tcp tells who listens at an address of this machine. If several sockets could take the
// connection, all of them must be recorded.
func (n *network) tcp(tid int, ip net.IP, port string) (who, error) {
	found := nobody
	for _, table := range []string{"tcp", "tcp6"} {
		rows, err := sockets(tid, table)
		if err != nil {
			return outsider, err
		}
		for _, r := range rows {
			const listening = "0A" // column 3 is the state, 9 the inode
			if len(r) < 10 || r[3] != listening || !takes(r[1], ip, port) {
				continue
			}
			ino, err := strconv.ParseUint(r[9], 10, 64)
			if err != nil || !n.sockets[ino] {
				return outsider, nil
			}
			found = recorded
		}
	}
	return found, nil
}

// takes reports whether a socket bound to local, written as the kernel does, may get what is sent
// to ip and port. If local can not be read it may.
func takes(local string, ip net.IP, port string) bool {
	addr, p, _ := strings.Cut(local, ":")
	n, err := strconv.ParseUint(p, 16, 16)
	b, err2 := hex.DecodeString(addr)
	if err != nil || err2 != nil || len(b) != 4 && len(b) != 16 {
		return true
	}
	if strconv.FormatUint(n, 10) != port {
		return false
	}
	for i := 0; i < len(b); i += 4 { // each group of four bytes is one little endian number
		slices.Reverse(b[i : i+4])
	}
	at := net.IP(b)
	return at.IsUnspecified() || ip.IsUnspecified() || at.Equal(ip)
}

// abstract tells who listens at a unix socket that has a name and no file.
func (n *network) abstract(tid int, name string) (who, error) {
	rows, err := sockets(tid, "unix")
	if err != nil {
		return outsider, err
	}
	found := nobody
	for _, r := range rows {
		ino, bound, listens := unixRow(r)
		if !listens || bound != strings.ReplaceAll(name, "\x00", "@") {
			continue
		}
		if !n.sockets[ino] {
			return outsider, nil
		}
		found = recorded
	}
	return found, nil
}

// file reports whether a recorded process still listens at the socket with this file.
func (n *network) file(tid int, id inode) bool {
	want, ok := n.files[id]
	if !ok {
		return false
	}
	rows, err := sockets(tid, "unix")
	return err == nil && slices.ContainsFunc(rows, func(r []string) bool {
		ino, _, listens := unixRow(r)
		return listens && ino == want
	})
}

// boundFile is the path that a unix socket was bound to, or "".
func boundFile(tid int, socket uint64) (string, error) {
	rows, err := sockets(tid, "unix")
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		if ino, bound, _ := unixRow(r); ino == socket && !strings.HasPrefix(bound, "@") {
			return bound, nil
		}
	}
	return "", nil // not a unix socket
}

func unixRow(r []string) (ino uint64, bound string, listens bool) {
	if len(r) < 7 {
		return 0, "", false
	}
	const acceptsConnections = 0x10000
	flags, _ := strconv.ParseUint(r[3], 16, 64)
	ino, _ = strconv.ParseUint(r[6], 10, 64)
	return ino, strings.Join(r[7:], " "), flags&acceptsConnections != 0
}

// sockets reads one of the kernel's tables of sockets, as the process sees it.
func sockets(tid int, table string) (rows [][]string, err error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/net/%s", tid, table))
	if errors.Is(err, os.ErrNotExist) && table == "tcp6" {
		return nil, nil // a kernel without it
	}
	if err != nil {
		return nil, fmt.Errorf("list of sockets: %w", err)
	}
	for line := range strings.Lines(string(b)) {
		rows = append(rows, strings.Fields(line))
	}
	return rows, nil
}

// refused makes sure that really nobody answers. The kernel may be told to send what goes to a
// port of this machine elsewhere, as Kubernetes does, and then no socket shows it.
func refused(tid int, ip net.IP, port string) bool {
	own, err := os.Readlink("/proc/self/ns/net")
	its, err2 := os.Readlink(fmt.Sprintf("/proc/%d/ns/net", tid))
	if err != nil || err2 != nil || own != its {
		return false
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), port), time.Second)
	if err == nil {
		c.Close()
	}
	return errors.Is(err, syscall.ECONNREFUSED)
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
