#include "textflag.h"

// The first door is one instruction. The second begins behind it.
TEXT ·twoDoors(SB),NOSPLIT|NOFRAME,$0-8
	MOVD $1, R0
	MOVD $2, R0
	MOVD R0, ret+0(FP)
	RET

TEXT ·second(SB),NOSPLIT,$16-8
	MOVD $·twoDoors(SB), R1
	ADD $4, R1
	CALL (R1)
	MOVD 8(RSP), R0
	MOVD R0, ret+0(FP)
	RET
