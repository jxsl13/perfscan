package checks

import (
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6152 = register(&lint.Check{
	ID: "PS6152", Category: "verify", Slug: "arm64-vbit-masked-insert",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "an ARM64 assembly loop merges with VBIT under a loop-invariant mask",
		Text: `PS6152 inspects package-owned *_arm64.s files joined to a typed,
body-less Go declaration and reports VBIT instructions inside a loop whose mask
operand (the first operand in Go syntax) is not written anywhere in that loop.
Such a VBIT is equivalent to a constant-mask VAND plus VORR merge. Owner issue
#844 measured the nominally shorter VBIT form 3.29% slower than VAND+VORR on
Apple M2 Pro, because execution-port and latency behavior is
microarchitecture specific.

The diagnostic is a hardware-scoped benchmark prompt, not a rewrite: compare
both forms on every target core you ship for, keep whichever wins, and record
the reason in a //perfscan:ignore PS6152 suppression when VBIT stays. Masks
written in the loop, VBIT outside loops and unparsed operands stay silent.
There is no automatic fix.`,
		Before:      "VBIT V30.B16, V5.B16, V4.B16 // mask V30 loop-invariant",
		After:       "VAND V30.B16, V5.B16, V5.B16\nVORR V5.B16, V4.B16, V4.B16 // benchmark both on the target core",
		MeasuredWin: "Owner issue #844 reports Apple M2 Pro Q6_K fused row dot, K=4096, eight alternating fresh-process pairs: VAND+VORR median 459.1 ns/op versus VBIT 474.2 ns/op (0.968x, candidate wins 2/7), 0 allocations. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/844",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6152", Doc: "ARM64 VBIT with loop-invariant mask", Run: runPS6152},
})

func runPS6152(pass *analysis.Pass) (any, error) {
	arm64Texts(pass, func(text arm64Text) {
		reported := map[int]bool{}
		for _, loop := range arm64Loops(text.body) {
			region := text.body[loop[0]+1 : loop[1]]
			written := map[int]bool{}
			understood := true
			for _, instruction := range region {
				writes, ok := arm64VectorWrites(instruction)
				if !ok {
					understood = false
				}
				for _, register := range writes {
					written[register] = true
				}
			}
			if !understood {
				continue
			}
			for offset, instruction := range region {
				index := loop[0] + 1 + offset
				if strings.SplitN(instruction.op, ".", 2)[0] != "VBIT" || len(instruction.args) != 3 || reported[index] {
					continue
				}
				mask := arm64VectorRegister(instruction.args[0])
				if mask < 0 || written[mask] {
					continue
				}
				reported[index] = true
				pass.Report(analysis.Diagnostic{
					Pos: text.decl.Name.Pos(),
					Message: "ARM64 loop in " + text.name + " merges with VBIT under loop-invariant mask " + instruction.args[0] +
						"; one instruction is not a throughput proof (VAND+VORR measured faster on Apple M2), so benchmark both forms on each target core (PS6152 advisory, no automatic fix)",
					Related: []analysis.RelatedInformation{{Pos: text.file.Pos(instruction.offset), Message: "VBIT masked insert"}},
				})
			}
		}
	})
	return nil, nil
}
