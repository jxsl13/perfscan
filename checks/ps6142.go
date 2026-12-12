package checks

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6142 = register(&lint.Check{
	ID: "PS6142", Category: "verify", Slug: "unpinned-fma-addend",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a loop-carried two-product float sum leaves the FMA addend to the compiler",
		Text: `The Go specification lets an implementation fuse floating-point operations
and produce a result that differs from individually rounded instructions;
only an explicit floating-point conversion forces rounding. For
x = a*b + c*d (or a difference) either product may become the addend of a
fused multiply-add while the other is rounded first. Which one is chosen is
not part of the source: owner issue #837 observed Go 1.26 and Go 1.27 on the
same arm64 machine fuse opposite products of one Jacobi SVD rotation,
changing complete output digests with identical inputs and identical
instruction counts.

PS6142 reports such a sum only where it updates loop-carried float32/float64
state: inside a for or range loop, the assignment target's root variable is
declared outside that loop, and the right-hand side reads that same root
directly or through locals defined in the loop body (including a local that
is then stored back into the root). Constant products, sums with an
explicitly rounded operand such as float64(a*b), math.FMA calls, other
operators and non-iterative one-shot sums stay silent.

This is an exactness advisory, not a speed claim. It matters only where code
or tests assert bit identity across toolchains or architectures. The remedy
is architecture- and incumbent-semantics specific: pin the incumbent
contraction with an explicit math.FMA(c, b, s*a) in an architecture-scoped
file, or round one product with an explicit conversion, then validate the
object code (one multiply plus one fused instruction, no helper call),
golden digests on every supported architecture, and a same-shape benchmark.
Never apply one rewrite universally: forcing the arm64 contraction on amd64
can change that architecture's existing golden output. There is no automatic
fix.

No isolated before/after micro-benchmark is meaningful: the check guards
numerical reproducibility while preserving hardware FMA throughput.`,
		Before: `for k := range n {
	a, b := v[k*n+i], v[k*n+j]
	v[k*n+i] = c*a - s*b
	v[k*n+j] = s*a + c*b // either product may be fused
}`,
		After: `for k := range n {
	a, b := v[k*n+i], v[k*n+j]
	v[k*n+i] = math.FMA(-s, b, c*a) // arm64-scoped: incumbent contraction pinned
	v[k*n+j] = math.FMA(c, b, s*a)
}`,
		MeasuredWin: `Owner issue #837 reports Apple M2 Pro darwin/arm64: Go 1.26.6 fused c*b and Go 1.27.0 fused sn*a in vj = sn*a + c*b, changing four rotating SVD output digests while the no-rotation control stayed identical. Explicit math.FMA(c, b, sn*a) restored the Go 1.26 arm64 digests on both releases with one multiply plus one FMADD and no helper call; seven interleaved campaigns measured candidate/base median ratios of 0.9959x to 0.9982x (Mann-Whitney p 0.128 to 0.902). These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/837`,
	}, Analyzer: &analysis.Analyzer{Name: "PS6142", Doc: "loop-carried two-product float sums with compiler-selected FMA addend", Run: runPS6142},
})

func runPS6142(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		var loops []ast.Node
		var visit func(node ast.Node) bool
		visit = func(node ast.Node) bool {
			switch value := node.(type) {
			case *ast.FuncLit:
				// A closure body is its own iteration context.
				saved := loops
				loops = nil
				ast.Inspect(value.Body, visit)
				loops = saved
				return false
			case *ast.ForStmt:
				loops = append(loops, value)
				ast.Inspect(value.Body, visit)
				loops = loops[:len(loops)-1]
				return false
			case *ast.RangeStmt:
				loops = append(loops, value)
				ast.Inspect(value.Body, visit)
				loops = loops[:len(loops)-1]
				return false
			case *ast.AssignStmt:
				if len(loops) != 0 {
					ps6142Assignment(pass, value, loops[len(loops)-1])
				}
			}
			return true
		}
		ast.Inspect(file, visit)
	}
	return nil, nil
}

func ps6142Assignment(pass *analysis.Pass, assign *ast.AssignStmt, loop ast.Node) {
	if assign.Tok != token.ASSIGN && assign.Tok != token.DEFINE || len(assign.Lhs) != len(assign.Rhs) {
		return
	}
	body := ps6142LoopBody(loop)
	for index, rhs := range assign.Rhs {
		if !ps6142TwoProductSum(pass, rhs) {
			continue
		}
		roots := ps6142CarriedRoots(pass, assign, index, body, loop)
		if len(roots) == 0 {
			continue
		}
		if !ps6142ReadsAny(pass, rhs, roots, body, assign.Pos(), map[types.Object]bool{}) {
			continue
		}
		pass.Report(analysis.Diagnostic{
			Pos: rhs.Pos(), End: rhs.End(),
			Message: "loop-carried two-product float sum leaves the fused multiply-add addend to the compiler: " +
				"either product may be fused, so results can differ across Go releases and architectures; " +
				"where bit identity is asserted, pin the incumbent contraction with an architecture-scoped math.FMA " +
				"or an explicit conversion, validated by object code, golden digests and a benchmark (advisory, no automatic fix)",
		})
	}
}

func ps6142LoopBody(loop ast.Node) *ast.BlockStmt {
	switch value := loop.(type) {
	case *ast.ForStmt:
		return value.Body
	case *ast.RangeStmt:
		return value.Body
	}
	return nil
}

