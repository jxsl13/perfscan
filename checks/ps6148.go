package checks

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6148 = register(&lint.Check{
	ID: "PS6148", Category: "verify", Slug: "scalar-two-bit-plane-dot",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a row dot decodes interleaved 2-bit planes in scalar code",
		Text: `PS6148 reports a loop that decodes all four 2-bit fields of one 8-bit
packed value (b>>0&3, b>>2&3, b>>4&3, b>>6&3, written out or produced by a
nested shift loop stepping by two), converts the decoded value to floating
point, and accumulates a floating-point product in the same loop. This is
the scalar interleaved 2-bit plane row dot that an ARM64 leaf can fuse: load
16 packed bytes, produce four signed byte vectors with vector shift, mask and
bias, apply the block scale in F32 and accumulate in independent wider
vector accumulators, without materializing weights or requantizing direct
F32 activations.

Packages that already contain an *_arm64.s file stay silent, because their
scalar loop is likely the portable oracle of an existing leaf. Partial plane
sets, decoded fields that never become floating point, loops without a
floating-point accumulation and wider packed values also stay silent.

Recommend a fused architecture leaf behind a dtype/shape dispatch gate, not
an automatic rewrite. Preserve the format-specific meaning of raw code 3,
scale precision before widening, and the portable path for other targets;
demand arbitrary raw-code, cancellation-heavy, zero-allocation and
same-semantics benchmark gates.`,
		Before: `for i, b := range packed {
	for s := 0; s < 8; s += 2 {
		w := float32(int8(b>>s&3)-1) * d
		sum += w * x[4*i+s/2]
	}
}`,
		After: `// arm64: fused leaf decodes 16 bytes into four signed byte vectors,
// applies d in F32 and accumulates with independent wide accumulators;
// other targets keep the portable loop.`,
		MeasuredWin: "Owner issue #818 reports Apple M2 Pro / Go 1.26.6 TQ2_0 fused ARM64 leaf: K4096 row leaf 4805.5 ns to 734.5 ns (6.54x, p=0.000, n=10), M1 N64 K1024 76.28 us to 11.91 us, M1 N4096 K1024 716.4 us to 175.4 us, leaf allocations 0. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/818",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6148", Doc: "scalar interleaved 2-bit plane decode in a row dot", Run: runPS6148},
})

func runPS6148(pass *analysis.Pass) (any, error) {
	if packedHasARM64Assembly(pass) {
		return nil, nil
	}
	var reported []ast.Node
	packedLoops(pass, func(loop ast.Node, body *ast.BlockStmt, _ int) {
		for _, outer := range reported {
			if loop.Pos() >= outer.Pos() && loop.End() <= outer.End() {
				return
			}
		}
		if !packedFloatAccumulation(pass, body) {
			return
		}
		shifts := map[string]map[uint64]bool{}
		var first ast.Node
		ast.Inspect(body, func(node ast.Node) bool {
			if _, ok := node.(*ast.FuncLit); ok {
				return false
			}
			expression, ok := node.(ast.Expr)
			if !ok {
				return true
			}
			key, planes, ok := ps6148Planes(pass, expression)
			if !ok || !packedConvertedToFloat(pass, body, expression) {
				return true
			}
			if shifts[key] == nil {
				shifts[key] = map[uint64]bool{}
			}
			for _, shift := range planes {
				shifts[key][shift] = true
			}
			if first == nil {
				first = expression
			}
			return true
		})
		for key, set := range shifts {
			if set[0] && set[2] && set[4] && set[6] {
				reported = append(reported, loop)
				pass.Report(analysis.Diagnostic{
					Pos: loop.Pos(), End: body.Lbrace,
					Message: "row-dot loop decodes all four interleaved 2-bit planes of packed byte " + key + " in scalar code; " +
						"screen a fused ARM64 leaf (vector shift/mask/bias, F32 scale, independent wide accumulators) behind a dtype/shape dispatch gate, preserving raw code 3 and the portable path (advisory, no automatic fix)",
				})
				return
			}
		}
	})
	return nil, nil
}

// ps6148Planes matches b>>k&3 for literal k, or b>>s&3 / b>>(2*j)&3 where s
// steps 0,2,4,6 or j ranges over 4, and returns the covered shifts.
func ps6148Planes(pass *analysis.Pass, expression ast.Expr) (string, []uint64, bool) {
	binary, ok := expression.(*ast.BinaryExpr)
	if !ok || binary.Op != token.AND {
		return "", nil, false
	}
	if mask, ok := packedConstant(pass, binary.Y); !ok || mask != 3 {
		return "", nil, false
	}
	if field, ok := packedSubfield(pass, binary); ok && packedWidth(pass, field.base) == 8 && field.shift <= 6 && field.shift%2 == 0 {
		return field.key, []uint64{field.shift}, true
	}
	shifted, ok := packedStrip(pass, binary.X).(*ast.BinaryExpr)
	if !ok || shifted.Op != token.SHR {
		return "", nil, false
	}
	base, ok := packedBase(pass, shifted.X)
	if !ok || packedWidth(pass, base) != 8 {
		return "", nil, false
	}
	amount := packedStrip(pass, shifted.Y)
	scale := uint64(1)
	if product, ok := amount.(*ast.BinaryExpr); ok && product.Op == token.MUL {
		for _, pair := range [][2]ast.Expr{{product.X, product.Y}, {product.Y, product.X}} {
			if two, ok := packedConstant(pass, pair[0]); ok && two == 2 {
				amount, scale = packedStrip(pass, pair[1]), 2
				break
			}
		}
	}
	identifier, ok := amount.(*ast.Ident)
	if !ok {
		return "", nil, false
	}
	variable := pass.TypesInfo.ObjectOf(identifier)
	start, step, trips, ok := packedCountedLoop(pass, variable)
	if !ok {
		return "", nil, false
	}
	var planes []uint64
	for trip := range trips {
		planes = append(planes, (start+trip*step)*scale)
	}
	return types.ExprString(base), planes, true
}

