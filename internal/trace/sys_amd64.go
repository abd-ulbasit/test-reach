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
	254: plain("inotify_add_watch", kStat, 1), // a change during the run comes from the run
}
