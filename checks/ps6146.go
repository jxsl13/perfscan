package checks

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6146 = register(&lint.Check{
	ID: "PS6146", Category: "verify", Slug: "per-bit-lane-expansion",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a nested loop expands every bit of a packed byte into a separate lane",
		Text: `PS6146 reports an inner loop with a literal trip count of 8 that is
nested inside another loop and tests bit i of the same loop-invariant 8-bit
packed value on each iteration (b>>i&1, b&(1<<i), or the same tests on a
converted copy). Each packed byte is thus expanded lane by lane with a data-
dependent branch or select per bit.

A full packed-domain lookup ([256][8] of ready-made lane values) removes the
per-bit tests. When the obvious table would store wide per-lane constants,
also screen a compact [256][8]byte table plus ISA-native widening (for
example ARM64 SHLL), which kept the branch-elimination gain at a quarter of
the L1 footprint in owner issue #815.

Loops over other trip counts, values that change inside the inner loop,
unnested loops and bit tests on different values stay silent. The trade is
architecture and cache sensitive, so this is an advisory benchmark candidate
with no automatic fix.`,
		Before: `for _, b := range packed {
	for bit := 0; bit < 8; bit++ {
		if b>>bit&1 != 0 { sum -= x[k] } else { sum += x[k] }
		k++
	}
}`,
		After: `for _, b := range packed {
	masks := &signMasks[b] // [256][8]byte, widened in the SIMD leaf
	// apply all eight masks lane-parallel
}`,
		MeasuredWin: "Owner issue #815 reports Apple M2 Pro scalar bit-test versus table-driven ARM64 leaf: K4096 4,838.5 ns to 607.0 ns (7.97x), QMatMul M1/N64/K1024 77.571 us to 9.996 us, M1/N4096/K1024 747.2 us to 149.7 us; an 8 KiB uint32 table and a 2 KiB byte table plus SHLL measured within 0.11%. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/815",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6146", Doc: "nested per-bit expansion of packed bytes", Run: runPS6146},
})

func runPS6146(pass *analysis.Pass) (any, error) {
	packedLoops(pass, func(loop ast.Node, body *ast.BlockStmt, depth int) {
		if depth == 0 {
			return
		}
		index := ps6146EightTripIndex(pass, loop)
		if index == nil {
			return
		}
		var tested string
		consistent := true
		packedDirect(body, func(node ast.Node) {
			base, ok := ps6146BitTest(pass, node, index)
			if !ok {
				return
			}
			key := types.ExprString(base)
			if tested != "" && tested != key {
				consistent = false
			}
			tested = key
			if root := ps6142Root(pass, base); root == nil || !ps6142Outside(root, loop) || ps6146Written(pass, body, root) {
				consistent = false
			}
		})
		if tested == "" || !consistent {
			return
		}
		pass.Report(analysis.Diagnostic{
			Pos: loop.Pos(), End: body.Lbrace,
			Message: "nested loop expands each of the 8 bits of packed value " + tested + " into a separate lane; " +
				"screen a [256][8] packed-domain lookup, and a compact byte table plus ISA-native widening when wide per-lane constants would cost L1 (advisory, no automatic fix)",
		})
	})
	return nil, nil
}

// ps6146EightTripIndex returns the index variable of `for i := 0; i < 8; i++`
// or `for i := range 8`.
func ps6146EightTripIndex(pass *analysis.Pass, loop ast.Node) types.Object {
	switch value := loop.(type) {
	case *ast.RangeStmt:
		identifier, ok := value.Key.(*ast.Ident)
		if !ok || value.Value != nil {
			return nil
		}
		if n, ok := packedConstant(pass, value.X); !ok || n != 8 {
			return nil
		}
		return pass.TypesInfo.ObjectOf(identifier)
	case *ast.ForStmt:
		init, ok := value.Init.(*ast.AssignStmt)
		if !ok || len(init.Lhs) != 1 || len(init.Rhs) != 1 || init.Tok != token.DEFINE {
			return nil
		}
		identifier, ok := init.Lhs[0].(*ast.Ident)
		if start, ok2 := packedConstant(pass, init.Rhs[0]); !ok || !ok2 || start != 0 {
			return nil
		}
		object := pass.TypesInfo.ObjectOf(identifier)
		condition, ok := ps2110Unparen(value.Cond).(*ast.BinaryExpr)
		if !ok || condition.Op != token.LSS {
			return nil
		}
		if left, ok := ps2110Unparen(condition.X).(*ast.Ident); !ok || pass.TypesInfo.ObjectOf(left) != object {
			return nil
		}
		if limit, ok := packedConstant(pass, condition.Y); !ok || limit != 8 {
			return nil
		}
		post, ok := value.Post.(*ast.IncDecStmt)
		if !ok || post.Tok != token.INC {
			return nil
		}
		if target, ok := post.X.(*ast.Ident); !ok || pass.TypesInfo.ObjectOf(target) != object {
			return nil
		}
		if ps6146Written(pass, value.Body, object) {
			return nil
		}
		return object
	}
	return nil
}

// ps6146BitTest matches b>>i&1 or b&(1<<i) over an 8-bit unsigned value.
func ps6146BitTest(pass *analysis.Pass, node ast.Node, index types.Object) (ast.Expr, bool) {
	binary, ok := node.(*ast.BinaryExpr)
	if !ok || binary.Op != token.AND {
		return nil, false
	}
	usesIndex := func(expression ast.Expr) bool {
		identifier, ok := packedStrip(pass, expression).(*ast.Ident)
		return ok && pass.TypesInfo.ObjectOf(identifier) == index
	}
	for _, pair := range [][2]ast.Expr{{binary.X, binary.Y}, {binary.Y, binary.X}} {
		left, right := packedStrip(pass, pair[0]), packedStrip(pass, pair[1])
		// b>>i & 1
		if one, ok := packedConstant(pass, pair[1]); ok && one == 1 {
			if shift, ok := left.(*ast.BinaryExpr); ok && shift.Op == token.SHR && usesIndex(shift.Y) {
				if base, ok := packedBase(pass, shift.X); ok && packedWidth(pass, base) == 8 {
					return base, true
				}
			}
		}
		// b & (1<<i)
		if shift, ok := right.(*ast.BinaryExpr); ok && shift.Op == token.SHL && usesIndex(shift.Y) {
			if one, ok := packedConstant(pass, shift.X); ok && one == 1 {
				if base, ok := packedBase(pass, left); ok && packedWidth(pass, base) == 8 {
					return base, true
				}
			}
		}
	}
	return nil, false
}

func ps6146Written(pass *analysis.Pass, body ast.Node, object types.Object) bool {
	written := false
	ast.Inspect(body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.AssignStmt:
			for _, target := range value.Lhs {
				if identifier, ok := ps2110Unparen(target).(*ast.Ident); ok && pass.TypesInfo.ObjectOf(identifier) == object {
					written = true
				}
			}
		case *ast.IncDecStmt:
			if identifier, ok := ps2110Unparen(value.X).(*ast.Ident); ok && pass.TypesInfo.ObjectOf(identifier) == object {
				written = true
			}
		case *ast.UnaryExpr:
			if value.Op == token.AND {
				if identifier, ok := ps2110Unparen(value.X).(*ast.Ident); ok && pass.TypesInfo.ObjectOf(identifier) == object {
					written = true
				}
			}
		}
		return !written
	})
	return written
}
