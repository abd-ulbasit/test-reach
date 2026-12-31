//go:build linux

package trace

var syscalls = map[uint64]call{
	56: atf("openat", kOpen, 0, 1, 2), 437: atf("openat2", kOpen2, 0, 1, 2),
	79: atf("newfstatat", kStatAt, 0, 1, 3), 291: atf("statx", kStatAt, 0, 1, 2),
	48: at("faccessat", kStat, 0, 1), 439: atf("faccessat2", kStatAt, 0, 1, 3),
	49: plain("chdir", kStat, 0), 43: plain("statfs", kStat, 0), 8: plain("getxattr", kStat, 0), 9: plain("lgetxattr", kLstat, 0),
	264: atf("name_to_handle_at", kStat, 0, 1, -1),
	78:  at("readlinkat", kLink, 0, 1), 61: at("getdents64", kList, 0, -1),
	221: plain("execve", kExec, 0), 281: atf("execveat", kExec, 0, 1, 4),
	203: at("connect", kConnect, 0, -1), 206: at("sendto", kSendto, 0, -1),
	211: at("sendmsg", kSendmsg, 0, -1), 269: at("sendmmsg", kSendmmsg, 0, -1), 201: at("listen", kListen, 0, -1),
	38: two("renameat", kRename, 0, 1, 2, 3), 276: two("renameat2", kRename, 0, 1, 2, 3),
	37: two("linkat", kHard, 0, 1, 2, 3), 36: two("symlinkat", kSymlink, -1, 0, 1, 2),
	35: at("unlinkat", kRemove, 0, 1), 34: at("mkdirat", kMkdir, 0, 1), 45: plain("truncate", kChange, 0),
	220: at("clone", kClone, -1, -1),
	425: strange("io_uring_setup"), 265: strange("open_by_handle_at"), 117: strange("ptrace"),
	270: strange("process_vm_readv"), 271: strange("process_vm_writev"), 40: strange("mount"),
	429: strange("move_mount"), 428: strange("open_tree"), 41: strange("pivot_root"), 51: strange("chroot"),
	97: strange("unshare"), 268: strange("setns"), 194: strange("shmget"), 196: strange("shmat"),
	27: plain("inotify_add_watch", kStat, 1), // a change during the run comes from the run
}
