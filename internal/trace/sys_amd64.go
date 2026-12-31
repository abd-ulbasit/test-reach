//go:build linux

package trace

var syscalls = map[uint64]call{
	2: atf("open", kOpen, -1, 0, 1), 257: atf("openat", kOpen, 0, 1, 2), 437: atf("openat2", kOpen2, 0, 1, 2),
	85: plain("creat", kCreat, 0), 4: plain("stat", kStat, 0), 6: plain("lstat", kLstat, 0),
	262: atf("newfstatat", kStatAt, 0, 1, 3), 332: atf("statx", kStatAt, 0, 1, 2),
	21: plain("access", kStat, 0), 269: at("faccessat", kStat, 0, 1), 439: atf("faccessat2", kStatAt, 0, 1, 3),
	80: plain("chdir", kStat, 0), 137: plain("statfs", kStat, 0), 191: plain("getxattr", kStat, 0), 192: plain("lgetxattr", kLstat, 0),
	303: atf("name_to_handle_at", kStat, 0, 1, -1),
	89:  plain("readlink", kLink, 0), 267: at("readlinkat", kLink, 0, 1),
	78: at("getdents", kList, 0, -1), 217: at("getdents64", kList, 0, -1),
	59: plain("execve", kExec, 0), 322: atf("execveat", kExec, 0, 1, 4),
	42: at("connect", kConnect, 0, -1), 44: at("sendto", kSendto, 0, -1),
	46: at("sendmsg", kSendmsg, 0, -1), 307: at("sendmmsg", kSendmmsg, 0, -1), 50: at("listen", kListen, 0, -1),
	82: two("rename", kRename, -1, 0, -1, 1), 264: two("renameat", kRename, 0, 1, 2, 3),
	316: two("renameat2", kRename, 0, 1, 2, 3), 86: two("link", kHard, -1, 0, -1, 1),
	265: two("linkat", kHard, 0, 1, 2, 3), 88: two("symlink", kSymlink, -1, 0, -1, 1),
	266: two("symlinkat", kSymlink, -1, 0, 1, 2), 87: plain("unlink", kRemove, 0), 263: at("unlinkat", kRemove, 0, 1),
	84: plain("rmdir", kRemove, 0), 83: plain("mkdir", kMkdir, 0), 258: at("mkdirat", kMkdir, 0, 1),
	76: plain("truncate", kChange, 0), 56: at("clone", kClone, -1, -1),
	425: strange("io_uring_setup"), 304: strange("open_by_handle_at"), 101: strange("ptrace"),
	310: strange("process_vm_readv"), 311: strange("process_vm_writev"), 165: strange("mount"),
	429: strange("move_mount"), 428: strange("open_tree"), 155: strange("pivot_root"), 161: strange("chroot"),
	272: strange("unshare"), 308: strange("setns"), 29: strange("shmget"), 30: strange("shmat"),
	254: plain("inotify_add_watch", kWatch, 1),
	188: plain("setxattr", kStat, 0), 189: plain("lsetxattr", kLstat, 0), 194: plain("listxattr", kStat, 0), 195: plain("llistxattr", kLstat, 0),
	197: plain("removexattr", kStat, 0), 198: plain("lremovexattr", kLstat, 0), 133: plain("mknod", kMkdir, 0), 259: at("mknodat", kMkdir, 0, 1),
	90: plain("chmod", kStat, 0), 268: at("fchmodat", kStat, 0, 1), 452: atf("fchmodat2", kStatAt, 0, 1, 3),
	92: plain("chown", kStat, 0), 94: plain("lchown", kLstat, 0), 260: atf("fchownat", kStatAt, 0, 1, 4),
	132: plain("utime", kStat, 0), 235: plain("utimes", kStat, 0), 261: at("futimesat", kStat, 0, 1), 280: atf("utimensat", kStatAt, 0, 1, 3),
	438: strange("pidfd_getfd"), 240: strange("mq_open"), 68: strange("msgget"),
	64: strange("semget"), 250: strange("keyctl"), 249: strange("request_key"), 103: strange("syslog"),
}

// harmless are the calls that tell a program nothing which this recorder must note: they work on
// memory, on time, on the process itself or on a descriptor that a noted call gave it.
var harmless = append([][2]uint64{
	{0, 1}, {3, 3}, {5, 5}, {7, 20}, {22, 28}, {32, 41}, {43, 43}, {45, 45}, {47, 49}, {51, 55}, {57, 58}, {60, 63}, {67, 67},
	{72, 75}, {77, 77}, {79, 79}, {81, 81}, {91, 91}, {93, 93}, {95, 100}, {102, 102}, {104, 131}, {135, 135}, {138, 138},
	{140, 154}, {157, 158}, {160, 160}, {162, 162}, {186, 187}, {190, 190}, {193, 193}, {196, 196}, {199, 211}, {213, 213},
	{216, 216}, {218, 219}, {221, 226}, {228, 234}, {237, 239}, {247, 247}, {251, 253}, {255, 255}, {270, 271}, {273, 278},
	{281, 297}, {299, 299}, {302, 302}, {306, 306}, {309, 309}, {314, 315}, {317, 319}, {323, 331}, {333, 334},
}, harmlessNew...)
