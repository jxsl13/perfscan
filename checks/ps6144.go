package checks

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6144 = register(&lint.Check{
	ID: "PS6144", Category: "verify", Slug: "arm64-tiny-fixed-trip-loop",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "an ARM64 assembly loop runs a literal two-to-four trip count",
		Text: `PS6144 inspects package-owned *_arm64.s files joined to a typed,
non-generic, body-less Go function declaration. It reports a loop whose
counter is initialized immediately before the loop label from a literal 2, 3
or 4 (MOVD $k, Rc) and whose only backedge is SUBS $1, Rc, Rc followed by
BNE to that label. Duplicating the body k times removes the counter
initialization, k decrements and k-1 taken branches per execution without
changing loads, arithmetic or results.

The body must be straight-line: any other label, branch, call, return, raw
WORD opcode or other use of the counter register is a proof barrier, as is a
package-local textflag.h or unsupported preprocessing. The expanded body is
capped at 64 instructions. The diagnostic says whether the loop is nested
under an outer backedge; a loop that runs once per call is a weaker
candidate.

This is an advisory benchmark candidate, not a rewrite: instruction-cache,
decoder and code-size effects still require measurement, and the rolled form
can win. Keep it with a //perfscan:ignore PS6144 suppression that records the
benchmark reason. Widening independent loads in the same edit is a separate
experiment (owner issue #805 measured MOVHU pairs replaced by MOVWU plus shifts
as a regression).`,
		Before:      "MOVD $2, R7\ninner:\n// gather/decode/dot body\nSUBS $1, R7, R7\nBNE inner",
		After:       "// body copy 1\n// body copy 2 (benchmark candidate; keep the rolled form if it wins)",
		MeasuredWin: "Owner issue #805 reports Apple M2 Pro / Go 1.26.6 IQ2_XS K=4096 fused row dot medians 892.0 ns/op looped versus 862.9 ns/op with the two-iteration inner loop duplicated (about 3.3% faster, 0 allocations in both). These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/805",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6144", Doc: "ARM64 assembly loops with literal 2-4 trip counts", Run: runPS6144},
})

type ps6144Finding struct {
	symbol                    string
	offset, trips, body, nest int
}

func runPS6144(pass *analysis.Pass) (any, error) {
	decls := ps6144NativeDecls(pass)
	files := slices.Concat(pass.OtherFiles, pass.IgnoredFiles)
	seen := make(map[string]bool, len(files))
	for _, name := range files {
		if !strings.HasSuffix(name, "_arm64.s") || seen[name] {
			continue
		}
		seen[name] = true
		data, err := ps6053ReadFile(pass, name)
		if err != nil || len(data) > 1<<20 {
			continue
		}
		if _, e := os.Lstat(filepath.Join(filepath.Dir(name), "textflag.h")); !os.IsNotExist(e) {
			continue
		}
		for _, finding := range ps6144Analyze(string(data)) {
			fn := decls[finding.symbol]
			if fn == nil {
				continue
			}
			tokenFile := pass.Fset.AddFile(name, -1, len(data))
			tokenFile.SetLinesForContent(data)
			nesting := "and runs once per call (weaker candidate)"
			if finding.nest != 0 {
				nesting = "nested under an outer loop"
			}
			removable := 1 + 2*finding.trips - 1
			growth := finding.body * (finding.trips - 1)
			pass.Report(analysis.Diagnostic{
				Pos: fn.Name.Pos(),
				Message: "ARM64 loop in " + filepath.Base(name) + " runs a literal " + strconv.Itoa(finding.trips) + "-trip counter " + nesting +
					"; duplicating its " + strconv.Itoa(finding.body) + "-instruction body removes about " + strconv.Itoa(removable) +
					" loop-control instructions per execution for " + strconv.Itoa(growth) +
					" more instructions of code; benchmark both forms, since instruction-cache and decoder effects decide (PS6144 advisory, no automatic fix)",
				Related: []analysis.RelatedInformation{{Pos: tokenFile.Pos(finding.offset), Message: "literal loop counter initialization"}},
			})
		}
	}
	return nil, nil
}

func ps6144NativeDecls(pass *analysis.Pass) map[string]*ast.FuncDecl {
	decls := make(map[string]*ast.FuncDecl)
	linked := make(map[string]bool)
	for _, f := range pass.Files {
		for _, group := range f.Comments {
			for _, comment := range group.List {
				fields := strings.Fields(comment.Text)
				if len(fields) >= 2 && fields[0] == "//go:linkname" {
					linked[fields[1]] = true
				}
			}
		}
	}
	for _, f := range pass.Files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body != nil || fn.Recv != nil || linked[fn.Name.Name] {
				continue
			}
			obj, _ := pass.TypesInfo.Defs[fn.Name].(*types.Func)
			if obj == nil {
				continue
			}
			sig, _ := obj.Type().(*types.Signature)
			if sig != nil && sig.TypeParams().Len() == 0 && !sig.Variadic() {
				decls[fn.Name.Name] = fn
			}
		}
	}
	return decls
}

