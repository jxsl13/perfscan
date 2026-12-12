package checks

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6143 = register(&lint.Check{
	ID: "PS6143", Category: "verify", Slug: "toolchain-scoped-nan-quieting",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a bitwise floating-point Abs kernel quiets NaNs without release scoping",
		Text: `A hand-written absolute-value kernel that clears the sign bit already
preserves every NaN payload. Some kernels additionally detect NaNs and set the
quiet bit (0x00400000 for float32, 0x0008000000000000 for float64) to match a
reference oracle such as float32(math.Abs(float64(x))). Whether that oracle
quiets a signaling NaN is a property of the compiler lowering, not of the
language: owner issue #836 observed Go 1.26.6 on arm64 turn 0x7f800001 into
0x7fc00001 while Go 1.27.0 kept 0x7f800001. Under a toolchain that preserves
the payload the extra compare, mask and OR per element are redundant and make
the kernel disagree with its own oracle.

PS6143 reports, inside one function, a sign-clearing mask (x&0x7fffffff,
x&^0x80000000 or the float64 equivalents) together with an OR of the quiet bit
that is controlled by a NaN test (an unsigned compare against the exponent
mask, math.IsNaN, or x != x). Files whose build constraint already selects a Go
release (for example //go:build go1.27 or !go1.27) are treated as release
scoped and stay silent, as do sign clearing without quieting and quieting with
no sign clearing.

The advisory is toolchain and architecture specific: probe or prove the
oracle's signaling-NaN behavior on every supported release, keep the quieting
build only for releases whose oracle quiets, and validate with same-toolchain
object code, preallocated leaf benchmarks and complete-operation controls.
Language and library NaN payload guarantees differ, so there is no automatic
fix. Hand-written assembly kernels are not inspected.`,
		Before: `b := math.Float32bits(x) & 0x7fffffff
if b > 0x7f800000 {
	b |= 0x00400000 // match the oracle's quieting
}
return math.Float32frombits(b)`,
		After: `//go:build go1.27
// Oracle preserves signaling-NaN payloads on this release: sign clear only.
return math.Float32frombits(math.Float32bits(x) & 0x7fffffff)`,
		MeasuredWin: `Owner issue #836 reports Apple M2 Pro: a release-tagged Go 1.27 ARM64 NEON Abs kernel without NaN quieting removed four compares, four masks and four ORs per 16 values and measured median speedups of 1.518x at 2,048 elements, 1.011x at 65,536 and 1.019x at 349,440; the 8,388,608-element memory-bound control was neutral at 0.993x, all zero-allocation. These are attributed owner observations on an assembly kernel, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/836`,
	}, Analyzer: &analysis.Analyzer{Name: "PS6143", Doc: "bitwise Abs kernels with unscoped NaN quieting", Run: runPS6143},
})

var ps6143ReleaseConstraint = regexp.MustCompile(`\bgo1\.\d+\b`)

func runPS6143(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if ps6143ReleaseScoped(file) {
			continue
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			ps6143Function(pass, function.Body)
		}
	}
	return nil, nil
}

func ps6143ReleaseScoped(file *ast.File) bool {
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, comment := range group.List {
			if (strings.HasPrefix(comment.Text, "//go:build") || strings.HasPrefix(comment.Text, "// +build")) &&
				ps6143ReleaseConstraint.MatchString(comment.Text) {
				return true
			}
		}
	}
	return false
}

func ps6143Function(pass *analysis.Pass, body *ast.BlockStmt) {
	// cleared holds variables assigned a sign-cleared value, by width.
	cleared := map[types.Object]int{}
	ast.Inspect(body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			if len(value.Lhs) != 1 || len(value.Rhs) != 1 {
				return true
			}
			identifier, ok := ps2110Unparen(value.Lhs[0]).(*ast.Ident)
			if !ok {
				return true
			}
			object := pass.TypesInfo.ObjectOf(identifier)
			if width, ok := ps6143SignClear(pass, value); ok {
				cleared[object] = width
			} else if width, ok := ps6143SignClear(pass, ps2110Unparen(value.Rhs[0])); ok && (value.Tok == token.DEFINE || value.Tok == token.ASSIGN) {
				cleared[object] = width
			}
		case *ast.ValueSpec:
			for position, name := range value.Names {
				if position < len(value.Values) {
					if width, ok := ps6143SignClear(pass, ps2110Unparen(value.Values[position])); ok {
						cleared[pass.TypesInfo.ObjectOf(name)] = width
					}
				}
			}
		}
		return true
	})
	if len(cleared) == 0 {
		return
	}
	isCleared := func(expression ast.Expr, width int) bool {
		expression = ps2110Unparen(expression)
		if identifier, ok := expression.(*ast.Ident); ok {
			return cleared[pass.TypesInfo.ObjectOf(identifier)] == width
		}
		got, ok := ps6143SignClear(pass, expression)
		return ok && got == width
	}
	var visit func(node ast.Node, guarded map[int]bool) bool
	visit = func(node ast.Node, guarded map[int]bool) bool {
		switch value := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.IfStmt:
			if value.Init != nil {
				ast.Inspect(value.Init, func(child ast.Node) bool { return visit(child, guarded) })
			}
			inner := guarded
			if widths := ps6143NaNTest(pass, value.Cond); len(widths) != 0 {
				inner = map[int]bool{}
				for width := range guarded {
					inner[width] = true
				}
				for width := range widths {
					inner[width] = true
				}
			}
			ast.Inspect(value.Body, func(child ast.Node) bool { return visit(child, inner) })
			if value.Else != nil {
				ast.Inspect(value.Else, func(child ast.Node) bool { return visit(child, guarded) })
			}
			return false
		}
		if width, operand, ok := ps6143QuietOr(pass, node); ok && guarded[width] && isCleared(operand, width) {
			pass.Report(analysis.Diagnostic{
				Pos: node.Pos(), End: node.End(),
				Message: "bitwise Abs kernel quiets NaNs after clearing the sign bit: sign clearing already preserves the payload, and whether the reference oracle quiets signaling NaNs depends on the Go release and architecture; " +
					"keep the quieting only in release-scoped builds whose oracle quiets, proven by an object-code probe and leaf plus complete-operation benchmarks (advisory, no automatic fix)",
			})
		}
		return true
	}
	ast.Inspect(body, func(node ast.Node) bool { return visit(node, map[int]bool{}) })
}

