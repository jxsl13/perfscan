package checks

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6162 = register(&lint.Check{
	ID: "PS6162", Category: "verify", Slug: "output-invariant-nested-reduction",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a pure input-only reduction is recomputed inside an output loop",
		Text: `PS6162 reports a floating-point reduction loop nested inside an outer
(output-row or output-column) loop when the reduction's bounds and every value
it accumulates are independent of the outer loop: nothing it reads is the
outer index, a variable assigned in the outer loop body, or a slice written in
the outer loop, and its body consists only of accumulations without calls
(conversions excepted). The same sum is therefore recomputed on every outer
iteration; it can be hoisted, stored once in compact scratch and reused,
including by sibling projections that consume the same input.

This is a benchmark candidate, not a guaranteed win: the hoisted form adds a
producer pass, scratch storage and loads. Owner issue #862 hoisted per-block
activation sums out of a Metal Q4_K matvec bit-exactly and measured 0.95x-1.03x
on Apple M2 Pro, failing its 1.10x gate. Benchmark the amortized boundary that
includes storage, load and producer costs. Reductions reading the outer index,
accumulators carried across outer iterations, reductions with calls or side
effects and non-float accumulators stay silent. There is no automatic fix.`,
		Before: `for r := 0; r < rows; r++ {
	for b := 0; b < blocks; b++ {
		var s float32
		for j := 0; j < 32; j++ { s += x[b*32+j] }   // same for every r
		out[r] += w[r][b] * s
	}
}`,
		After: `sums := make([]float32, blocks) // producer, reused by every row
for b := range blocks { for j := range 32 { sums[b] += x[b*32+j] } }
for r := 0; r < rows; r++ { for b := range blocks { out[r] += w[r][b] * sums[b] } }`,
		MeasuredWin: "Owner issue #862 reports Apple M2 Pro Metal Q4_K matvec with hoisted exact activation sums: warmed screen 0.949x and order-alternated campaigns 0.960x, 1.032x and 1.029x, none clearing the frozen 1.10x gate. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/862",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6162", Doc: "output-invariant reductions nested in output loops", Run: runPS6162},
})

func runPS6162(pass *analysis.Pass) (any, error) {
	var outers []ast.Node
	var visit func(node ast.Node) bool
	visit = func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.FuncLit:
			saved := outers
			outers = nil
			ast.Inspect(value.Body, visit)
			outers = saved
			return false
		case *ast.ForStmt, *ast.RangeStmt:
			for index := range outers {
				if ps6162Check(pass, outers[index], outers[index+1:], node) {
					break
				}
			}
			outers = append(outers, node)
			ast.Inspect(ps6142LoopBody(node), visit)
			outers = outers[:len(outers)-1]
			return false
		}
		return true
	}
	for _, file := range pass.Files {
		ast.Inspect(file, visit)
	}
	return nil, nil
}

