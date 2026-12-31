package main

import (
	"net"
	"syscall"
	"unsafe"
)

const (
	cwd                                          = ^uintptr(99) // -100
	sysFaccessat2, sysOpenat2, sysFchmodat2      = 439, 437, 452
	sysIoUringSetup, sysStatmount, renameNoFlags = 425, 457, 0
)

func ptr(s string) uintptr {
	p, err := syscall.BytePtrFromString(s)
	must(err)
	return uintptr(unsafe.Pointer(p))
}

// calls makes each system call that takes a name on a file of its own in dir. Many of them
// fail, which does not matter: the program asked about the file.
func calls(dir string) string {
	p := func(name string) string { return dir + "/" + name }
	var buf [512]byte
	at := uintptr(unsafe.Pointer(&buf[0]))
	syscall.Syscall(syscall.SYS_FACCESSAT, cwd, ptr(p("faccessat")), 4)
	syscall.Syscall6(sysFaccessat2, cwd, ptr(p("faccessat2")), 4, 0, 0, 0)
	syscall.Syscall6(sysStatx, cwd, ptr(p("statx")), 0, 0x7ff, at, 0)
	how := struct{ flags, mode, resolve uint64 }{flags: syscall.O_CLOEXEC}
	syscall.Syscall6(sysOpenat2, cwd, ptr(p("openat2")), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	syscall.Link(p("linkat"), p("linkat.new"))
	syscall.Truncate(p("truncate"), 1)
	must(syscall.Chdir(p("chdir")))
	var fs syscall.Statfs_t
	syscall.Statfs(p("statfs"), &fs)
	syscall.Getxattr(p("getxattr"), "user.x", buf[:])
	syscall.Setxattr(p("setxattr"), "user.x", buf[:1], 0)
	syscall.Syscall6(syscall.SYS_LSETXATTR, ptr(p("lsetxattr")), ptr("user.x"), at, 1, 0, 0)
	syscall.Listxattr(p("listxattr"), buf[:])
	syscall.Removexattr(p("removexattr"), "user.x")
	syscall.Mknod(p("mknodat"), syscall.S_IFIFO|0o600, 0)
	syscall.Chmod(p("fchmodat"), 0o600)
	syscall.Syscall6(sysFchmodat2, cwd, ptr(p("fchmodat2")), 0o600, 0, 0, 0)
	syscall.Fchownat(-100, p("fchownat"), -1, -1, 0)
	syscall.UtimesNano(p("utimensat"), []syscall.Timespec{{Sec: 1}, {Sec: 1}})
	syscall.Syscall6(sysRenameat2, cwd, ptr(p("renameat2")), cwd, ptr(p("renameat2.new")), renameNoFlags, 0)
	in, err := syscall.InotifyInit1(syscall.IN_CLOEXEC)
	must(err)
	syscall.InotifyAddWatch(in, p("inotify"), syscall.IN_CREATE)
	send()
	// The last one: the script takes the place of this program.
	argv := []uintptr{ptr(p("execveat")), 0}
	env := []uintptr{0}
	syscall.Write(1, []byte("result called\n"))
	syscall.Syscall6(sysExecveat, cwd, argv[0], uintptr(unsafe.Pointer(&argv[0])), uintptr(unsafe.Pointer(&env[0])), 0, 0)
	return "execveat failed"
}

// send sends to two ports on which nobody listens, with the two calls that take a list.
func send() {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	must(err)
	_, _, err = c.WriteMsgUDP([]byte("x"), nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7001})
	must(err)
	raw, err := c.SyscallConn()
	must(err)
	to := syscall.RawSockaddrInet4{Family: syscall.AF_INET, Addr: [4]byte{127, 0, 0, 1}}
	to.Port = 7002>>8 | 7002&0xff<<8
	many := struct {
		hdr syscall.Msghdr
		n   uint32
	}{hdr: syscall.Msghdr{Name: (*byte)(unsafe.Pointer(&to)), Namelen: uint32(unsafe.Sizeof(to))}}
	raw.Control(func(fd uintptr) {
		syscall.Syscall6(sysSendmmsg, fd, uintptr(unsafe.Pointer(&many)), 1, 0, 0, 0)
	})
}
