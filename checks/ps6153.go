package checks

import (
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6153 = register(&lint.Check{
	ID: "PS6153", Category: "verify", Slug: "arm64-wide-ld1-single-consumer",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "an ARM64 loop feeds single-consumer FMLAs from one multi-register LD1",
		Text: `PS6153 inspects package-owned *_arm64.s files joined to a typed,
body-less Go declaration. Inside a loop it reports a multi-register VLD1 whose
every loaded vector is read by exactly one VFMLA/VFMLS before being
overwritten or the loop ends. Owner issue #845 measured such a monolithic
four-register load 4.25% slower on Apple M2 Pro than four single-register
loads each followed by its FMLA: the structured load likely expands into
serialized load uops and removes load/compute overlap.

Vector reuse decides the direction (owner issue #846): when the loaded
vectors feed two or more independent consumer groups, one structured load
preserves the reuse and split loads were 7-9% slower. PS6153 therefore stays
silent when any loaded vector has more than one consumer, when a consumer is
not a fused multiply-accumulate, and when an instruction in the loop is not
understood.

The diagnostic is a hardware-scoped benchmark prompt: compare one wide load,
two half-width loads and interleaved single-register loads with the same
dependency graph. There is no automatic fix.`,
		Before:      "VLD1.P 64(R1), [V12.S4, V13.S4, V14.S4, V15.S4]\nVFMLA V12.S4, V0.S4, V20.S4\nVFMLA V13.S4, V1.S4, V21.S4 ...",
		After:       "VLD1.P 16(R1), [V12.S4]\nVFMLA V12.S4, V0.S4, V20.S4\nVLD1.P 16(R1), [V13.S4]\nVFMLA V13.S4, V1.S4, V21.S4 ... // benchmark on the target core",
		MeasuredWin: "Owner issue #845 reports Apple M2 Pro Q6_K fused row dot, K=4096: interleaved VLD1.P 16 loads median 452.1 ns/op versus one four-register VLD1.P 64 at 471.3 ns/op (0.959x, candidate wins 1/7). Owner issue #846 reports the opposite for a paired Q4_K kernel that reuses the vectors for a second row: structured load 471.7 ns/op versus split loads 512.9 and 506.0 ns/op. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/845 https://github.com/jxsl13/perfscan/issues/846",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6153", Doc: "ARM64 multi-register LD1 feeding single-consumer FMLAs", Run: runPS6153},
})

func runPS6153(pass *analysis.Pass) (any, error) {
	arm64Texts(pass, func(text arm64Text) {
		reported := map[int]bool{}
		for _, loop := range arm64Loops(text.body) {
			region := text.body[loop[0]+1 : loop[1]]
			understood := true
			for _, instruction := range region {
				if _, ok := arm64VectorWrites(instruction); !ok {
					understood = false
				}
			}
			if !understood {
				continue
			}
			var loads []ps6138Instruction
			vectors, single := 0, true
			for offset, load := range region {
				if strings.SplitN(load.op, ".", 2)[0] != "VLD1" {
					continue
				}
				registers, _ := arm64VectorWrites(load)
				if len(registers) < 2 {
					continue
				}
				loads = append(loads, load)
				vectors += len(registers)
				single = single && ps6153SingleConsumers(region[offset+1:], registers)
			}
			if len(loads) == 0 || !single || reported[loop[0]] {
				continue
			}
			reported[loop[0]] = true
			pass.Report(analysis.Diagnostic{
				Pos: text.decl.Name.Pos(),
				Message: "ARM64 loop in " + text.name + " loads " + strconv.Itoa(vectors) + " vectors with " + strconv.Itoa(len(loads)) +
					" structured VLD1, each consumed by a single FMLA; fewer instructions is not a throughput proof (interleaved narrow loads measured faster on Apple M2 when vectors are not reused), so benchmark split schedules on each target core (PS6153 advisory, no automatic fix)",
				Related: []analysis.RelatedInformation{{Pos: text.file.Pos(loads[0].offset), Message: "first multi-register VLD1"}},
			})
		}
	})
	return nil, nil
}

// ps6153SingleConsumers reports whether each register is read by exactly one
// VFMLA/VFMLS (as a multiplicand) before it is overwritten or the region ends.
func ps6153SingleConsumers(rest []ps6138Instruction, registers []int) bool {
	for _, register := range registers {
		consumers := 0
		for _, instruction := range rest {
			op := strings.SplitN(instruction.op, ".", 2)[0]
			reads := arm64VectorReads(instruction)
			for _, read := range reads {
				if read != register {
					continue
				}
				if op != "VFMLA" && op != "VFMLS" {
					return false
				}
				consumers++
			}
			writes, _ := arm64VectorWrites(instruction)
			overwritten := false
			for _, write := range writes {
				if write == register {
					if op == "VFMLA" || op == "VFMLS" {
						return false // used as an accumulator
					}
					overwritten = true
				}
			}
			if overwritten {
				break
			}
		}
		if consumers != 1 {
			return false
		}
	}
	return true
}
