package checks

import (
	"regexp"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6158 = register(&lint.Check{
	ID: "PS6158", Category: "verify", Slug: "metal-int8-activation-staging",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a Metal kernel stages int8 activations without a packed integer-dot primitive",
		Text: `PS6158 reports Metal kernels (embedded shader strings or package-owned
native sources with Metal markers) that quantize activations to 8-bit
integers, rounding a value into char/uchar/int8_t/uint8_t, or that call dot on
char4/uchar4 vectors. Owner issue #864 found that the Apple Metal compiler
(32023.883, Apple M2 Pro) exposes dot only for half and float vectors and
constrains simdgroup matrix operands to half, float and bfloat: there is no
packed integer-dot or integer matrix primitive at that capability tier.

Without one, Q8 activation staging replaces each floating fused
multiply-accumulate with scalar integer multiply-add, keeps the weight unpack,
adds activation quantization and scale traffic, and changes model numerics.
Pinned llama.cpp and MLX Metal quantized matvecs consume floating activations
directly. Treat the conversion plus integer multiply-add as extra work, not as
a tensor-core path, until the exact backend capability tier proves a packed
integer dot/MMA or an isolated microbenchmark disproves the instruction-count
model. CUDA, Vulkan and OpenCL sources stay silent. There is no automatic fix.`,
		Before:      "char q = (char)rint(x[i] * inv_scale); // Q8 activation staging",
		After:       "// keep float activations: fma(w, x[i], acc) until a packed int8 dot is proven",
		MeasuredWin: "Owner issue #864 reports that dot(char4, char4) fails to compile with Apple Metal compiler 32023.883 on Apple M2 Pro and that metal_simdgroup_matrix accepts only floating operands; no speedup is claimed. https://github.com/jxsl13/perfscan/issues/864",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6158", Doc: "Metal int8 activation staging without packed integer dot", Run: runPS6158},
})

var ps6158Staging = regexp.MustCompile(`\(\s*(?:char|uchar|int8_t|uint8_t)\s*\)\s*(?:rint|round|floor|ceil)\s*\(|\b(?:char|uchar|int8_t|uint8_t)\s*\(\s*(?:rint|round)\s*\(|static_cast\s*<\s*(?:char|uchar|int8_t|uint8_t)\s*>\s*\(\s*(?:rint|round)\s*\(|\bdot\s*\(\s*\(?\s*(?:packed_)?u?char4\b|\bdot\s*\(\s*(?:packed_)?u?char4\s*\(`)

func runPS6158(pass *analysis.Pass) (any, error) {
	gpuSources(pass, func(source string, report func(int, string)) {
		if !ps7001LooksMetal(source) {
			return
		}
		clean := ps6053BlankCommentsAndStrings(source)
		for _, kernel := range gpuKernelBodies(clean) {
			match := ps6158Staging.FindStringIndex(clean[kernel.start:kernel.end])
			if match == nil {
				continue
			}
			report(kernel.start+match[0], "Metal kernel "+kernel.name+" stages 8-bit integer activations, but this capability tier exposes no packed integer dot or integer simdgroup matrix (dot accepts only half/float vectors); conversion plus scalar integer multiply-add is extra work, so prove a packed int8 primitive or benchmark before adopting it (advisory, no automatic fix)")
		}
	})
	return nil, nil
}