// ps6143Width returns 32 or 64 for uint32/uint64-typed expressions.
func ps6143Width(pass *analysis.Pass, expression ast.Expr) int {
	typ := pass.TypesInfo.TypeOf(expression)
	if typ == nil {
		return 0
	}
	basic, ok := typ.Underlying().(*types.Basic)
	if !ok {
		return 0
	}
	switch basic.Kind() {
	case types.Uint32:
		return 32
	case types.Uint64:
		return 64
	}
	return 0
}

func ps6143Constant(pass *analysis.Pass, expression ast.Expr) (uint64, bool) {
	value := pass.TypesInfo.Types[expression].Value
	if value == nil {
		return 0, false
	}
	return constant.Uint64Val(constant.ToInt(value))
}

func ps6143SignClear(pass *analysis.Pass, node ast.Node) (int, bool) {
	var op token.Token
	var left, right ast.Expr
	switch value := node.(type) {
	case *ast.BinaryExpr:
		op, left, right = value.Op, value.X, value.Y
	case *ast.AssignStmt:
		if len(value.Lhs) != 1 || len(value.Rhs) != 1 {
			return 0, false
		}
		switch value.Tok {
		case token.AND_ASSIGN:
			op = token.AND
		case token.AND_NOT_ASSIGN:
			op = token.AND_NOT
		default:
			return 0, false
		}
		left, right = value.Lhs[0], value.Rhs[0]
	default:
		return 0, false
	}
	width := ps6143Width(pass, left)
	mask, ok := ps6143Constant(pass, right)
	if !ok && op == token.AND {
		// Accept the mask on either side of a commutative AND.
		left, right = right, left
		width = ps6143Width(pass, left)
		mask, ok = ps6143Constant(pass, right)
	}
	if !ok || width == 0 {
		return 0, false
	}
	sign := uint64(1) << (width - 1)
	switch {
	case op == token.AND && mask == sign-1:
		return width, true
	case op == token.AND_NOT && mask == sign:
		return width, true
	}
	return 0, false
}

// ps6143QuietOr matches value|quietBit or value |= quietBit and returns the
// width and the non-constant operand.
func ps6143QuietOr(pass *analysis.Pass, node ast.Node) (int, ast.Expr, bool) {
	var left, right ast.Expr
	switch value := node.(type) {
	case *ast.BinaryExpr:
		if value.Op != token.OR {
			return 0, nil, false
		}
		left, right = value.X, value.Y
	case *ast.AssignStmt:
		if value.Tok != token.OR_ASSIGN || len(value.Lhs) != 1 || len(value.Rhs) != 1 {
			return 0, nil, false
		}
		left, right = value.Lhs[0], value.Rhs[0]
	default:
		return 0, nil, false
	}
	for range 2 {
		if width := ps6143Width(pass, left); width != 0 {
			if bit, ok := ps6143Constant(pass, right); ok && bit == ps6143QuietBit(width) {
				return width, left, true
			}
		}
		left, right = right, left
	}
	return 0, nil, false
}

func ps6143QuietBit(width int) uint64 {
	if width == 32 {
		return 0x00400000
	}
	return 0x0008000000000000
}

func ps6143ExponentMask(width int) uint64 {
	if width == 32 {
		return 0x7f800000
	}
	return 0x7ff0000000000000
}

// ps6143NaNTest returns the float widths a condition tests for NaN.
func ps6143NaNTest(pass *analysis.Pass, condition ast.Expr) map[int]bool {
	widths := map[int]bool{}
	ast.Inspect(condition, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.BinaryExpr:
			switch value.Op {
			case token.GTR, token.LSS:
				for _, pair := range [][2]ast.Expr{{value.X, value.Y}, {value.Y, value.X}} {
					width := ps6143Width(pass, pair[0])
					limit, ok := ps6143Constant(pass, pair[1])
					// bits > exp  or  exp < bits
					greater := value.Op == token.GTR && pair[0] == value.X || value.Op == token.LSS && pair[0] == value.Y
					if width != 0 && ok && greater && limit == ps6143ExponentMask(width) {
						widths[width] = true
					}
				}
			case token.NEQ:
				if types.ExprString(value.X) == types.ExprString(value.Y) {
					if width := ps6143FloatWidth(pass, value.X); width != 0 {
						widths[width] = true
					}
				}
			}
		case *ast.CallExpr:
			if callee, _, ok := typedCallee(pass, value.Fun); ok && callee.FullName() == "math.IsNaN" {
				widths[64] = true
				widths[32] = true
			}
		}
		return true
	})
	return widths
}

func ps6143FloatWidth(pass *analysis.Pass, expression ast.Expr) int {
	typ := pass.TypesInfo.TypeOf(expression)
	if typ == nil {
		return 0
	}
	if basic, ok := typ.Underlying().(*types.Basic); ok {
		switch basic.Kind() {
		case types.Float32:
			return 32
		case types.Float64:
			return 64
		}
	}
	return 0
}
