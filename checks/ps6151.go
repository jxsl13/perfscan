package checks

import (
	"go/ast"
	"go/types"
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6151 = register(&lint.Check{
	ID: "PS6151", Category: "verify", Slug: "arithmetic-lookup-data-layout",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a package-level arithmetic lookup table adds writable global data read from a loop",
		Text: `PS6151 reports, at its declaration, a package-level integer array (at
most 4096 entries) that init() fills entirely from a short exact integer
expression of the loop indices, that is written nowhere else, and that is
read inside a loop. The table is replaceable by that expression, yet it adds
writable global data whose placement can move unrelated hot package data
across cache sets and pages. Owner issue #817 measured an unchanged kernel
regress 2.46% after such a table moved a package f16 table, with
instruction-for-instruction identical machine code.

This is invisible to local source-shape analysis, so the advisory does not
assume the lookup is slower: benchmark A/B with unrelated controls from the
same package (existing hot paths whose code did not change), alternating
fresh processes. When the controls move, prefer the direct arithmetic or
otherwise stabilize the layout. Literal tables, tables filled from calls or
other variables, tables written outside their init loop and tables never
read in a loop stay silent. There is no automatic fix.`,
		Before: `var digits [256][5]int8 // filled in init from exact arithmetic`,
		After: `// Compute the digit with the same exact integer expression at the use
// site, then re-run unrelated same-package controls.`,
		MeasuredWin: "Owner issue #817 reports Apple M2 Pro / Go 1.26.6: adding a 1,280-byte [256][5]int8 table moved a package f16 table and an unchanged Q1_0 dequant kernel measured 255.7 us versus 262.0 us (+2.46%, p=0.001, ten pairs); direct arithmetic restored 255.5 us versus 256.7 us (p=0.315). These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/817",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6151", Doc: "package arithmetic lookup tables as data-layout risk", Run: runPS6151},
})

func runPS6151(pass *analysis.Pass) (any, error) {
	tables := arithmeticTables(pass)
	if len(tables) == 0 {
		return nil, nil
	}
	readInLoop := map[types.Object]bool{}
	packedLoops(pass, func(_ ast.Node, body *ast.BlockStmt, _ int) {
		packedDirect(body, func(node ast.Node) {
			index, ok := node.(*ast.IndexExpr)
			if !ok {
				return
			}
			object := ps6150Object(pass, index.X)
			if table, ok := tables[object]; ok && (index.Pos() < table.init.Pos() || index.End() > table.init.End()) {
				readInLoop[object] = true
			}
		})
	})
	for object, table := range tables {
		if !readInLoop[object] {
			continue
		}
		size := pass.TypesSizes.Sizeof(object.Type())
		pass.Report(analysis.Diagnostic{
			Pos: table.declaration.Pos(), End: table.declaration.End(),
			Message: "package-level lookup table " + table.name + " (" + ps6151Bytes(size) + ") is exactly " + table.expression +
				" and read in a loop; its writable global data can shift unrelated hot package data, so A/B benchmark with unchanged same-package controls and prefer the direct arithmetic when they move (advisory, no automatic fix)",
		})
	}
	return nil, nil
}

func ps6151Bytes(size int64) string {
	return strconv.FormatInt(size, 10) + " bytes"
}
