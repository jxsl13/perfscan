#include "textflag.h"

// Positive: 16 groups, each with a fixed two-iteration inner loop.
TEXT ·nested(SB), NOSPLIT, $0-24
 MOVD ptr+0(FP), R6
 MOVD n+8(FP), R5
 MOVD $0, R9
outer:
 MOVD $2, R7
inner:
 MOVHU (R6), R8
 ADD $2, R6, R6
 ADD R8, R9, R9
 SUBS $1, R7, R7
 BNE inner
 SUBS $1, R5, R5
 BNE outer
 MOVD R9, ret+16(FP)
 RET

// Positive: a literal three-trip loop that runs once per call.
TEXT ·once(SB), NOSPLIT, $0-16
 MOVD ptr+0(FP), R6
 MOVD $0, R9
 MOVD $3, R7
loop:
 MOVBU (R6), R8
 ADD $1, R6, R6
 ADD R8, R9, R9
 SUBS $1, R7, R7
 BNE loop
 MOVD R9, ret+8(FP)
 RET

// Negative: 2 x 33 instructions exceeds the expansion cap.
TEXT ·large(SB), NOSPLIT, $0-16
 MOVD $2, R7
loop:
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 ADD $1, R9, R9
 SUBS $1, R7, R7
 BNE loop
 MOVD R9, ret+8(FP)
 RET

// Negative: the body reads the counter, so copies are not identical.
TEXT ·counterUsed(SB), NOSPLIT, $0-16
 MOVD ptr+0(FP), R6
 MOVD $2, R7
loop:
 MOVBU (R6)(R7), R8
 ADD R8, R9, R9
 SUBS $1, R7, R7
 BNE loop
 MOVD R9, ret+8(FP)
 RET

// Negative: a variable exit inside the body.
TEXT ·innerBranch(SB), NOSPLIT, $0-16
 MOVD ptr+0(FP), R6
 MOVD $2, R7
loop:
 MOVBU (R6), R8
 CBZ R8, done
 ADD R8, R9, R9
 SUBS $1, R7, R7
 BNE loop
done:
 MOVD R9, ret+8(FP)
 RET

// Negative: trip counts above four are outside the rule.
TEXT ·fiveTrips(SB), NOSPLIT, $0-16
 MOVD ptr+0(FP), R6
 MOVD $5, R7
loop:
 MOVBU (R6), R8
 ADD R8, R9, R9
 SUBS $1, R7, R7
 BNE loop
 MOVD R9, ret+8(FP)
 RET

// Negative: calls are barriers.
TEXT ·call(SB), NOSPLIT, $0-16
 MOVD $2, R7
loop:
 CALL ·helper(SB)
 SUBS $1, R7, R7
 BNE loop
 RET

// Negative: the Go declaration has a body, so this TEXT is not its owner.
TEXT ·withBody(SB), NOSPLIT, $0-16
 MOVD $2, R7
loop:
 ADD $1, R9, R9
 SUBS $1, R7, R7
 BNE loop
 RET
