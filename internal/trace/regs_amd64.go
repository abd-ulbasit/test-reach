//go:build linux

package trace

import (
	"syscall"

	"testreach/internal/trace/isa"
)

const (
	hostArch  = isa.AMD64
	auditArch = 0xc000003e
	x32Bit    = 0x40000000
	sysKcmp   = 312
)

func toCPU(r *syscall.PtraceRegs) (c isa.CPU) {
	c.R = [32]uint64{r.Rax, r.Rcx, r.Rdx, r.Rbx, r.Rsp, r.Rbp, r.Rsi, r.Rdi,
		r.R8, r.R9, r.R10, r.R11, r.R12, r.R13, r.R14, r.R15}
	c.SP, c.PC, c.Flags, c.OrigAX = r.Rsp, r.Rip, r.Eflags, r.Orig_rax
	return c
}

func fromCPU(c *isa.CPU, r *syscall.PtraceRegs) {
	r.Rax, r.Rcx, r.Rdx, r.Rbx, r.Rbp, r.Rsi, r.Rdi = c.R[0], c.R[1], c.R[2], c.R[3], c.R[5], c.R[6], c.R[7]
	r.R8, r.R9, r.R10, r.R11, r.R12, r.R13, r.R14, r.R15 = c.R[8], c.R[9], c.R[10], c.R[11], c.R[12], c.R[13], c.R[14], c.R[15]
	r.Rsp, r.Rip, r.Eflags = c.SP, c.PC, c.Flags
}

const sysRtSigaction = 13

// The arguments go in rdi, rsi, rdx and r10.
func setSyscall(c *isa.CPU, nr uint64, a [4]uint64) {
	c.R[0], c.R[7], c.R[6], c.R[2], c.R[10] = nr, a[0], a[1], a[2], a[3]
}

func linkRegister(*isa.CPU) (uint64, bool) { return 0, false }
