package checks

import (
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6149 = register(&lint.Check{
	ID: "PS6149", Category: "verify", Slug: "scalar-affine-nibble-dot",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a row dot decodes affine 4-bit weights in scalar code",
		Text: `PS6149 reports a loop that decodes both the low (b&0x0f) and the high
(b>>4) nibble of the same 8-bit packed value with an affine float
reconstruction q*d+m (operands in any order, the nibble converted to a float
type) and accumulates a floating-point product in the same loop. This is the
scalar affine-nibble row dot (for example a Q4_1-style block with scale d and
minimum m) that an ARM64 leaf can keep coarse-grained: expand 16 nibbles with
vector mask/shift, apply d and m in F32, widen weights and activations and
accumulate in independent vector accumulators.

Packages that already contain an *_arm64.s file stay silent, because their
scalar loop is likely the portable oracle of an existing leaf. Symmetric
decodes without a minimum, a single nibble, different packed values, wider
packed values and loops without a floating-point accumulation stay silent.
Materialize-then-dot shapes are not covered by this rule.

Recommend a fused row-level leaf behind a dispatch gate, not per-element
Go-to-assembly calls and not an automatic rewrite. Preserve low-half/high-half
element order and the wire semantics, keep a portable scalar oracle, and
validate arbitrary raw rows, cancellation-heavy inputs, input immutability
and benchmarks at the production shape.`,
		Before: `for j, b := range block.qs {
	sum += (float32(b&0x0f)*d + m) * x[j]
	sum += (float32(b>>4)*d + m) * x[j+16]
}`,
		After: `// arm64: fused leaf expands 16 nibbles, applies d and m in F32 and
// accumulates with independent wide accumulators; other targets keep the
// portable loop.`,
		MeasuredWin: "Owner issue #819 reports Apple M2 Pro / Go 1.26.6 K=4096 Q4_1 rows: scalar fused row dot 4.93-5.00 us versus NEON fused 820-828 ns (about 6.0x), materialize-then-dot 7.46-7.68 us with 16,608 B/op, QMatMul M1/N64/K1024 about 78.7 us to 13.6 us; the native leaf is 0 B/op. These are preliminary attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/819",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6149", Doc: "scalar affine nibble decode in a row dot", Run: runPS6149},
})

func runPS6149(pass *analysis.Pass) (any, error) {
	if packedHasARM64Assembly(pass) {
		return nil, nil
	}
	packedLoops(pass, func(loop ast.Node, body *ast.BlockStmt, _ int) {
		if !packedFloatAccumulation(pass, body) {
			return
		}
		low, high := map[string]bool{}, map[string]bool{}
		ast.Inspect(body, func(node ast.Node) bool {
			if _, ok := node.(*ast.FuncLit); ok {
				return false
			}
			sum, ok := node.(*ast.BinaryExpr)
			if !ok || sum.Op != token.ADD || !ps6142Float(pass, sum) {
				return true
			}
			for _, pair := range [][2]ast.Expr{{sum.X, sum.Y}, {sum.Y, sum.X}} {
				product, ok := ps2110Unparen(pair[0]).(*ast.BinaryExpr)
				if !ok || product.Op != token.MUL {
					continue
				}
				for _, factor := range []ast.Expr{product.X, product.Y} {
					conversion, ok := ps2110Unparen(factor).(*ast.CallExpr)
					if !ok || len(conversion.Args) != 1 || !pass.TypesInfo.Types[conversion.Fun].IsType() || !ps6142Float(pass, conversion) {
						continue
					}
					field, ok := packedSubfield(pass, conversion.Args[0])
					if !ok || packedWidth(pass, field.base) != 8 {
						continue
					}
					switch {
					case field.shift == 0 && field.masked && field.mask == 0x0f:
						low[field.key] = true
					case field.shift == 4 && (!field.masked || field.mask == 0x0f):
						high[field.key] = true
					}
				}
			}
			return true
		})
		for key := range high {
			if low[key] {
				pass.Report(analysis.Diagnostic{
					Pos: loop.Pos(), End: body.Lbrace,
					Message: "row-dot loop decodes both affine nibbles (q*d+m) of packed byte " + key + " in scalar code; " +
						"screen a fused row-level ARM64 leaf (vector nibble expand, F32 scale and minimum, independent wide accumulators) behind a dispatch gate, keeping element order and a portable oracle (advisory, no automatic fix)",
				})
				return
			}
		}
	})
	return nil, nil
}
