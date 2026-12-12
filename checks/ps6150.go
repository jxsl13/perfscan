package checks

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6150 = register(&lint.Check{
	ID: "PS6150", Category: "verify", Slug: "arithmetic-lookup-blocks-simd",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a nested hot loop reads a lookup table that is exact integer arithmetic",
		Text: `PS6150 reports a read, inside a nested loop, of a package-level
integer array (one or two dimensions, at most 4096 entries) whose every entry
is filled in init() by full-range loops from a short side-effect-free integer
expression of the loop indices, and which is written nowhere else. Such a
table can block lane-parallel SIMD on targets without a general byte gather
(for example ARM64 NEON), while the reconstructing expression maps onto
vector adds, shifts and multiplies. The diagnostic prints the expression.

Tables filled from calls, other variables or partial ranges, tables written
outside their init loop, literal tables, and reads outside nested loops stay
silent. The reconstruction must preserve the original modular width and
signedness of the element type.

Do not replace tables unconditionally: a table can stay superior when it fits
cache and the ISA has an efficient gather, or when the arithmetic is longer
than the memory operations it saves. Require a supported vector expression,
a profile showing the loop is hot and a benchmark gate. There is no
automatic fix.`,
		Before: `var pow3 [256][5]int8 // filled in init from (b*3^k)>>8-style arithmetic
for _, b := range packed {
	for k := range 5 { sum += float32(pow3[b][k]) * x[i] }
}`,
		After: `// Reconstruct pow3[b][k] lane-parallel from the same exact integer
// expression in the SIMD leaf; keep the table where gathers are cheap.`,
		MeasuredWin: "Owner issue #816 reports Apple M2 Pro TQ1_0 fused NEON leaf with arithmetic reconstruction instead of a 256x5 int8 table: K4096 leaf 6.047 us to 1.080 us (-82.15%), M1/N64/K1024 100.11 us to 17.44 us, M1/N4096/K1024 2603.1 us to 636.4 us, allocations neutral; the leaf also vectorizes conversion and accumulation, so lookup removal alone does not explain the delta. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/816",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6150", Doc: "nested-loop reads of exact-arithmetic lookup tables", Run: runPS6150},
})

func runPS6150(pass *analysis.Pass) (any, error) {
	tables := arithmeticTables(pass)
	if len(tables) == 0 {
		return nil, nil
	}
	packedLoops(pass, func(_ ast.Node, body *ast.BlockStmt, depth int) {
		if depth == 0 {
			return
		}
		skip := map[ast.Node]bool{}
		packedDirect(body, func(node ast.Node) {
			index, ok := node.(*ast.IndexExpr)
			if !ok {
				return
			}
			// Report the outermost index of a 2-D read once.
			if inner, ok := ps2110Unparen(index.X).(*ast.IndexExpr); ok {
				skip[inner] = true
			}
			if skip[index] {
				return
			}
			table, ok := tables[ps6150Object(pass, index.X)]
			if !ok || index.Pos() >= table.init.Pos() && index.End() <= table.init.End() {
				return
			}
			pass.Report(analysis.Diagnostic{
				Pos: index.Pos(), End: index.End(),
				Message: "nested loop reads lookup table " + table.name + " whose entries are exactly " + table.expression +
					"; on targets without an efficient gather the table can block lane-parallel SIMD, so screen an arithmetic reconstruction that preserves the element width and signedness behind a benchmark gate (advisory, no automatic fix)",
			})
		})
	})
	return nil, nil
}

func ps6150Object(pass *analysis.Pass, expression ast.Expr) types.Object {
	expression = ps2110Unparen(expression)
	for {
		index, ok := expression.(*ast.IndexExpr)
		if !ok {
			break
		}
		expression = ps2110Unparen(index.X)
	}
	if identifier, ok := expression.(*ast.Ident); ok {
		return pass.TypesInfo.ObjectOf(identifier)
	}
	return nil
}

type arithmeticTable struct {
	name, expression string
	declaration      *ast.Ident
	init             *ast.FuncDecl
}

