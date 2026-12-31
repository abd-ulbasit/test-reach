// Package isa holds what the recorder must know about the two processors: the trap
// instruction, how to spot a return address, how to run a function's first instruction,
// and where arguments are.
//
// It has no build tags, so both processors can be tested on any machine. If it were wrong,
// a running function could be missed, or a recorded program could compute something else.
package isa

import "fmt"

// Arch is a processor.
type Arch string

const (
	ARM64 Arch = "arm64"
	AMD64 Arch = "amd64"
)

// CPU is the state of one thread. R is numbered as the processor numbers its registers:
// x0..x30 on arm64, rax rcx rdx rbx rsp rbp rsi rdi r8..r15 on amd64.
type CPU struct {
	R      [32]uint64
	SP     uint64
	PC     uint64
	Flags  uint64
	OrigAX uint64 // amd64 only: the system call number
}

// Mem reads and writes 8 bytes of the stopped program.
type Mem struct {
	Load  func(addr uint64) (uint64, error)
	Store func(addr, v uint64) error
}

// Trap is the instruction written over a function's first bytes.
func (a Arch) Trap() []byte {
	if a == ARM64 {
		return []byte{0x00, 0x00, 0x20, 0xd4} // BRK #0
	}
	return []byte{0xcc} // INT3
}

// TrapAddr is where the trap is that stopped a thread with this program counter.
func (a Arch) TrapAddr(pc uint64) uint64 {
	if a == ARM64 {
		return pc
	}
	return pc - 1
}

// IsTrap reports whether code already starts with a trap of its own.
func (a Arch) IsTrap(code []byte) bool {
	if a == ARM64 {
		return len(code) >= 4 && le32(code)&0xffe0001f == 0xd4200000
	}
	return len(code) >= 1 && (code[0] == 0xcc || len(code) >= 2 && code[0] == 0xcd && code[1] == 3)
}

// GReg is the register that holds the running goroutine.
func (a Arch) GReg(c *CPU) uint64 {
	if a == ARM64 {
		return c.R[28]
	}
	return c.R[14]
}

// Arg is the i-th integer argument of a Go function at its entry.
func (a Arch) Arg(c *CPU, i int) uint64 {
	if a == ARM64 {
		return c.R[i]
	}
	return c.R[[]int{0, 3, 1, 7, 6, 8, 9, 10, 11}[i]]
}

// Syscall gives the number and arguments of the system call a thread is about to make.
func (a Arch) Syscall(c *CPU) (uint64, [6]uint64) {
	if a == ARM64 {
		return c.R[8], [6]uint64{c.R[0], c.R[1], c.R[2], c.R[3], c.R[4], c.R[5]}
	}
	return c.OrigAX, [6]uint64{c.R[7], c.R[6], c.R[2], c.R[10], c.R[8], c.R[9]}
}

// AfterCall reports whether the bytes before an address end with a call instruction.
// before holds the up to 8 bytes in front of the address.
func (a Arch) AfterCall(before []byte) bool {
	if a == ARM64 {
		return armCall(before)
	}
	return x86Call(before)
}

// First runs the instruction at the start of code as the thread would, including the
// program counter. An instruction it does not know is an error and changes nothing.
func (a Arch) First(code []byte, at uint64, c *CPU, m Mem) error {
	if a == ARM64 {
		return armStep(code, at, c, m)
	}
	return x86Step(code, at, c, m)
}

// Knows reports whether First can run this instruction.
func (a Arch) Knows(code []byte) bool {
	nothing := Mem{Load: func(uint64) (uint64, error) { return 0, nil }, Store: func(uint64, uint64) error { return nil }}
	return a.First(code, 0, &CPU{}, nothing) == nil
}

func unknown(code []byte) error {
	return fmt.Errorf("unknown first instruction % x", code[:min(len(code), 8)])
}

func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
