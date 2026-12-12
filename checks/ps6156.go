package checks

import (
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6156 = register(&lint.Check{
	ID: "PS6156", Category: "verify", Slug: "runtime-shader-source-compilation",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a GPU backend compiles shader source at runtime with no offline artifact path",
		Text: `PS6156 scans package-owned native sources (Objective-C, C/C++, CUDA,
OpenCL and similar) and cgo preambles for runtime shader-source compilation:
Metal newLibraryWithSource, CUDA nvrtcCompileProgram, OpenCL
clCreateProgramWithSource/clBuildProgram, and shaderc/glslang GLSL
compilation. It reports when the same package has no offline-artifact loader
(newLibraryWithURL/newLibraryWithData/newLibraryWithFile/newDefaultLibrary,
cuModuleLoad*, clCreateProgramWithBinary, or a SPIR-V module load).

Compiling source on first use puts the source-to-IR stage on the cold path.
Owner issue #863 replaced only that stage with an exact offline metallib and
measured 16-23% faster fresh-process cold starts on Apple M2 Pro, with warm
calls unchanged; device pipeline compilation remained.

The advisory recommends one canonical shader source, deterministic artifact
generation with a pinned toolchain and deployment target, source and artifact
hashes, a compatible runtime fallback, and cold plus warm benchmarks. Packages
that already load offline artifacts stay silent. There is no automatic fix,
because artifact portability and packaging are platform specific.`,
		Before:      `id<MTLLibrary> lib = [device newLibraryWithSource:src options:nil error:&err];`,
		After:       `id<MTLLibrary> lib = [device newLibraryWithURL:metallibURL error:&err];\nif (!lib) lib = [device newLibraryWithSource:src options:nil error:&err]; // fallback`,
		MeasuredWin: "Owner issue #863 reports Apple M2 Pro fresh-process cold first quantized matvec: 3.400 to 2.771 ms (1.227x), 2.840 to 2.434 ms (1.167x) and 2.892 to 2.364 ms (1.223x) with an offline 11 KiB metallib; warm ratios 0.999x-1.025x. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/863",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6156", Doc: "runtime shader source compilation without offline artifacts", Run: runPS6156},
})

var (
	ps6156Compile = regexp.MustCompile(`\b(newLibraryWithSource|nvrtcCompileProgram|clBuildProgram|clCreateProgramWithSource|shaderc_compile_into_spv|glslang_shader_parse)\b`)
	ps6156Offline = regexp.MustCompile(`\b(newLibraryWithURL|newLibraryWithData|newLibraryWithFile|newDefaultLibrary|newDefaultLibraryWithBundle|cuModuleLoad\w*|clCreateProgramWithBinary|clCreateProgramWithIL|vkCreateShaderModule)\b`)
)

type ps6156Site struct {
	report func(offset int, message string)
	offset int
	api    string
}

func runPS6156(pass *analysis.Pass) (any, error) {
	var sites []ps6156Site
	offline := false
	scan := func(source string, report func(offset int, message string)) {
		clean := ps6053BlankCommentsAndStrings(source)
		if ps6156Offline.MatchString(clean) {
			offline = true
		}
		for _, match := range ps6156Compile.FindAllStringSubmatchIndex(clean, -1) {
			sites = append(sites, ps6156Site{report: report, offset: match[0], api: clean[match[2]:match[3]]})
		}
	}
	// cgo preambles: the doc comment attached to import "C".
	for _, file := range pass.Files {
		for _, declaration := range file.Decls {
			general, ok := declaration.(*ast.GenDecl)
			if !ok || general.Tok != token.IMPORT || general.Doc == nil {
				continue
			}
			if !slices.ContainsFunc(general.Specs, func(spec ast.Spec) bool {
				imp, ok := spec.(*ast.ImportSpec)
				return ok && imp.Path.Value == `"C"`
			}) {
				continue
			}
			var preamble strings.Builder
			for _, comment := range general.Doc.List {
				text := strings.TrimPrefix(strings.TrimPrefix(comment.Text, "//"), "/*")
				preamble.WriteString(strings.TrimSuffix(text, "*/"))
				preamble.WriteByte('\n')
			}
			position := general.Pos()
			scan(preamble.String(), func(_ int, message string) {
				pass.Report(analysis.Diagnostic{Pos: position, Message: message})
			})
		}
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
		name := filename
		var tokenFile *token.File
		scan(string(data), func(offset int, message string) {
			if tokenFile == nil {
				tokenFile = pass.Fset.AddFile(name, -1, len(data))
				tokenFile.SetLinesForContent(data)
			}
			pass.Report(analysis.Diagnostic{Pos: tokenFile.Pos(min(max(offset, 0), len(data))), Message: message})
		})
	}
	if offline {
		return nil, nil
	}
	reported := map[string]bool{}
	for _, site := range sites {
		if reported[site.api] {
			continue
		}
		reported[site.api] = true
		site.report(site.offset, "shader source is compiled at runtime with "+site.api+" and the package has no offline-artifact loader; "+
			"screen a deterministic offline artifact (pinned toolchain and deployment target, source and artifact hashes) with a runtime fallback, measured cold and warm (advisory, no automatic fix)")
	}
	return nil, nil
}