// ps6142TwoProductSum reports whether expression is a float32/float64 sum or
// difference of two non-constant, unrounded multiplications.
func ps6142TwoProductSum(pass *analysis.Pass, expression ast.Expr) bool {
	sum, ok := ps2110Unparen(expression).(*ast.BinaryExpr)
	if !ok || sum.Op != token.ADD && sum.Op != token.SUB || !ps6142Float(pass, sum) {
		return false
	}
	for _, operand := range []ast.Expr{sum.X, sum.Y} {
		product, ok := ps2110Unparen(operand).(*ast.BinaryExpr)
		if !ok || product.Op != token.MUL || pass.TypesInfo.Types[product].Value != nil {
			return false
		}
		for _, factor := range []ast.Expr{product.X, product.Y} {
			// A constant factor still leaves a fusable multiply, but both
			// factors constant would have folded above.
			if pass.TypesInfo.Types[factor].Type == nil {
				return false
			}
		}
	}
	return true
}

func ps6142Float(pass *analysis.Pass, expression ast.Expr) bool {
	typ := pass.TypesInfo.TypeOf(expression)
	if typ == nil {
		return false
	}
	basic, ok := typ.Underlying().(*types.Basic)
	return ok && (basic.Kind() == types.Float32 || basic.Kind() == types.Float64)
}

// ps6142CarriedRoots returns the loop-carried roots updated by the index-th
// assignment: the target's root when declared outside the loop, or, for a
// loop-local target, the outside roots it is stored into later in the body.
func ps6142CarriedRoots(pass *analysis.Pass, assign *ast.AssignStmt, index int, body *ast.BlockStmt, loop ast.Node) map[types.Object]bool {
	roots := map[types.Object]bool{}
	root := ps6142Root(pass, assign.Lhs[index])
	if root == nil {
		return roots
	}
	if ps6142Outside(root, loop) {
		roots[root] = true
		return roots
	}
	// A loop-local value is carried when it is stored, unchanged, into an
	// outside root later in the same loop body.
	ast.Inspect(body, func(node ast.Node) bool {
		store, ok := node.(*ast.AssignStmt)
		if !ok || store.Tok != token.ASSIGN || store.Pos() <= assign.Pos() || len(store.Lhs) != len(store.Rhs) {
			return true
		}
		for position, value := range store.Rhs {
			identifier, ok := ps2110Unparen(value).(*ast.Ident)
			if !ok || pass.TypesInfo.ObjectOf(identifier) != root {
				continue
			}
			if target := ps6142Root(pass, store.Lhs[position]); target != nil && ps6142Outside(target, loop) {
				roots[target] = true
			}
		}
		return true
	})
	return roots
}

// ps6142Root returns the variable whose storage expression writes: x, x[i],
// x.f, x[i].f and *x all name x.
func ps6142Root(pass *analysis.Pass, expression ast.Expr) types.Object {
	for {
		switch value := ps2110Unparen(expression).(type) {
		case *ast.Ident:
			if value.Name == "_" {
				return nil
			}
			if variable, ok := pass.TypesInfo.ObjectOf(value).(*types.Var); ok {
				return variable
			}
			return nil
		case *ast.IndexExpr:
			expression = value.X
		case *ast.SelectorExpr:
			if selection := pass.TypesInfo.Selections[value]; selection == nil || selection.Kind() != types.FieldVal {
				return nil
			}
			expression = value.X
		case *ast.StarExpr:
			expression = value.X
		default:
			return nil
		}
	}
}

func ps6142Outside(object types.Object, loop ast.Node) bool {
	return object.Pos().IsValid() && (object.Pos() < loop.Pos() || object.Pos() >= loop.End())
}

// ps6142ReadsAny reports whether expression reads one of roots directly or
// through a local defined earlier in the loop body from such a read.
func ps6142ReadsAny(pass *analysis.Pass, expression ast.Node, roots map[types.Object]bool, body *ast.BlockStmt, before token.Pos, seen map[types.Object]bool) bool {
	found := false
	ast.Inspect(expression, func(node ast.Node) bool {
		if found {
			return false
		}
		identifier, ok := node.(*ast.Ident)
		if !ok {
			return true
		}
		object := pass.TypesInfo.ObjectOf(identifier)
		if object == nil || seen[object] {
			return true
		}
		if roots[object] {
			found = true
			return false
		}
		if object.Pos() <= body.Pos() || object.Pos() >= body.End() {
			return true
		}
		seen[object] = true
		for _, definition := range ps6142Definitions(pass, body, object, before) {
			if ps6142ReadsAny(pass, definition, roots, body, before, seen) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// ps6142Definitions returns the right-hand sides assigned to a loop-local
// object before position.
func ps6142Definitions(pass *analysis.Pass, body *ast.BlockStmt, object types.Object, before token.Pos) []ast.Expr {
	var definitions []ast.Expr
	ast.Inspect(body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			if value.Pos() >= before {
				return false
			}
			for position, target := range value.Lhs {
				identifier, ok := target.(*ast.Ident)
				if !ok || pass.TypesInfo.ObjectOf(identifier) != object {
					continue
				}
				switch {
				case len(value.Lhs) == len(value.Rhs):
					definitions = append(definitions, value.Rhs[position])
				case len(value.Rhs) == 1:
					definitions = append(definitions, value.Rhs[0])
				}
			}
		case *ast.ValueSpec:
			for position, name := range value.Names {
				if pass.TypesInfo.ObjectOf(name) == object && position < len(value.Values) {
					definitions = append(definitions, value.Values[position])
				}
			}
		}
		return true
	})
	return definitions
}
