#include "textflag.h"

TEXT ·addAsm(SB),NOSPLIT,$0-24
	MOVD a+0(FP), R0
	MOVD b+8(FP), R1
	ADD R1, R0
	MOVD R0, ret+16(FP)
	RET

TEXT ·unused(SB),NOSPLIT,$0-8
	MOVD $1, R0
	MOVD R0, ret+0(FP)
	RET
