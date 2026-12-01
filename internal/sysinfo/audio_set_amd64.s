//go:build windows && amd64

#include "textflag.h"

// func callSetVolumeScalar(fn, iface uintptr, levelBits uint32) uintptr
TEXT ·callSetVolumeScalar(SB), NOSPLIT, $40-32
	MOVQ fn+0(FP), AX
	MOVQ iface+8(FP), CX
	MOVSS levelBits+16(FP), X1
	MOVQ $0, R8
	CALL AX
	MOVQ AX, ret+24(FP)
	RET
