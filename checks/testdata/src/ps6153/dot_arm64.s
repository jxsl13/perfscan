#include "textflag.h"

// Positive: each loaded activation vector has one FMLA consumer.
TEXT ·single(SB), NOSPLIT, $0-28
 MOVD x+0(FP), R1
 MOVD w+8(FP), R2
 MOVD n+16(FP), R3
loop:
 VLD1.P 64(R1), [V12.S4, V13.S4, V14.S4, V15.S4]
 VLD1.P 64(R2), [V0.S4, V1.S4, V2.S4, V3.S4]
 VFMLA V12.S4, V0.S4, V20.S4
 VFMLA V13.S4, V1.S4, V21.S4
 VFMLA V14.S4, V2.S4, V22.S4
 VFMLA V15.S4, V3.S4, V23.S4
 SUBS $1, R3, R3
 BNE loop
 RET

// Negative (#846): activations are reused for a second row.
TEXT ·paired(SB), NOSPLIT, $0-36
 MOVD x+0(FP), R1
 MOVD w0+8(FP), R2
 MOVD w1+16(FP), R4
 MOVD n+24(FP), R3
loop:
 VLD1.P 64(R1), [V12.S4, V13.S4, V14.S4, V15.S4]
 VLD1.P 32(R2), [V0.S4, V1.S4]
 VLD1.P 32(R4), [V2.S4, V3.S4]
 VFMLA V12.S4, V0.S4, V20.S4
 VFMLA V13.S4, V1.S4, V21.S4
 VFMLA V12.S4, V2.S4, V24.S4
 VFMLA V13.S4, V3.S4, V25.S4
 SUBS $1, R3, R3
 BNE loop
 RET

// Negative: already interleaved single-register loads.
TEXT ·narrow(SB), NOSPLIT, $0-28
 MOVD x+0(FP), R1
 MOVD w+8(FP), R2
 MOVD n+16(FP), R3
loop:
 VLD1.P 16(R1), [V12.S4]
 VLD1.P 16(R2), [V0.S4]
 VFMLA V12.S4, V0.S4, V20.S4
 SUBS $1, R3, R3
 BNE loop
 RET

// Negative: a loaded vector also feeds a non-FMA instruction.
TEXT ·otherUse(SB), NOSPLIT, $0-28
 MOVD x+0(FP), R1
 MOVD w+8(FP), R2
 MOVD n+16(FP), R3
loop:
 VLD1.P 32(R1), [V12.S4, V13.S4]
 VLD1.P 32(R2), [V0.S4, V1.S4]
 VFMLA V12.S4, V0.S4, V20.S4
 VFMLA V13.S4, V1.S4, V21.S4
 VFADD V12.S4, V22.S4, V22.S4
 SUBS $1, R3, R3
 BNE loop
 RET
