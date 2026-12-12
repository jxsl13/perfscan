package checks

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Shared ARM64 assembly walking for instruction-level advisories
// (PS6152-PS6155). Bodies come from ps6138Expand, so the same bounded
// preprocessing subset and textflag.h guard apply.

type arm64Text struct {
	symbol string
	decl   *ast.FuncDecl
	body   []ps6138Instruction
	file   *token.File
	name   string
}

// arm64Texts calls visit for every uniquely defined TEXT symbol in a
// package-owned *_arm64.s file that a typed body-less Go declaration owns.
func arm64Texts(pass *analysis.Pass, visit func(text arm64Text)) {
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
		code, ok := ps6138Expand(string(data))
		if !ok {
			continue
		}
		var tokenFile *token.File
		for start := 0; start < len(code); start++ {
			if code[start].op != "TEXT" || len(code[start].args) == 0 {
				continue
			}
			end := start + 1
			for end < len(code) && code[end].op != "TEXT" {
				end++
			}
			symbol := strings.TrimSuffix(strings.TrimPrefix(code[start].args[0], "·"), "(SB)")
			decl := decls[symbol]
			dups := 0
			for _, i := range code {
				if i.op == "TEXT" && len(i.args) > 0 && i.args[0] == code[start].args[0] {
					dups++
				}
			}
			if decl != nil && dups == 1 && code[start].args[0] == "·"+symbol+"(SB)" {
				if tokenFile == nil {
					tokenFile = pass.Fset.AddFile(name, -1, len(data))
					tokenFile.SetLinesForContent(data)
				}
				visit(arm64Text{symbol: symbol, decl: decl, body: code[start+1 : end], file: tokenFile, name: filepath.Base(name)})
			}
			start = end - 1
		}
	}
}

// arm64Loops returns [label, backedge] index pairs for backward branches.
func arm64Loops(body []ps6138Instruction) [][2]int {
	labels := map[string]int{}
	for index, instruction := range body {
		if instruction.op == "LABEL" && len(instruction.args) == 1 {
			labels[instruction.args[0]] = index
		}
	}
	var loops [][2]int
	for index, instruction := range body {
		if !ps6144Branches[instruction.op] || instruction.op == "LABEL" || instruction.op == "TEXT" || len(instruction.args) == 0 {
			continue
		}
		if target, ok := labels[instruction.args[len(instruction.args)-1]]; ok && target < index {
			loops = append(loops, [2]int{target, index})
		}
	}
	return loops
}

// arm64VectorRegister parses V12, V12.S4 or V12.B16 (with optional list
// brackets) into its register number.
func arm64VectorRegister(arg string) int {
	arg = strings.Trim(arg, "[]")
	if dot := strings.IndexByte(arg, '.'); dot >= 0 {
		arg = arg[:dot]
	}
	if len(arg) < 2 || arg[0] != 'V' {
		return -1
	}
	n, err := strconv.Atoi(arg[1:])
	if err != nil || n < 0 || n > 31 {
		return -1
	}
	return n
}

// arm64VectorList returns the registers of a bracketed register list that
// starts at args[first].
func arm64VectorList(args []string, first int) []int {
	if first >= len(args) || !strings.HasPrefix(args[first], "[") {
		return nil
	}
	var registers []int
	for index := first; index < len(args); index++ {
		register := arm64VectorRegister(args[index])
		if register < 0 {
			return nil
		}
		registers = append(registers, register)
		if strings.HasSuffix(args[index], "]") {
			return registers
		}
	}
	return nil
}

// arm64VectorWrites returns the vector registers an instruction writes. Go
// assembly puts the destination last; register lists of loads are written.
// ok is false when the instruction is not understood.
func arm64VectorWrites(instruction ps6138Instruction) (writes []int, ok bool) {
	if len(instruction.args) == 0 {
		return nil, true
	}
	op := strings.SplitN(instruction.op, ".", 2)[0]
	if strings.HasPrefix(op, "VST") {
		return nil, true
	}
	for index, arg := range instruction.args {
		if strings.HasPrefix(arg, "[") {
			if list := arm64VectorList(instruction.args, index); list != nil {
				if strings.HasPrefix(op, "VLD") {
					return list, true
				}
				// A list operand of a table lookup is a read.
				break
			}
			return nil, false
		}
	}
	last := instruction.args[len(instruction.args)-1]
	if strings.HasSuffix(last, "]") {
		// VMOV V1.S[2], R3 style element sources are reads; element
		// destinations write their vector.
		if register := arm64VectorRegister(strings.SplitN(last, "[", 2)[0]); register >= 0 {
			return []int{register}, true
		}
		return nil, true
	}
	if register := arm64VectorRegister(last); register >= 0 {
		return []int{register}, true
	}
	return nil, true
}

// arm64VectorReads returns the vector registers an instruction reads among
// its non-destination operands (accumulating FMLA-style destinations are
// reported by the caller as needed).
func arm64VectorReads(instruction ps6138Instruction) []int {
	var reads []int
	op := strings.SplitN(instruction.op, ".", 2)[0]
	limit := len(instruction.args) - 1
	if strings.HasPrefix(op, "VST") {
		limit = len(instruction.args)
	}
	for index := 0; index < limit; index++ {
		arg := instruction.args[index]
		if strings.HasPrefix(op, "VLD") && strings.HasPrefix(arg, "[") {
			break
		}
		if register := arm64VectorRegister(strings.SplitN(arg, "[", 2)[0]); register >= 0 {
			reads = append(reads, register)
		} else if register := arm64VectorRegister(arg); register >= 0 {
			reads = append(reads, register)
		}
	}
	return reads
}
