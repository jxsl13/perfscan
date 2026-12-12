package checks

import (
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6154 = register(&lint.Check{
	ID: "PS6154", Category: "verify", Slug: "arm64-scalar-header-expansion",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a vectorized ARM64 loop expands a packed header with scalar loads and conversions",
		Text: `PS6154 inspects package-owned *_arm64.s files joined to a typed,
body-less Go declaration. It reports a loop that executes vector instructions
and also expands a fixed packed header in scalar code: at least six scalar
byte/halfword loads (MOVBU/MOVHU) from distinct constant offsets of one base
register, at least two scalar integer-to-float conversions (SCVTF/UCVTF
forms) and at least one scalar floating-point store (FMOVS/FMOVD to memory).

Loading the header once and extracting fields with vector masks, shifts or
table lookups, then converting lanes in bulk, can remove hundreds of scalar
instructions per block (owner issue #841 replaced 208 per paired superblock).
Keep the exact arithmetic order, and suppress the rewrite when the scalar
construction is amortized elsewhere, when vector conversion changes semantics,
when the target ISA lacks the operations, or when a dependency chain makes the
packed transform non-equivalent. Loops without vector code, post-incremented
or scattered loads and loops with fewer fixed offsets stay silent. There is no
automatic fix.`,
		Before:      "MOVBU 4(R2), R5\nAND $63, R5, R5\nUCVTFWS R5, F1\nFMOVS F1, 0(RSP) // repeated per field",
		After:       "VLD1 (R2), [V8.B16] // whole header\n// vector mask/shift/VTBL, bulk convert",
		MeasuredWin: "Owner issue #841 reports Apple M2 Pro / Go 1.27.0 Q4_K: paired K=2048 row median 525.9 to 490.1 ns/op (1.073x, 7/7 wins, 0 allocations), TinyLlama FFN pair-apply 578.012 to 503.370 us/op (1.148x), 64-token decode 1.82455 to 1.73781 s (1.050x) with exact digests. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/841",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6154", Doc: "scalar packed-header expansion inside vector ARM64 loops", Run: runPS6154},
})

func runPS6154(pass *analysis.Pass) (any, error) {
	arm64Texts(pass, func(text arm64Text) {
		for _, loop := range arm64Loops(text.body) {
			region := text.body[loop[0]+1 : loop[1]]
			vector, conversions, stores := false, 0, 0
			offsets := map[string]map[string]bool{}
			first := map[string]ps6138Instruction{}
			for _, instruction := range region {
				op := strings.SplitN(instruction.op, ".", 2)[0]
				switch {
				case strings.HasPrefix(op, "V"):
					vector = true
				case strings.HasPrefix(op, "SCVTF") || strings.HasPrefix(op, "UCVTF"):
					conversions++
				case (op == "FMOVS" || op == "FMOVD") && len(instruction.args) == 2 && strings.Contains(instruction.args[1], "("):
					stores++
				case (op == "MOVBU" || op == "MOVHU") && instruction.op == op && len(instruction.args) == 2:
					offset, base, ok := ps6154FixedOffset(instruction.args[0])
					if !ok {
						continue
					}
					if offsets[base] == nil {
						offsets[base] = map[string]bool{}
						first[base] = instruction
					}
					offsets[base][offset] = true
				}
			}
			if !vector || conversions < 2 || stores < 1 {
				continue
			}
			for base, set := range offsets {
				if len(set) < 6 {
					continue
				}
				pass.Report(analysis.Diagnostic{
					Pos: text.decl.Name.Pos(),
					Message: "vectorized ARM64 loop in " + text.name + " expands a packed header with " + strconv.Itoa(len(set)) +
						" scalar loads from fixed offsets of " + base + ", " + strconv.Itoa(conversions) + " scalar int-to-float conversions and scalar stores; " +
						"screen one header load with vector mask/shift/table extraction and bulk conversion, keeping arithmetic order (PS6154 advisory, no automatic fix)",
					Related: []analysis.RelatedInformation{{Pos: text.file.Pos(first[base].offset), Message: "first fixed-offset header load"}},
				})
				break
			}
		}
	})
	return nil, nil
}

// ps6154FixedOffset splits k(Rb) into its constant offset and base register.
func ps6154FixedOffset(arg string) (string, string, bool) {
	open := strings.IndexByte(arg, '(')
	if open < 0 || !strings.HasSuffix(arg, ")") || strings.Count(arg, "(") != 1 {
		return "", "", false
	}
	offset, base := arg[:open], arg[open+1:len(arg)-1]
	if offset == "" {
		offset = "0"
	}
	if _, err := strconv.ParseInt(offset, 10, 32); err != nil || ps6138Register(base) < 0 {
		return "", "", false
	}
	return offset, base, true
}
