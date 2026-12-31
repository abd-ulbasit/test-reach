package isa

import "math/bits"

// x86Call accepts E8 rel32 and every length of FF /2. Accepting too much only adds functions.
func x86Call(b []byte) bool {
	n := len(b)
	if n >= 5 && b[n-5] == 0xe8 {
		return true
	}
	for l := 2; l <= 7 && l <= n; l++ {
		if b[n-l] == 0xff && b[n-l+1]>>3&7 == 2 {
			return true
		}
	}
	return false
}

const (
	cf = 1 << 0
	pf = 1 << 2
	af = 1 << 4
	zf = 1 << 6
	sf = 1 << 7
	of = 1 << 11
)

// x86Step knows the instructions a Go function starts with: CMPQ reg, off(reg) against the
// stack limit, LEAQ off(SP), reg for big frames, and PUSHQ BP.
func x86Step(code []byte, at uint64, c *CPU, m Mem) error {
	if len(code) >= 1 && code[0] == 0x55 { // PUSHQ BP
		if err := m.Store(c.SP-8, c.R[5]); err != nil {
			return err
		}
		c.SP -= 8
		c.PC = at + 1
		return nil
	}
	if len(code) < 3 || code[0]&0xf8 != 0x48 {
		return unknown(code)
	}
	rex, op, modrm := code[0], code[1], code[2]
	mod := modrm >> 6
	reg := int(modrm>>3&7) | int(rex&4)<<1
	rm := int(modrm&7) | int(rex&1)<<3
	n := 3
	sib := modrm&7 == 4
	if sib {
		if len(code) < 4 || code[3] != 0x24 || rex&1 != 0 { // only (SP) with no index
			return unknown(code)
		}
		n = 4
	}
	var disp int64
	switch {
	case mod == 1 && len(code) >= n+1:
		disp, n = int64(int8(code[n])), n+1
	case mod == 2 && len(code) >= n+4:
		disp, n = int64(int32(le32(code[n:]))), n+4
	case mod == 0 && modrm&7 != 5:
	default:
		return unknown(code)
	}
	get := func(r int) uint64 {
		if r == 4 {
			return c.SP
		}
		return c.R[r]
	}
	addr := get(rm) + uint64(disp)
	switch {
	case op == 0x3b: // CMPQ
		v, err := m.Load(addr)
		if err != nil {
			return err
		}
		c.Flags = c.Flags&^(cf|pf|af|zf|sf|of) | subFlags(get(reg), v)
	case op == 0x8d && sib && reg != 4: // LEAQ
		c.R[reg] = addr
	default:
		return unknown(code)
	}
	c.PC = at + uint64(n)
	return nil
}

// subFlags are the flags after a - b.
func subFlags(a, b uint64) (f uint64) {
	r := a - b
	if a < b {
		f |= cf
	}
	if bits.OnesCount8(uint8(r))%2 == 0 {
		f |= pf
	}
	if (a^b^r)&0x10 != 0 {
		f |= af
	}
	if r == 0 {
		f |= zf
	}
	if r>>63 != 0 {
		f |= sf
	}
	if ((a^b)&(a^r))>>63 != 0 {
		f |= of
	}
	return f
}
