package isa

func armCall(before []byte) bool {
	if len(before) < 4 {
		return false
	}
	in := le32(before[len(before)-4:])
	return in&0xfc000000 == 0x94000000 || in&0xfffffc1f == 0xd63f0000 // BL, BLR
}

// armStep knows the instructions a Go function starts with: load the stack limit from g,
// push the link register, or subtract the frame size.
func armStep(code []byte, at uint64, c *CPU, m Mem) error {
	if len(code) < 4 {
		return unknown(code)
	}
	in := le32(code)
	rd, rn := int(in&31), int(in>>5&31)
	base := func() uint64 {
		if rn == 31 {
			return c.SP
		}
		return c.R[rn]
	}
	switch {
	case in&0xffc00000 == 0xf9400000: // LDR Xt, [Xn, #imm]
		v, err := m.Load(base() + uint64(in>>10&0xfff)*8)
		if err != nil {
			return err
		}
		if rd != 31 {
			c.R[rd] = v
		}
	case in&0xffe00c00 == 0xf8000c00: // STR Xt, [Xn, #simm]!
		imm := int64(in>>12&0x1ff) << 55 >> 55
		addr := base() + uint64(imm)
		var v uint64
		if rd != 31 {
			v = c.R[rd]
		}
		if err := m.Store(addr, v); err != nil {
			return err
		}
		if rn == 31 {
			c.SP = addr
		} else {
			c.R[rn] = addr
		}
	case in&0xff800000 == 0xd1000000: // SUB Xd|SP, Xn|SP, #imm{, LSL #12}
		imm := uint64(in >> 10 & 0xfff)
		if in&(1<<22) != 0 {
			imm <<= 12
		}
		if v := base() - imm; rd == 31 {
			c.SP = v
		} else {
			c.R[rd] = v
		}
	default:
		return unknown(code)
	}
	c.PC = at + 4
	return nil
}
