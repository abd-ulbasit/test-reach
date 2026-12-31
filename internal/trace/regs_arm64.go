//go:build linux

package trace

import (
	"syscall"

	"testreach/internal/trace/isa"
)

const (
	hostArch  = isa.ARM64
	auditArch = 0xc00000b7
	x32Bit    = 0
	sysKcmp   = 272
)

func toCPU(r *syscall.PtraceRegs) (c isa.CPU) {
	copy(c.R[:31], r.Regs[:])
	c.SP, c.PC, c.Flags = r.Sp, r.Pc, r.Pstate
	return c
}

func fromCPU(c *isa.CPU, r *syscall.PtraceRegs) {
	copy(r.Regs[:], c.R[:31])
	r.Sp, r.Pc, r.Pstate = c.SP, c.PC, c.Flags
}

const sysRtSigaction = 134

func setSyscall(c *isa.CPU, nr uint64, a [4]uint64) {
	c.R[8] = nr
	copy(c.R[:4], a[:])
}

// linkRegister is where a function without a frame keeps its way back.
func linkRegister(c *isa.CPU) (uint64, bool) { return c.R[30], true }
