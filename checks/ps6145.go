package checks

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6145 = register(&lint.Check{
	ID: "PS6145", Category: "verify", Slug: "split-nibble-lookup",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "one packed byte is split into nibbles to index the same 16-entry table twice",
		Text: `PS6145 reports a loop body that indexes one fixed 16-entry array (or
an array of 16 rows) with both the low nibble (b&0x0f) and the high nibble
(b>>4, or b>>4&0x0f for wider values) of the same unsigned packed value. The two
lookups together expand the whole byte, so a single 256-entry table that emits
both halves contiguously removes the mask, the shift, the second address
calculation and the second independent load.

Different tables, different packed values, lookups in different loop
iterations or in nested closures, and tables that are not 16 entries long
stay silent.

The trade is architecture and working-set sensitive: a 256-entry table is
16 times larger (owner issue #806 grew 256 bytes to 8 KiB) and can evict other
hot data. Screen the full-byte table with alternating fresh-process benchmarks
and keep the nibble form when it wins. There is no automatic fix.`,
		Before: `lo := signs[b&0x0f]
hi := signs[b>>4]`,
		After:       `pair := signs256[b] // both halves, one contiguous load`,
		MeasuredWin: "Owner issue #806 reports Apple M2 Pro / Go 1.26.6 IQ2_S K=4096 fused row-dot medians of 973.9 ns/op with a 16x4 nibble table versus 909.3 ns/op with a 256x8 direct-byte table (1.071x), both zero-allocation. These are attributed owner observations on an ARM64 kernel, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/806",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6145", Doc: "split-nibble double lookups of one 16-entry table", Run: runPS6145},
})

func runPS6145(pass *analysis.Pass) (any, error) {
	packedLoops(pass, func(_ ast.Node, body *ast.BlockStmt, _ int) {
		type lookup struct {
			table types.Object
			key   string
			high  bool
			node  *ast.IndexExpr
		}
		var lookups []lookup
		packedDirect(body, func(node ast.Node) {
			index, ok := node.(*ast.IndexExpr)
			if !ok {
				return
			}
			table, length := packedTableObject(pass, index.X)
			if table == nil || length != 16 {
				return
			}
			field, ok := packedSubfield(pass, index.Index)
			if !ok {
				return
			}
			width := packedWidth(pass, field.base)
			switch {
			case field.shift == 0 && field.masked && field.mask == 0x0f:
				lookups = append(lookups, lookup{table, field.key, false, index})
			case field.shift == 4 && (field.masked && field.mask == 0x0f || !field.masked && width == 8):
				lookups = append(lookups, lookup{table, field.key, true, index})
			}
		})
		reported := map[*ast.IndexExpr]bool{}
		for _, high := range lookups {
			if !high.high {
				continue
			}
			for _, low := range lookups {
				if low.high || low.table != high.table || low.key != high.key || reported[high.node] {
					continue
				}
				reported[high.node] = true
				pass.Report(analysis.Diagnostic{
					Pos: high.node.Pos(), End: high.node.End(),
					Message: "packed byte " + high.key + " is split into nibbles to index the same 16-entry table twice; " +
						"screen one 256-entry table that emits both halves in a single contiguous load, " +
						"weighing its 16x larger cache footprint with alternating fresh-process benchmarks (advisory, no automatic fix)",
				})
			}
		}
	})
	return nil, nil
}
