#include "textflag.h"

TEXT ·addAsm(SB),NOSPLIT,$0-24
	MOVQ a+0(FP), AX
	ADDQ b+8(FP), AX
	MOVQ AX, ret+16(FP)
	RET

TEXT ·unused(SB),NOSPLIT,$0-8
	MOVQ $1, ret+0(FP)
	RET