// ps6162Check reports inner when it is an output-invariant reduction relative
// to the enclosing loop outer; between holds the loops nested between them,
// whose variables index the hoisted scratch and may be read.
func ps6162Check(pass *analysis.Pass, outer ast.Node, between []ast.Node, inner ast.Node) bool {
	outerBody := ps6142LoopBody(outer)
	innerBody := ps6142LoopBody(inner)
	if outerBody == nil || innerBody == nil || len(innerBody.List) == 0 {
		return false
	}
	// Varying objects: outer loop variables and anything assigned in the
	// outer body outside the reduction itself.
	varying := map[types.Object]bool{}
	written := map[types.Object]bool{}
	for _, object := range ps6162LoopVariables(pass, outer) {
		varying[object] = true
	}
	ast.Inspect(outerBody, func(node ast.Node) bool {
		if node == inner {
			return false
		}
		switch value := node.(type) {
		case *ast.AssignStmt:
			for _, target := range value.Lhs {
				if identifier, ok := ps2110Unparen(target).(*ast.Ident); ok {
					varying[pass.TypesInfo.ObjectOf(identifier)] = true
				} else if root := ps6142Root(pass, target); root != nil {
					written[root] = true
				}
			}
		case *ast.IncDecStmt:
			if identifier, ok := ps2110Unparen(value.X).(*ast.Ident); ok {
				varying[pass.TypesInfo.ObjectOf(identifier)] = true
			} else if root := ps6142Root(pass, value.X); root != nil {
				written[root] = true
			}
		case *ast.RangeStmt:
			for _, expression := range []ast.Expr{value.Key, value.Value} {
				if identifier, ok := expression.(*ast.Ident); ok && identifier.Name != "_" {
					varying[pass.TypesInfo.ObjectOf(identifier)] = true
				}
			}
		}
		return true
	})
	innerVariables := map[types.Object]bool{}
	for _, loop := range append(slices.Clone(between), inner) {
		for _, object := range ps6162LoopVariables(pass, loop) {
			innerVariables[object] = true
		}
	}
	// Bounds must not vary with the outer loop.
	var header []ast.Node
	switch loop := inner.(type) {
	case *ast.ForStmt:
		header = []ast.Node{loop.Init, loop.Cond, loop.Post}
	case *ast.RangeStmt:
		header = []ast.Node{loop.X}
	}
	for _, part := range header {
		if part != nil && ps6162Reads(pass, part, varying, written, innerVariables) {
			return false
		}
	}
	var accumulator types.Object
	for _, statement := range innerBody.List {
		assign, ok := statement.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || !ps6142Float(pass, assign.Lhs[0]) {
			return false
		}
		identifier, ok := ps2110Unparen(assign.Lhs[0]).(*ast.Ident)
		if !ok {
			return false
		}
		object := pass.TypesInfo.ObjectOf(identifier)
		if accumulator != nil && accumulator != object {
			return false
		}
		accumulator = object
		value := assign.Rhs[0]
		switch assign.Tok {
		case token.ADD_ASSIGN:
		case token.ASSIGN:
			sum, ok := ps2110Unparen(value).(*ast.BinaryExpr)
			if !ok || sum.Op != token.ADD || types.ExprString(ps2110Unparen(sum.X)) != identifier.Name {
				return false
			}
			value = sum.Y
		default:
			return false
		}
		if ps6162Reads(pass, value, varying, written, innerVariables) || ps6162HasCall(pass, value) || !ps6162ReadsSlice(pass, value) {
			return false
		}
	}
	// The accumulator must restart inside the outer loop (declared or reset
	// there), otherwise the sum is carried across outer iterations.
	if accumulator == nil || !(accumulator.Pos() > outerBody.Pos() && accumulator.Pos() < outerBody.End()) {
		return false
	}
	pass.Report(analysis.Diagnostic{
		Pos: inner.Pos(), End: innerBody.Lbrace,
		Message: "reduction into " + accumulator.Name() + " reads only inputs that do not change across the enclosing output loop, so the same sum is recomputed every outer iteration; screen hoisting it into compact reusable scratch and benchmark the amortized boundary including producer, storage and load costs (advisory, no automatic fix)",
	})
	return true
}

func ps6162LoopVariables(pass *analysis.Pass, loop ast.Node) []types.Object {
	var objects []types.Object
	switch value := loop.(type) {
	case *ast.ForStmt:
		if init, ok := value.Init.(*ast.AssignStmt); ok {
			for _, target := range init.Lhs {
				if identifier, ok := target.(*ast.Ident); ok {
					objects = append(objects, pass.TypesInfo.ObjectOf(identifier))
				}
			}
		}
	case *ast.RangeStmt:
		for _, expression := range []ast.Expr{value.Key, value.Value} {
			if identifier, ok := expression.(*ast.Ident); ok && identifier.Name != "_" {
				objects = append(objects, pass.TypesInfo.ObjectOf(identifier))
			}
		}
	}
	return objects
}

func ps6162Reads(pass *analysis.Pass, node ast.Node, varying, written, allowed map[types.Object]bool) bool {
	found := false
	ast.Inspect(node, func(child ast.Node) bool {
		identifier, ok := child.(*ast.Ident)
		if !ok || found {
			return !found
		}
		object := pass.TypesInfo.ObjectOf(identifier)
		if object != nil && !allowed[object] && (varying[object] || written[object]) {
			found = true
		}
		return !found
	})
	return found
}

func ps6162HasCall(pass *analysis.Pass, node ast.Node) bool {
	found := false
	ast.Inspect(node, func(child ast.Node) bool {
		if call, ok := child.(*ast.CallExpr); ok && !pass.TypesInfo.Types[call.Fun].IsType() {
			found = true
		}
		return !found
	})
	return found
}

func ps6162ReadsSlice(pass *analysis.Pass, node ast.Node) bool {
	found := false
	ast.Inspect(node, func(child ast.Node) bool {
		if index, ok := child.(*ast.IndexExpr); ok {
			if typ := pass.TypesInfo.TypeOf(index.X); typ != nil {
				switch typ.Underlying().(type) {
				case *types.Slice, *types.Array, *types.Pointer:
					found = true
				}
			}
		}
		return !found
	})
	return found
}
