#include "textflag.h"

// The first door is two bytes: XORL AX, AX. The second begins behind it.
TEXT ·twoDoors(SB),NOSPLIT|NOFRAME,$0-8
	XORL AX, AX
	MOVQ $2, ret+0(FP)
	RET

TEXT ·second(SB),NOSPLIT,$8-8
	LEAQ ·twoDoors(SB), AX
	ADDQ $2, AX
	CALL AX
	MOVQ 0(SP), AX
	MOVQ AX, ret+0(FP)
	RET
