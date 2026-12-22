//go:build windows && amd64 && !purego

#include "textflag.h"

// 三个符号均由 pixels_windows_amd64.syso 提供。
TEXT ·orbitConvertAddr(SB), NOSPLIT, $0-8
    LEAQ orbit_convert(SB), AX
    MOVQ AX, ret+0(FP)
    RET

TEXT ·orbitShadeAddr(SB), NOSPLIT, $0-8
    LEAQ orbit_shade(SB), AX
    MOVQ AX, ret+0(FP)
    RET

TEXT ·orbitPanelAddr(SB), NOSPLIT, $0-8
    LEAQ orbit_panel(SB), AX
    MOVQ AX, ret+0(FP)
    RET