var ps6144Branches = map[string]bool{
	"B": true, "JMP": true, "BL": true, "CALL": true, "RET": true,
	"BEQ": true, "BNE": true, "BCS": true, "BHS": true, "BCC": true, "BLO": true,
	"BMI": true, "BPL": true, "BVS": true, "BVC": true, "BHI": true, "BLS": true,
	"BGE": true, "BLT": true, "BGT": true, "BLE": true,
	"CBZ": true, "CBNZ": true, "CBZW": true, "CBNZW": true, "TBZ": true, "TBNZ": true,
	"WORD": true, "TEXT": true, "LABEL": true,
}

func ps6144Analyze(source string) []ps6144Finding {
	code, ok := ps6138Expand(source)
	if !ok {
		return nil
	}
	var findings []ps6144Finding
	for start := 0; start < len(code); start++ {
		if code[start].op != "TEXT" || len(code[start].args) == 0 {
			continue
		}
		end := start + 1
		for end < len(code) && code[end].op != "TEXT" {
			end++
		}
		symbol := strings.TrimSuffix(strings.TrimPrefix(code[start].args[0], "·"), "(SB)")
		if code[start].args[0] != "·"+symbol+"(SB)" || !ps6138Identifier(symbol) {
			start = end - 1
			continue
		}
		dups := 0
		for _, i := range code {
			if i.op == "TEXT" && len(i.args) > 0 && i.args[0] == code[start].args[0] {
				dups++
			}
		}
		if dups == 1 {
			body := code[start+1 : end]
			for _, f := range ps6144Loops(body) {
				f.symbol = symbol
				findings = append(findings, f)
			}
		}
		start = end - 1
	}
	return findings
}

func ps6144Loops(body []ps6138Instruction) []ps6144Finding {
	labels := map[string]int{}
	for index, instruction := range body {
		if instruction.op == "LABEL" && len(instruction.args) == 1 {
			if _, duplicate := labels[instruction.args[0]]; duplicate {
				return nil
			}
			labels[instruction.args[0]] = index
		}
	}
	var findings []ps6144Finding
	for label := 1; label+2 < len(body); label++ {
		if body[label].op != "LABEL" || len(body[label].args) != 1 {
			continue
		}
		setup := body[label-1]
		if setup.op != "MOVD" || len(setup.args) != 2 {
			continue
		}
		trips, ok := ps6138Immediate(setup.args[0])
		counter := setup.args[1]
		if !ok || trips < 2 || trips > 4 || ps6138Register(counter) < 0 {
			continue
		}
		back := label + 1
		for back < len(body) && !ps6144Branches[body[back].op] {
			back++
		}
		if back < 2 || back >= len(body) || body[back].op != "BNE" || len(body[back].args) != 1 || body[back].args[0] != body[label].args[0] {
			continue
		}
		decrement := body[back-1]
		if decrement.op != "SUBS" || len(decrement.args) != 3 || decrement.args[0] != "$1" || decrement.args[1] != counter || decrement.args[2] != counter {
			continue
		}
		size := back - 1 - (label + 1)
		if size < 1 || size*int(trips) > 64 {
			continue
		}
		clean := true
		for _, instruction := range body[label+1 : back-1] {
			if slices.ContainsFunc(instruction.args, func(arg string) bool { return ps6144Mentions(arg, counter) }) {
				clean = false
				break
			}
		}
		// No other branch may enter the loop body.
		for index, instruction := range body {
			if index == back || !ps6144Branches[instruction.op] || instruction.op == "LABEL" || instruction.op == "TEXT" || len(instruction.args) != 1 {
				continue
			}
			if target, ok := labels[instruction.args[0]]; ok && target > label && target < back {
				clean = false
			}
		}
		if !clean {
			continue
		}
		nest := 0
		for index := back + 1; index < len(body); index++ {
			instruction := body[index]
			if instruction.op == "LABEL" || instruction.op == "TEXT" || !ps6144Branches[instruction.op] || len(instruction.args) == 0 {
				continue
			}
			if target, ok := labels[instruction.args[len(instruction.args)-1]]; ok && target < label-1 {
				nest = 1
			}
		}
		findings = append(findings, ps6144Finding{offset: setup.offset, trips: int(trips), body: size, nest: nest})
	}
	return findings
}

// ps6144Mentions reports whether an operand names register exactly, including
// inside memory operands such as (R7) or 8(R6)(R7).
func ps6144Mentions(arg, register string) bool {
	for _, field := range strings.FieldsFunc(arg, func(r rune) bool {
		return r == '(' || r == ')' || r == ',' || r == '+' || r == '-' || r == '*' || r == '<' || r == '>' || r == '@' || r == '[' || r == ']'
	}) {
		if field == register {
			return true
		}
	}
	return false
}
