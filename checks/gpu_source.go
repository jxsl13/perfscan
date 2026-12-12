package checks

import (
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Shared GPU-source walking for the shader advisories (PS6156-PS6161). It
// visits embedded Go string literals and package-owned native sources, the
// same inputs PS6053 scans. Offsets passed to report index the raw source.
func gpuSources(pass *analysis.Pass, visit func(source string, report func(offset int, message string))) {
	for _, file := range pass.Files {
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			source, err := strconv.Unquote(lit.Value)
			if err != nil || len(source) < 32 {
				return true
			}
			visit(source, func(_ int, message string) {
				pass.Report(analysis.Diagnostic{Pos: lit.Pos(), End: lit.End(), Message: message})
			})
			return true
		})
	}
	seen := make(map[string]bool)
	for _, filename := range slices.Concat(pass.OtherFiles, pass.IgnoredFiles) {
		if seen[filename] || !ps6053NativeExtension(filename) {
			continue
		}
		seen[filename] = true
		data, err := ps6053ReadFile(pass, filename)
		if err != nil || len(data) > 4<<20 {
			continue
		}
		var tokenFile *token.File
		visit(string(data), func(offset int, message string) {
			if tokenFile == nil {
				tokenFile = pass.Fset.AddFile(filename, -1, len(data))
				tokenFile.SetLinesForContent(data)
			}
			pass.Report(analysis.Diagnostic{Pos: tokenFile.Pos(min(max(offset, 0), len(data))), Message: message})
		})
	}
}

// gpuKernelBodies returns the GPU kernels of a comment/string-blanked source.
func gpuKernelBodies(clean string) []ps6053Kernel {
	if !ps6053LooksGPU(clean) {
		return nil
	}
	return ps6053Kernels(clean)
}

var gpuLaneZeroIf = regexp.MustCompile(`\bif\s*\(\s*(?:tiisg|lane|lane_id|laneId|simd_lane|simd_lid|sgitg_lane|thread_index_in_simdgroup|threadIdx\s*\.\s*x|gl_SubgroupInvocationID|sub_group_local_id)\s*==\s*0[uU]?\s*\)`)

// gpuBlockAfter returns the brace-delimited block (or single statement)
// starting at offset, as [start, end) in source.
func gpuBlockAfter(source string, offset int) (int, int) {
	index := offset
	for index < len(source) && (source[index] == ' ' || source[index] == '\t' || source[index] == '\n' || source[index] == '\r') {
		index++
	}
	if index < len(source) && source[index] == '{' {
		if end := ps6053MatchingBrace(source, index); end > index {
			return index, end + 1
		}
		return index, index
	}
	end := strings.IndexByte(source[index:], ';')
	if end < 0 {
		return index, index
	}
	return index, index + end + 1
}
