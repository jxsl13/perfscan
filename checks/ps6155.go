package checks

import (
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6155 = register(&lint.Check{
	ID: "PS6155", Category: "verify", Slug: "arm64-fixed-shuffle-network",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "an ARM64 loop expands packed fields through a long fixed shuffle network",
		Text: `PS6155 inspects package-owned *_arm64.s files joined to a typed,
body-less Go declaration. It reports a loop with at least six constant lane
permutations (VEXT, VZIP1/2, VUZP1/2, VTRN1/2, VREV*), at least two vector
masks (VAND) and at least two vector shifts, and no table lookup (VTBL/VTBX).
That mix is characteristic of expanding a compact packed header into lanes by
extract/zip/shift/mask chains. When the source layout and output lane order
are fixed, a constant table-index vector (VTBL) plus one per-lane shift vector
(VUSHL) and masks can replace the network: owner issue #842 replaced a
VEXT/VZIP-heavy Q4_K header expansion this way.

This complements PS6154 (scalar expansion inside SIMD loops): here the code is
already vectorized but uses a long fixed shuffle chain. Require compile-time
fixed header layout and indexes, avoid table loads that grow the hot memory
footprint without amortization, preserve arithmetic and conversion order, and
validate bit-exactly with a benchmark, because shuffle rewrites are
mapping-sensitive. There is no automatic fix.`,
		Before:      "VEXT $4, V1.B16, V0.B16, V2.B16\nVZIP1 V2.B16, V3.B16, V4.B16\nVUSHR $4, V4.B16, V5.B16\nVAND V31.B16, V5.B16, V5.B16 // ...",
		After:       "VTBL V30.B16, [V0.B16], V2.B16\nVUSHL V29.B16, V2.B16, V2.B16\nVAND V31.B16, V2.B16, V2.B16",
		MeasuredWin: "Owner issue #842 reports Apple M2 Pro Q4_K paired-row kernel: VTBL plus per-lane USHL instead of VEXT/VZIP construction moved the K=2048 leaf median from 499.1 to 482.4 ns/op (1.035x, 7/7 wins, 0 allocations), TinyLlama FFN pair-apply 795.902 to 738.569 us (1.078x) and 64-token decode 1.791947 to 1.729485 s with identical digests. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/842",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6155", Doc: "fixed EXT/ZIP shuffle networks for packed-field expansion", Run: runPS6155},
})

func runPS6155(pass *analysis.Pass) (any, error) {
	arm64Texts(pass, func(text arm64Text) {
		for _, loop := range arm64Loops(text.body) {
			region := text.body[loop[0]+1 : loop[1]]
			permutes, masks, shifts, tables := 0, 0, 0, 0
			var first ps6138Instruction
			for _, instruction := range region {
				op := strings.SplitN(instruction.op, ".", 2)[0]
				switch {
				case op == "VEXT" || op == "VZIP1" || op == "VZIP2" || op == "VUZP1" || op == "VUZP2" || op == "VTRN1" || op == "VTRN2" || strings.HasPrefix(op, "VREV"):
					if permutes == 0 {
						first = instruction
					}
					permutes++
				case op == "VAND" || op == "VBIC":
					masks++
				case op == "VUSHR" || op == "VSHL" || op == "VUSHL" || op == "VSSHR" || op == "VSRI" || op == "VSLI" || op == "VUSHLL" || op == "VSHRN":
					shifts++
				case op == "VTBL" || op == "VTBX":
					tables++
				}
			}
			if permutes < 6 || masks < 2 || shifts < 2 || tables != 0 {
				continue
			}
			pass.Report(analysis.Diagnostic{
				Pos: text.decl.Name.Pos(),
				Message: "ARM64 loop in " + text.name + " expands packed fields through " + strconv.Itoa(permutes) +
					" fixed lane permutations plus shifts and masks; when layout and lane order are fixed, screen a constant VTBL index vector with one per-lane VUSHL shift vector, validated bit-exactly (PS6155 advisory, no automatic fix)",
				Related: []analysis.RelatedInformation{{Pos: text.file.Pos(first.offset), Message: "first fixed permutation"}},
			})
		}
	})
	return nil, nil
}