// arithmeticTables finds package-level integer arrays fully filled in init()
// from an index-only integer expression and written nowhere else.
func arithmeticTables(pass *analysis.Pass) map[types.Object]arithmeticTable {
	candidates := map[types.Object]*ast.Ident{}
	for _, file := range pass.Files {
		for _, declaration := range file.Decls {
			general, ok := declaration.(*ast.GenDecl)
			if !ok || general.Tok != token.VAR {
				continue
			}
			for _, spec := range general.Specs {
				value := spec.(*ast.ValueSpec)
				if len(value.Values) != 0 {
					continue
				}
				for _, name := range value.Names {
					object := pass.TypesInfo.Defs[name]
					if object != nil && ps6150TableShape(object.Type()) {
						candidates[object] = name
					}
				}
			}
		}
	}
	tables := map[types.Object]arithmeticTable{}
	if len(candidates) == 0 {
		return tables
	}
	writes := map[types.Object]int{}
	fills := map[types.Object]arithmeticTable{}
	for _, file := range pass.Files {
		for _, declaration := range file.Decls {
			function, isFunc := declaration.(*ast.FuncDecl)
			ast.Inspect(declaration, func(node ast.Node) bool {
				switch value := node.(type) {
				case *ast.AssignStmt:
					for _, target := range value.Lhs {
						if object := ps6150Object(pass, target); candidates[object] != nil {
							writes[object]++
						}
					}
				case *ast.IncDecStmt:
					if object := ps6150Object(pass, value.X); candidates[object] != nil {
						writes[object]++
					}
				case *ast.UnaryExpr:
					if value.Op == token.AND {
						if object := ps6150Object(pass, value.X); candidates[object] != nil {
							writes[object] += 2 // address taken: unknown writes
						}
					}
				case *ast.CallExpr:
					// copy(T[:], ...) and similar slice writes.
					for _, argument := range value.Args {
						if slice, ok := ps2110Unparen(argument).(*ast.SliceExpr); ok {
							if object := ps6150Object(pass, slice.X); candidates[object] != nil {
								writes[object] += 2
							}
						}
					}
				case *ast.ForStmt, *ast.RangeStmt:
					if isFunc && function.Name.Name == "init" && function.Recv == nil {
						if object, expression, ok := ps6150Fill(pass, node, candidates); ok {
							fills[object] = arithmeticTable{name: candidates[object].Name, expression: expression, declaration: candidates[object], init: function}
						}
					}
				}
				return true
			})
		}
	}
	for object, table := range fills {
		if writes[object] == 1 {
			tables[object] = table
		}
	}
	return tables
}

func ps6150TableShape(typ types.Type) bool {
	total := int64(1)
	for depth := 0; depth < 2; depth++ {
		array, ok := typ.Underlying().(*types.Array)
		if !ok {
			if depth == 0 {
				return false
			}
			break
		}
		total *= array.Len()
		typ = array.Elem()
	}
	basic, ok := typ.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsInteger != 0 && total > 0 && total <= 4096
}

