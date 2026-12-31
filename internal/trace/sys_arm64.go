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
	27: plain("inotify_add_watch", kWatch, 1),
	5:  plain("setxattr", kStat, 0), 6: plain("lsetxattr", kLstat, 0), 11: plain("listxattr", kStat, 0), 12: plain("llistxattr", kLstat, 0),
	14: plain("removexattr", kStat, 0), 15: plain("lremovexattr", kLstat, 0), 33: at("mknodat", kMkdir, 0, 1),
	53: at("fchmodat", kStat, 0, 1), 452: atf("fchmodat2", kStatAt, 0, 1, 3), 54: atf("fchownat", kStatAt, 0, 1, 4),
	88: atf("utimensat", kStatAt, 0, 1, 3), 438: strange("pidfd_getfd"), 180: strange("mq_open"), 186: strange("msgget"),
	190: strange("semget"), 219: strange("keyctl"), 218: strange("request_key"), 116: strange("syslog"),
}

// harmless are the calls that tell a program nothing which this recorder must note: they work on
// memory, on time, on the process itself or on a descriptor that a noted call gave it.
var harmless = append([][2]uint64{
	{0, 4}, {7, 7}, {10, 10}, {13, 13}, {16, 17}, {19, 26}, {28, 32}, {44, 44}, {46, 47}, {50, 50}, {52, 52}, {55, 55},
	{57, 59}, {62, 77}, {80, 87}, {90, 96}, {98, 103}, {107, 111}, {113, 115}, {118, 141}, {143, 160}, {163, 169},
	{172, 179}, {197, 200}, {202, 202}, {204, 205}, {207, 210}, {212, 216}, {222, 223}, {226, 237}, {240, 240}, {242, 243},
	{260, 261}, {267, 267}, {274, 275}, {277, 279}, {282, 290}, {292, 293},
}, harmlessNew...)
