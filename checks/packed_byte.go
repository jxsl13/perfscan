package checks

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// Shared helpers for the packed-byte decode advisories (PS6145-PS6149).

// packedStrip removes parentheses and value conversions.
func packedStrip(pass *analysis.Pass, expression ast.Expr) ast.Expr {
	for {
		expression = ps2110Unparen(expression)
		call, ok := expression.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !pass.TypesInfo.Types[call.Fun].IsType() {
			return expression
		}
		expression = call.Args[0]
	}
}

func packedConstant(pass *analysis.Pass, expression ast.Expr) (uint64, bool) {
	value := pass.TypesInfo.Types[expression].Value
	if value == nil || value.Kind() != constant.Int {
		return 0, false
	}
	return constant.Uint64Val(value)
}

func packedUnsigned(pass *analysis.Pass, expression ast.Expr) bool {
	typ := pass.TypesInfo.TypeOf(expression)
	if typ == nil {
		return false
	}
	basic, ok := typ.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsUnsigned != 0
}

// packedField describes base>>shift&mask over an unsigned packed value.
type packedField struct {
	base        ast.Expr
	key         string
	shift, mask uint64
	masked      bool
}

// packedSubfield recognizes b&m, b>>s, b>>s&m and (b&m)>>s forms (through
// conversions) where b is a non-constant unsigned value.
func packedSubfield(pass *analysis.Pass, expression ast.Expr) (packedField, bool) {
	expression = packedStrip(pass, expression)
	binary, ok := expression.(*ast.BinaryExpr)
	if !ok {
		return packedField{}, false
	}
	switch binary.Op {
	case token.AND:
		for _, pair := range [][2]ast.Expr{{binary.X, binary.Y}, {binary.Y, binary.X}} {
			mask, ok := packedConstant(pass, pair[1])
			if !ok || mask == 0 {
				continue
			}
			inner := packedStrip(pass, pair[0])
			if shifted, ok := inner.(*ast.BinaryExpr); ok && shifted.Op == token.SHR {
				if shift, ok := packedConstant(pass, shifted.Y); ok {
					if base, ok := packedBase(pass, shifted.X); ok {
						return packedField{base: base, key: types.ExprString(base), shift: shift, mask: mask, masked: true}, true
					}
				}
				return packedField{}, false
			}
			if base, ok := packedBase(pass, inner); ok {
				return packedField{base: base, key: types.ExprString(base), mask: mask, masked: true}, true
			}
		}
	case token.SHR:
		shift, ok := packedConstant(pass, binary.Y)
		if !ok || shift == 0 {
			return packedField{}, false
		}
		if base, ok := packedBase(pass, binary.X); ok {
			return packedField{base: base, key: types.ExprString(base), shift: shift}, true
		}
	}
	return packedField{}, false
}

func packedBase(pass *analysis.Pass, expression ast.Expr) (ast.Expr, bool) {
	expression = packedStrip(pass, expression)
	if pass.TypesInfo.Types[expression].Value != nil || !packedUnsigned(pass, expression) {
		return nil, false
	}
	switch expression.(type) {
	case *ast.Ident, *ast.IndexExpr, *ast.SelectorExpr:
		return expression, true
	}
	return nil, false
}

// packedWidth returns the bit width of an unsigned expression's type.
func packedWidth(pass *analysis.Pass, expression ast.Expr) uint64 {
	if pass.TypesSizes == nil {
		return 0
	}
	typ := pass.TypesInfo.TypeOf(expression)
	if typ == nil {
		return 0
	}
	return uint64(pass.TypesSizes.Sizeof(typ)) * 8
}

// packedLoops calls visit for every for/range loop body together with the
// number of enclosing loops in the same function (closures reset the count).
func packedLoops(pass *analysis.Pass, visit func(loop ast.Node, body *ast.BlockStmt, depth int)) {
	for _, file := range pass.Files {
		depth := 0
		var walk func(node ast.Node) bool
		walk = func(node ast.Node) bool {
			switch value := node.(type) {
			case *ast.FuncLit:
				saved := depth
				depth = 0
				ast.Inspect(value.Body, walk)
				depth = saved
				return false
			case *ast.ForStmt:
				visit(value, value.Body, depth)
				depth++
				ast.Inspect(value.Body, walk)
				depth--
				return false
			case *ast.RangeStmt:
				visit(value, value.Body, depth)
				depth++
				ast.Inspect(value.Body, walk)
				depth--
				return false
			}
			return true
		}
		ast.Inspect(file, walk)
	}
}

// packedDirect inspects body without descending into nested loops or closures.
func packedDirect(body *ast.BlockStmt, visit func(node ast.Node)) {
	ast.Inspect(body, func(node ast.Node) bool {
		switch node.(type) {
		case *ast.FuncLit, *ast.ForStmt, *ast.RangeStmt:
			if node != ast.Node(body) {
				return false
			}
		}
		if node != nil {
			visit(node)
		}
		return true
	})
}

// packedTableObject returns the variable a table index expression reads and
// its fixed array length (0 when not an array).
func packedTableObject(pass *analysis.Pass, expression ast.Expr) (types.Object, int64) {
	expression = ps2110Unparen(expression)
	var object types.Object
	switch value := expression.(type) {
	case *ast.Ident:
		object = pass.TypesInfo.ObjectOf(value)
	case *ast.SelectorExpr:
		object = pass.TypesInfo.ObjectOf(value.Sel)
	default:
		return nil, 0
	}
	if _, ok := object.(*types.Var); !ok {
		return nil, 0
	}
	typ := pass.TypesInfo.TypeOf(expression)
	if typ == nil {
		return object, 0
	}
	if pointer, ok := typ.Underlying().(*types.Pointer); ok {
		typ = pointer.Elem()
	}
	if array, ok := typ.Underlying().(*types.Array); ok {
		return object, array.Len()
	}
	return object, 0
}
