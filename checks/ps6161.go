package checks

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6161 = register(&lint.Check{
	ID: "PS6161", Category: "verify", Slug: "gpu-reload-after-barrier",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "a GPU kernel re-reads the same read-only device elements after a barrier",
		Text: `PS6161 reports a GPU kernel (embedded shader string or package-owned
native source) that reads elements of a read-only device buffer parameter
(device const T* or const T*) and, after a threadgroup barrier
(threadgroup_barrier, __syncthreads, barrier), reads the identical element
expressions again. Retaining those values in lane-private registers across the
barrier removes the reloads; owner issue #860 removed 2048 device reloads per
RMSNorm dispatch on Apple M2 Pro for a consistent 1.03x-1.04x, below the
project threshold because the reread was cache-friendly and the retained
values cost registers.

Explicitly expanding a reduction loop to keep values in registers can let the
shader compiler reassociate floating-point accumulation: owner issue #860's
first expanded version changed output bits, and a sequential loop with
unrolling disabled restored bit-exact output. Report reload bytes, retained
values per lane, register pressure and occupancy risk; benchmark with paired
same-topology device timestamps and compare outputs bitwise whenever a loop
becomes scalar statements or is newly unrolled. Writable buffers, reads only
on one side of the barrier and different index expressions stay silent.
There is no automatic fix.`,
		Before: `for (uint i = lane; i < n; i += 256) ss += x[i]*x[i];
threadgroup_barrier(mem_flags::mem_threadgroup);
for (uint i = lane; i < n; i += 256) y[i] = x[i] * scale;   // reload`,
		After: `float xv[8]; // retained across the barrier; keep the sum sequential
#pragma clang loop unroll(disable)
for (uint k = 0; k < 8; ++k) { xv[k] = x[lane + 256*k]; ss += xv[k]*xv[k]; }`,
		MeasuredWin: "Owner issue #860 reports Apple M2 Pro Metal RMSNorm (dimension 2048): retaining eight X values per lane across the barrier measured 1.031x-1.041x over seven same-command campaigns; an explicitly expanded variant changed output bits through reassociation. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/860",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6161", Doc: "read-only device reloads across GPU barriers", Run: runPS6161},
})

var (
	ps6161Barrier  = regexp.MustCompile(`\b(?:threadgroup_barrier|__syncthreads|barrier)\s*\(`)
	ps6161ReadOnly = regexp.MustCompile(`\b(?:device\s+)?const\s+(?:float|half|float2|float4|half2|half4|bfloat|int|uint|uchar|char)\s*\*\s*(?:__restrict__\s+)?([A-Za-z_]\w*)`)
)

func runPS6161(pass *analysis.Pass) (any, error) {
	gpuSources(pass, func(source string, report func(int, string)) {
		clean := ps6053BlankCommentsAndStrings(source)
	kernels:
		for _, kernel := range gpuKernelBodies(clean) {
			body := clean[kernel.start:kernel.end]
			barriers := ps6161Barrier.FindAllStringIndex(body, -1)
			if len(barriers) == 0 {
				continue
			}
			open := strings.IndexByte(body, '{')
			if open < 0 {
				continue
			}
			signature := body[:open]
			for _, param := range ps6161ReadOnly.FindAllStringSubmatch(signature, -1) {
				name := param[1]
				access := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*\[([^\[\]]+)\]`)
				for _, barrier := range barriers {
					before := map[string]bool{}
					for _, read := range access.FindAllStringSubmatch(body[open:barrier[0]], -1) {
						before[strings.Join(strings.Fields(read[1]), "")] = true
					}
					reloads := 0
					for _, read := range access.FindAllStringSubmatch(body[barrier[1]:], -1) {
						if before[strings.Join(strings.Fields(read[1]), "")] {
							reloads++
						}
					}
					if reloads == 0 {
						continue
					}
					report(kernel.start, "GPU kernel "+kernel.name+" re-reads "+strconv.Itoa(reloads)+" read-only "+name+"[...] element expression(s) after a barrier; screen retaining them in lane-private registers (report reload bytes, register pressure and occupancy) and compare outputs bitwise, since expanding a reduction loop can let the compiler reassociate the sum (advisory, no automatic fix)")
					continue kernels
				}
			}
		}
	})
	return nil, nil
}