// packedCountedLoop finds the loop declaring variable as its index and
// returns literal start, step and trip count for `for v := a; v < b; v += c`
// (c may be ++) or `for v := range n`.
func packedCountedLoop(pass *analysis.Pass, variable types.Object) (start, step, trips uint64, ok bool) {
	if variable == nil {
		return 0, 0, 0, false
	}
	for _, file := range pass.Files {
		if variable.Pos() < file.Pos() || variable.Pos() > file.End() {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if ok {
				return false
			}
			switch loop := node.(type) {
			case *ast.RangeStmt:
				identifier, isIdent := loop.Key.(*ast.Ident)
				if !isIdent || pass.TypesInfo.ObjectOf(identifier) != variable || loop.Value != nil {
					return true
				}
				if n, isConst := packedConstant(pass, loop.X); isConst && n <= 16 && !ps6146Written(pass, loop.Body, variable) {
					start, step, trips, ok = 0, 1, n, true
				}
			case *ast.ForStmt:
				init, isAssign := loop.Init.(*ast.AssignStmt)
				if !isAssign || len(init.Lhs) != 1 || len(init.Rhs) != 1 || init.Tok != token.DEFINE {
					return true
				}
				identifier, isIdent := init.Lhs[0].(*ast.Ident)
				if !isIdent || pass.TypesInfo.ObjectOf(identifier) != variable || ps6146Written(pass, loop.Body, variable) {
					return true
				}
				first, isConst := packedConstant(pass, init.Rhs[0])
				condition, isBinary := ps2110Unparen(loop.Cond).(*ast.BinaryExpr)
				if !isConst || !isBinary || condition.Op != token.LSS {
					return true
				}
				if left, isIdent := ps2110Unparen(condition.X).(*ast.Ident); !isIdent || pass.TypesInfo.ObjectOf(left) != variable {
					return true
				}
				limit, isConst := packedConstant(pass, condition.Y)
				if !isConst || limit <= first || limit > 64 {
					return true
				}
				increment := uint64(0)
				switch post := loop.Post.(type) {
				case *ast.IncDecStmt:
					if post.Tok == token.INC {
						increment = 1
					}
				case *ast.AssignStmt:
					if post.Tok == token.ADD_ASSIGN && len(post.Rhs) == 1 {
						increment, _ = packedConstant(pass, post.Rhs[0])
					}
				}
				if increment == 0 {
					return true
				}
				start, step, trips, ok = first, increment, (limit-first+increment-1)/increment, true
			}
			return true
		})
	}
	return start, step, trips, ok
}

func packedHasARM64Assembly(pass *analysis.Pass) bool {
	return slices.ContainsFunc(slices.Concat(pass.OtherFiles, pass.IgnoredFiles), func(name string) bool {
		return strings.HasSuffix(name, "_arm64.s")
	})
}

// packedFloatAccumulation reports whether body accumulates a floating-point
// product (acc += a*b or acc = acc + a*b).
func packedFloatAccumulation(pass *analysis.Pass, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		assign, ok := node.(*ast.AssignStmt)
		if found || !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || !ps6142Float(pass, assign.Lhs[0]) {
			return !found
		}
		rhs := ps2110Unparen(assign.Rhs[0])
		switch assign.Tok {
		case token.ADD_ASSIGN, token.SUB_ASSIGN:
		case token.ASSIGN:
			// acc = acc + a*b (+ c*d ...): the accumulator is the leftmost term.
			leftmost := rhs
			for {
				sum, ok := ps2110Unparen(leftmost).(*ast.BinaryExpr)
				if !ok || sum.Op != token.ADD {
					break
				}
				leftmost = sum.X
			}
			if leftmost == rhs || types.ExprString(ps2110Unparen(leftmost)) != types.ExprString(assign.Lhs[0]) {
				return true
			}
		default:
			return true
		}
		ast.Inspect(rhs, func(child ast.Node) bool {
			if product, ok := child.(*ast.BinaryExpr); ok && product.Op == token.MUL && ps6142Float(pass, product) {
				found = true
			}
			return !found
		})
		return !found
	})
	return found
}

// packedConvertedToFloat reports whether expression is the operand (possibly
// after integer arithmetic) of a floating-point conversion within body.
func packedConvertedToFloat(pass *analysis.Pass, body *ast.BlockStmt, target ast.Expr) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if found || !ok || len(call.Args) != 1 || !pass.TypesInfo.Types[call.Fun].IsType() || !ps6142Float(pass, call) || ps6142Float(pass, call.Args[0]) {
			return !found
		}
		ast.Inspect(call.Args[0], func(child ast.Node) bool {
			if child == ast.Node(target) {
				found = true
			}
			return !found
		})
		return !found
	})
	return found
}
