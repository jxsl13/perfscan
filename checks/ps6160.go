package checks

import (
	"regexp"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6160 = register(&lint.Check{
	ID: "PS6160", Category: "verify", Slug: "gpu-two-pass-partial-reduction",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "two GPU kernels hand per-group partials through device memory",
		Text: `PS6160 reports a pair of GPU kernels in one shader source where the
first writes a device buffer parameter named like a partial or scratch result
(partial, partials, tmp, scratch, workspace) and the second takes a
same-named read-only parameter and reads it in a loop. That is a two-pass
reduction: producer groups materialize a small intermediate in device memory
and a second launch merges it.

When all producer groups for one output fit in one threadgroup, producer work
can become SIMD groups that write partials to threadgroup memory, synchronize
once and let one SIMD group merge in the incumbent order. Owner issue #858
measured full f16-KV attention 1.25x-1.45x faster on Apple M2 Pro this way,
bit-exact; the same architecture was not shipped for f32 because its
end-to-end leverage was unstable.

Recommend a threadgroup-local fusion experiment only with an explicit fallback
when combined threads or partial storage exceed pipeline/device limits,
preserved reduction order and floating-point classification, same-command
GPU-event benchmarks and end-to-end promotion per dtype and shape. Buffers
with other consumers, differently named buffers and single-kernel sources stay
silent. There is no automatic fix.`,
		Before: `kernel void pass1(..., device float *partials [[buffer(3)]]) { partials[g*66+i] = ...; }
kernel void pass2(..., device const float *partials [[buffer(0)]]) { for (...) acc = merge(acc, partials[...]); }`,
		After: `kernel void fused(..., threadgroup float *partials [[threadgroup(0)]]) {
    partials[sg*66+i] = ...; threadgroup_barrier(mem_flags::mem_threadgroup);
    if (sg == 0) { /* merge in incumbent order */ } }`,
		MeasuredWin: "Owner issue #858 reports Apple M2 Pro full f16-KV attention after threadgroup-local fusion of split-K pass 1/2: about 1.45x (sk512), 1.40x (sk1024), 1.31x (sk1536), 1.25x (sk2048), bit-exact; TinyLlama decode 1.023x-1.054x; not shipped for f32. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/858",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6160", Doc: "two-pass GPU partial reductions eligible for threadgroup-local fusion", Run: runPS6160},
})

var (
	ps6160Writable = regexp.MustCompile(`\b(?:device\s+)?(?:float|half|float2|float4|half4)\s*\*\s*(?:__restrict__\s+)?((?i:\w*(?:partial|scratch|workspace|tmp)\w*))\b`)
	ps6160ReadOnly = regexp.MustCompile(`\b(?:device\s+)?const\s+(?:float|half|float2|float4|half4)\s*\*\s*(?:__restrict__\s+)?((?i:\w*(?:partial|scratch|workspace|tmp)\w*))\b`)
)

func runPS6160(pass *analysis.Pass) (any, error) {
	gpuSources(pass, func(source string, report func(int, string)) {
		clean := ps6053BlankCommentsAndStrings(source)
		kernels := gpuKernelBodies(clean)
		if len(kernels) < 2 {
			return
		}
		writers := map[string]string{}
		for _, kernel := range kernels {
			body := clean[kernel.start:kernel.end]
			for _, match := range ps6160Writable.FindAllStringSubmatchIndex(body, -1) {
				name := body[match[2]:match[3]]
				if ps6160ReadOnly.MatchString(body[max(0, match[0]-16):match[1]]) {
					continue
				}
				if regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*\[[^\]]*\]\s*(?:=[^=]|\+=)`).MatchString(body) {
					writers[name] = kernel.name
				}
			}
		}
		for _, kernel := range kernels {
			body := clean[kernel.start:kernel.end]
			for _, match := range ps6160ReadOnly.FindAllStringSubmatchIndex(body, -1) {
				name := body[match[2]:match[3]]
				producer, ok := writers[name]
				if !ok || producer == kernel.name {
					continue
				}
				read := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*\[`)
				inLoop := false
				for _, loop := range ps6053Loops(body) {
					if read.MatchString(loop.body) {
						inLoop = true
					}
				}
				if !inLoop {
					continue
				}
				report(kernel.start, "GPU kernel "+kernel.name+" merges partials "+name+" that kernel "+producer+" materializes in device memory; when producer groups per output fit one threadgroup, screen threadgroup-local fusion (SIMD groups write threadgroup partials, one barrier, ordered merge) with a limits fallback, preserved reduction order, same-command GPU events and end-to-end promotion per dtype/shape (advisory, no automatic fix)")
				break
			}
		}
	})
	return nil, nil
}