// ps6150Fill matches full-range loops (nested once for 2-D tables) whose
// innermost body is exactly T[i] = e or T[i][j] = e with e over i, j and
// constants only.
func ps6150Fill(pass *analysis.Pass, loop ast.Node, candidates map[types.Object]*ast.Ident) (types.Object, string, bool) {
	var indices []types.Object
	var lengths []int64
	current := loop
	var body *ast.BlockStmt
	for {
		variable, length, inner, ok := ps6150FullRange(pass, current)
		if !ok {
			return nil, "", false
		}
		indices = append(indices, variable)
		lengths = append(lengths, length)
		body = inner
		if len(body.List) != 1 {
			return nil, "", false
		}
		next, nested := body.List[0].(*ast.ForStmt)
		if nested {
			current = next
			continue
		}
		if ranged, nested := body.List[0].(*ast.RangeStmt); nested {
			current = ranged
			continue
		}
		break
	}
	assign, ok := body.List[0].(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || len(indices) > 2 {
		return nil, "", false
	}
	// Target must index the table with the loop variables in order.
	target := ps2110Unparen(assign.Lhs[0])
	for position := len(indices) - 1; position >= 0; position-- {
		index, ok := target.(*ast.IndexExpr)
		if !ok {
			return nil, "", false
		}
		identifier, ok := ps2110Unparen(index.Index).(*ast.Ident)
		if !ok || pass.TypesInfo.ObjectOf(identifier) != indices[position] {
			return nil, "", false
		}
		target = ps2110Unparen(index.X)
	}
	identifier, ok := target.(*ast.Ident)
	if !ok {
		return nil, "", false
	}
	object := pass.TypesInfo.ObjectOf(identifier)
	if candidates[object] == nil {
		return nil, "", false
	}
	// Every dimension must be covered.
	typ := object.Type()
	for _, length := range lengths {
		array, ok := typ.Underlying().(*types.Array)
		if !ok || array.Len() != length {
			return nil, "", false
		}
		typ = array.Elem()
	}
	if _, ok := typ.Underlying().(*types.Array); ok {
		return nil, "", false
	}
	allowed := map[types.Object]bool{}
	for _, index := range indices {
		allowed[index] = true
	}
	if !ps6150PureIntegerExpression(pass, assign.Rhs[0], allowed, 0) {
		return nil, "", false
	}
	return object, types.ExprString(assign.Rhs[0]), true
}

// ps6150FullRange returns the index variable and the literal length of
// `for i := range N`, `for i := range T` or `for i := 0; i < N; i++`.
func ps6150FullRange(pass *analysis.Pass, loop ast.Node) (types.Object, int64, *ast.BlockStmt, bool) {
	switch value := loop.(type) {
	case *ast.RangeStmt:
		identifier, ok := value.Key.(*ast.Ident)
		if !ok || value.Value != nil || value.Tok != token.DEFINE {
			return nil, 0, nil, false
		}
		variable := pass.TypesInfo.ObjectOf(identifier)
		if n, ok := packedConstant(pass, value.X); ok {
			return variable, int64(n), value.Body, !ps6146Written(pass, value.Body, variable)
		}
		typ := pass.TypesInfo.TypeOf(value.X)
		if typ == nil {
			return nil, 0, nil, false
		}
		if pointer, ok := typ.Underlying().(*types.Pointer); ok {
			typ = pointer.Elem()
		}
		if array, ok := typ.Underlying().(*types.Array); ok {
			return variable, array.Len(), value.Body, !ps6146Written(pass, value.Body, variable)
		}
	case *ast.ForStmt:
		start, step, trips, ok := ps6150CountedFor(pass, value)
		if !ok || start != 0 || step != 1 {
			return nil, 0, nil, false
		}
		init := value.Init.(*ast.AssignStmt)
		return pass.TypesInfo.ObjectOf(init.Lhs[0].(*ast.Ident)), int64(trips), value.Body, true
	}
	return nil, 0, nil, false
}

func ps6150CountedFor(pass *analysis.Pass, loop *ast.ForStmt) (start, step, trips uint64, ok bool) {
	init, isAssign := loop.Init.(*ast.AssignStmt)
	if !isAssign || len(init.Lhs) != 1 || len(init.Rhs) != 1 || init.Tok != token.DEFINE {
		return 0, 0, 0, false
	}
	identifier, isIdent := init.Lhs[0].(*ast.Ident)
	if !isIdent {
		return 0, 0, 0, false
	}
	return packedCountedLoop(pass, pass.TypesInfo.ObjectOf(identifier))
}

// ps6150PureIntegerExpression accepts constants, the allowed index
// variables, integer arithmetic/bitwise operators and integer conversions.
func ps6150PureIntegerExpression(pass *analysis.Pass, expression ast.Expr, allowed map[types.Object]bool, depth int) bool {
	if depth > 16 {
		return false
	}
	if pass.TypesInfo.Types[expression].Value != nil {
		return true
	}
	switch value := expression.(type) {
	case *ast.ParenExpr:
		return ps6150PureIntegerExpression(pass, value.X, allowed, depth+1)
	case *ast.Ident:
		return allowed[pass.TypesInfo.ObjectOf(value)]
	case *ast.UnaryExpr:
		return (value.Op == token.SUB || value.Op == token.XOR || value.Op == token.ADD) && ps6150PureIntegerExpression(pass, value.X, allowed, depth+1)
	case *ast.BinaryExpr:
		switch value.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM, token.AND, token.OR, token.XOR, token.SHL, token.SHR, token.AND_NOT:
			return ps6150PureIntegerExpression(pass, value.X, allowed, depth+1) && ps6150PureIntegerExpression(pass, value.Y, allowed, depth+1)
		}
	case *ast.CallExpr:
		if len(value.Args) != 1 || !pass.TypesInfo.Types[value.Fun].IsType() {
			return false
		}
		basic, ok := pass.TypesInfo.TypeOf(value).Underlying().(*types.Basic)
		return ok && basic.Info()&types.IsInteger != 0 && ps6150PureIntegerExpression(pass, value.Args[0], allowed, depth+1)
	}
	return false
}
