package isa

import "testing"

func mem(vals map[uint64]uint64) Mem {
	return Mem{
		Load:  func(a uint64) (uint64, error) { return vals[a], nil },
		Store: func(a, v uint64) error { vals[a] = v; return nil },
	}
}

func TestARM64First(t *testing.T) {
	c := &CPU{SP: 0x8000}
	c.R[28], c.R[30] = 0x1000, 0x42
	vals := map[uint64]uint64{0x1010: 99}
	// MOVD 16(R28), R16
	if err := ARM64.First([]byte{0x90, 0x0b, 0x40, 0xf9}, 0x400, c, mem(vals)); err != nil {
		t.Fatal(err)
	}
	if c.R[16] != 99 || c.PC != 0x404 {
		t.Fatalf("ldr: r16=%d pc=%#x", c.R[16], c.PC)
	}
	// MOVD.W R30, -32(RSP)
	if err := ARM64.First([]byte{0xfe, 0x0f, 0x1e, 0xf8}, 0x400, c, mem(vals)); err != nil {
		t.Fatal(err)
	}
	if c.SP != 0x7fe0 || vals[0x7fe0] != 0x42 {
		t.Fatalf("str: sp=%#x stored=%#x", c.SP, vals[c.SP])
	}
	if ARM64.Knows([]byte{0x00, 0x00, 0x20, 0xd4}) {
		t.Fatal("a trap must not be known")
	}
}

func TestAMD64First(t *testing.T) {
	c := &CPU{SP: 0x8000}
	c.R[14], c.R[5] = 0x1000, 7
	vals := map[uint64]uint64{0x1010: 0x9000}
	// CMPQ SP, 16(R14): SP is below the limit, so "below or equal" must hold.
	if err := AMD64.First([]byte{0x49, 0x3b, 0x66, 0x10}, 0x400, c, mem(vals)); err != nil {
		t.Fatal(err)
	}
	if c.Flags&cf == 0 || c.Flags&zf != 0 || c.PC != 0x404 {
		t.Fatalf("cmp: flags=%#x pc=%#x", c.Flags, c.PC)
	}
	vals[0x1010] = 0x100
	_ = AMD64.First([]byte{0x49, 0x3b, 0x66, 0x10}, 0x400, c, mem(vals))
	if c.Flags&(cf|zf) != 0 {
		t.Fatalf("cmp above: flags=%#x", c.Flags)
	}
	// LEAQ -0x20(SP), R12 and LEAQ -0x1000(SP), R12
	if err := AMD64.First([]byte{0x4c, 0x8d, 0x64, 0x24, 0xe0}, 0x400, c, mem(vals)); err != nil || c.R[12] != 0x7fe0 || c.PC != 0x405 {
		t.Fatalf("lea8: %v r12=%#x", err, c.R[12])
	}
	if err := AMD64.First([]byte{0x4c, 0x8d, 0xa4, 0x24, 0x00, 0xf0, 0xff, 0xff}, 0x400, c, mem(vals)); err != nil || c.R[12] != 0x7000 || c.PC != 0x408 {
		t.Fatalf("lea32: %v r12=%#x", err, c.R[12])
	}
	if err := AMD64.First([]byte{0x55}, 0x400, c, mem(vals)); err != nil || c.SP != 0x7ff8 || vals[0x7ff8] != 7 {
		t.Fatalf("push: %v sp=%#x", err, c.SP)
	}
	if AMD64.Knows([]byte{0x90, 0x90, 0x90}) {
		t.Fatal("nop is not in the list")
	}
	if AMD64.TrapAddr(0x401) != 0x400 {
		t.Fatal("amd64 must rewind one byte")
	}
}

func TestAfterCall(t *testing.T) {
	for _, tc := range []struct {
		a    Arch
		b    []byte
		want bool
	}{
		{ARM64, []byte{0x01, 0x00, 0x00, 0x94}, true},
		{ARM64, []byte{0x00, 0x02, 0x3f, 0xd6}, true},
		{ARM64, []byte{0xc0, 0x03, 0x5f, 0xd6}, false},
		{AMD64, []byte{0x90, 0xe8, 1, 2, 3, 4}, true},
		{AMD64, []byte{0x90, 0x90, 0xff, 0xd0}, true},
		{AMD64, []byte{0x90, 0x90, 0x90, 0x90, 0x90, 0x90}, false},
	} {
		if got := tc.a.AfterCall(tc.b); got != tc.want {
			t.Errorf("%s % x: %v", tc.a, tc.b, got)
		}
	}
}
