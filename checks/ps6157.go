package checks

import (
	"regexp"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6157 = register(&lint.Check{
	ID: "PS6157", Category: "verify", Slug: "gpu-forced-full-unroll",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a GPU kernel forces full loop unrolling without shape evidence",
		Text: `PS6157 reports forced full-unroll directives inside GPU kernels found
in embedded shader strings or package-owned native sources: Metal/Clang
#pragma clang loop unroll(full) and the bare CUDA/HIP/OpenCL #pragma unroll.
A small compile-time trip count does not make full unrolling a shape-stable
optimization: register pressure and the compiler's own unrolling can make it
neutral or negative. Owner issue #852 copied the directive from an upstream
Metal Q4_K kernel and measured 1.079x, 0.924x and 1.008x across three
production shapes on Apple M2 Pro; the dominant shape regressed.

Treat each directive as an architecture- and compiler-specific hypothesis:
keep it only with representative-shape benchmarks (every shape clearing the
project's promotion gate) or machine-code evidence, and suppress this
advisory with the benchmark reason when it stays. Partial unroll factors
(unroll(4), #pragma unroll 4), unroll(disable) and directives outside kernels
stay silent. There is no automatic fix.`,
		Before:      "#pragma clang loop unroll(full)\nfor (short i = 0; i < 4; ++i) { /* nibble FMA */ }",
		After:       "for (short i = 0; i < 4; ++i) { /* nibble FMA */ } // let the compiler decide unless every shape wins",
		MeasuredWin: "Owner issue #852 reports Apple M2 Pro resident M=1 Q4_K matvec control/candidate medians: K2048 N2048 1.079x, K2048 N5632 0.924x, K5632 N2048 1.008x with only the unroll directive changed; the every-shape 1.03x gate failed. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/852",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6157", Doc: "forced full unroll directives in GPU kernels", Run: runPS6157},
})

var ps6157Directive = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*pragma[ \t]+(?:clang[ \t]+loop[ \t]+unroll[ \t]*\([ \t]*full[ \t]*\)|unroll[ \t]*$)`)

func runPS6157(pass *analysis.Pass) (any, error) {
	gpuSources(pass, func(source string, report func(int, string)) {
		clean := ps6053BlankCommentsAndStrings(source)
		kernels := gpuKernelBodies(clean)
		for _, match := range ps6157Directive.FindAllStringIndex(clean, -1) {
			inside := ""
			for _, kernel := range kernels {
				if match[0] > kernel.start && match[0] < kernel.end {
					inside = kernel.name
				}
			}
			if inside == "" {
				continue
			}
			report(match[0], "GPU kernel "+inside+" forces full loop unrolling; a small trip count is not shape-stable evidence (register pressure and compiler unrolling can make it neutral or negative), so keep the directive only with representative-shape benchmarks or machine-code evidence (advisory, no automatic fix)")
		}
	})
	return nil, nil
}
