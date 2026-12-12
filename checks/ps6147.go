package checks

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6147 = register(&lint.Check{
	ID: "PS6147", Category: "verify", Slug: "repeated-subfield-offset-assembly",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "one packed byte is re-split into subfields to assemble several table offsets",
		Text: `PS6147 reports a loop body that, from one 8-bit packed value, builds
two or more table indexes or offsets, each by combining (| or +) at least two
shifted/masked subfields of that same value. Every iteration repeats the
bitfield extraction, shifts and ORs, although the packed domain has only 256
values: one cache-resident table can store all derived offsets for a packed
byte in a single naturally aligned entry and load the pair at once.

An offset counts when the assembled expression is used directly as an index
or slice bound, or is assigned to a local that is. Offsets built from
different packed values, single-field indexes, wider packed values and
offsets outside loops stay silent.

The pair table is an advisory benchmark candidate, not a rewrite: owner issue
#813 stored two uint32 offsets per byte (2 KiB, hot in L1), and either
transformation alone may not win. Validate exact offsets and benchmark the
full decode. There is no automatic fix.`,
		Before: `lo := (b&7)<<5 | (b>>3&1)<<4
hi := (b>>4&7)<<5 | (b>>7)<<4
x := grid[lo] + grid[hi]`,
		After: `pair := offsets[b] // [256][2]uint32, both offsets in one load
x := grid[pair[0]] + grid[pair[1]]`,
		MeasuredWin: "Owner issue #813 reports Apple M2 Pro five alternating fresh-process pairs: K4096 leaf 629.6 ns to 605.8 ns (-3.78%, p=0.008), QMatMul M1/N64/K1024 10.46 us to 10.17 us, M1/N4096/K1024 155.9 us to 150.9 us, unchanged semantics and allocations. These are attributed owner observations on an ARM64 leaf, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/813",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6147", Doc: "repeated packed-byte subfield offset assembly", Run: runPS6147},
})

func runPS6147(pass *analysis.Pass) (any, error) {
	packedLoops(pass, func(_ ast.Node, body *ast.BlockStmt, _ int) {
		// Locals used as an index or slice bound in this body.
		indexLocals := map[types.Object]bool{}
		direct := map[ast.Expr]bool{}
		packedDirect(body, func(node ast.Node) {
			var positions []ast.Expr
			switch value := node.(type) {
			case *ast.IndexExpr:
				positions = []ast.Expr{value.Index}
			case *ast.SliceExpr:
				positions = []ast.Expr{value.Low, value.High, value.Max}
			}
			for _, position := range positions {
				if position == nil {
					continue
				}
				position = ps2110Unparen(position)
				direct[position] = true
				ast.Inspect(position, func(child ast.Node) bool {
					if identifier, ok := child.(*ast.Ident); ok {
						indexLocals[pass.TypesInfo.ObjectOf(identifier)] = true
					}
					return true
				})
			}
		})
		type offset struct {
			key  string
			node ast.Expr
		}
		var offsets []offset
		consider := func(expression ast.Expr) {
			if key, ok := ps6147Assembled(pass, expression); ok {
				offsets = append(offsets, offset{key, expression})
			}
		}
		packedDirect(body, func(node ast.Node) {
			switch value := node.(type) {
			case *ast.AssignStmt:
				if len(value.Lhs) != len(value.Rhs) {
					return
				}
				for position, target := range value.Lhs {
					identifier, ok := target.(*ast.Ident)
					if ok && indexLocals[pass.TypesInfo.ObjectOf(identifier)] {
						consider(ps2110Unparen(value.Rhs[position]))
					}
				}
			case ast.Expr:
				if direct[value] {
					consider(value)
				}
			}
		})
		counts := map[string]int{}
		for _, candidate := range offsets {
			counts[candidate.key]++
			if counts[candidate.key] == 2 {
				pass.Report(analysis.Diagnostic{
					Pos: candidate.node.Pos(), End: candidate.node.End(),
					Message: "loop re-splits packed byte " + candidate.key + " into subfields to assemble two or more table offsets every iteration; screen a 256-entry table that stores all derived offsets for the byte in one aligned entry and loads them together (advisory, no automatic fix)",
				})
			}
		}
	})
	return nil, nil
}

// ps6147Assembled matches an OR/ADD of at least two terms, each a (possibly
// left-shifted) subfield of one 8-bit packed value, with distinct fields.
func ps6147Assembled(pass *analysis.Pass, expression ast.Expr) (string, bool) {
	var terms []ast.Expr
	var collect func(ast.Expr) bool
	collect = func(e ast.Expr) bool {
		e = packedStrip(pass, e)
		if binary, ok := e.(*ast.BinaryExpr); ok && (binary.Op == token.OR || binary.Op == token.ADD) {
			return collect(binary.X) && collect(binary.Y)
		}
		terms = append(terms, e)
		return true
	}
	collect(expression)
	if len(terms) < 2 {
		return "", false
	}
	key := ""
	fields := map[[2]uint64]bool{}
	for _, term := range terms {
		if shifted, ok := term.(*ast.BinaryExpr); ok && shifted.Op == token.SHL {
			if _, ok := packedConstant(pass, shifted.Y); ok {
				term = shifted.X
			}
		}
		field, ok := packedSubfield(pass, term)
		if !ok || packedWidth(pass, field.base) != 8 {
			return "", false
		}
		if key != "" && key != field.key {
			return "", false
		}
		key = field.key
		fields[[2]uint64{field.shift, field.mask}] = true
	}
	return key, len(fields) >= 2
}
