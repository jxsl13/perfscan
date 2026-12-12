package checks

import (
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/jxsl13/perfscan/lint"
)

var PS6159 = register(&lint.Check{
	ID: "PS6159", Category: "verify", Slug: "gpu-lane-zero-output-only",
	Level: lint.LevelAggressive, AutoFix: false,
	Doc: lint.Documentation{
		Title: "every GPU lane computes a full output vector that only lane 0 writes",
		Text: `PS6159 reports a GPU kernel (embedded shader string or package-owned
native source) in which a lane-private fixed array of at least eight elements
(or a named vector bound) is updated by every lane in an unguarded loop, and
the only use of that array that reaches memory is inside a lane-zero guard
such as if (lane == 0) or if (tiisg == 0). All lanes then repeat the same
merge and output computation although one lane's result is kept.

A lane-owned decomposition can distribute output dimensions across lanes and
broadcast shared state (for example online-softmax maxima) from lane 0. Owner
issue #857 measured the isolated split-K attention pass 1.1x-1.4x faster on
Apple M2 Pro, yet the whole-attention gate failed in 6/8 cells: a structural
opportunity is not a validated gain.

Check cross-lane dependencies and memory ordering, preserve reduction order
and numeric-class behavior, benchmark with AB/BA interleaving inside one
command buffer using GPU events, and require an end-to-end promotion gate.
Kernels whose array also feeds a per-element subgroup shuffle are PS6053's
domain and stay silent here, as do arrays written outside the guard and
kernels without a lane-zero guard. There is no automatic fix.`,
		Before: `float o[64];
for (uint d = 0; d < 64; ++d) o[d] = merge(o[d], part[d]);   // every lane
if (lane == 0) { for (uint d = 0; d < 64; ++d) out[d] = o[d]; }`,
		After: `// lane owns dimensions 2*lane and 2*lane+1; shared state broadcast
// from lane 0 with simd_broadcast; every lane writes its own outputs`,
		MeasuredWin: "Owner issue #857 reports Apple M2 Pro Metal split-K attention pass 2: lane-owned outputs improved the isolated event about 1.1x-1.4x at sequence lengths 512-2048, but failed the frozen 1.05x full-attention gate in 6/8 cells and was not shipped. These are attributed owner observations, not locally reproduced measurements. https://github.com/jxsl13/perfscan/issues/857",
	},
	Analyzer: &analysis.Analyzer{Name: "PS6159", Doc: "lane-zero-only outputs of replicated per-lane vectors", Run: runPS6159},
})

func runPS6159(pass *analysis.Pass) (any, error) {
	gpuSources(pass, func(source string, report func(int, string)) {
		clean := ps6053BlankCommentsAndStrings(source)
		for _, kernel := range gpuKernelBodies(clean) {
			body := clean[kernel.start:kernel.end]
			if ps6053Shuffle.MatchString(body) {
				continue // PS6053 territory
			}
			guards := gpuLaneZeroIf.FindAllStringIndex(body, -1)
			if len(guards) == 0 {
				continue
			}
			type region struct{ start, end int }
			var guarded []region
			for _, guard := range guards {
				start, end := gpuBlockAfter(body, guard[1])
				guarded = append(guarded, region{start, end})
			}
			inGuard := func(offset int) bool {
				for _, r := range guarded {
					if offset >= r.start && offset < r.end {
						return true
					}
				}
				return false
			}
			for _, match := range ps6053FixedArray.FindAllStringSubmatchIndex(body, -1) {
				name, bound := body[match[2]:match[3]], body[match[4]:match[5]]
				if !ps6159LargeBound(bound) || !ps6053LanePrivate(body, match[0]) || inGuard(match[0]) {
					continue
				}
				access := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*\[`)
				updatedUnguarded, usedInGuard, escapesOutside := false, false, false
				for _, use := range access.FindAllStringIndex(body, -1) {
					if use[0] == match[0] || use[0] >= match[0] && use[0] < match[1] {
						continue
					}
					if inGuard(use[0]) {
						usedInGuard = true
						continue
					}
					if ps6159Assigned(body, use[1]) {
						updatedUnguarded = true
					} else if ps6159Stored(body, use[0]) {
						escapesOutside = true
					}
				}
				if !updatedUnguarded || !usedInGuard || escapesOutside {
					continue
				}
				report(kernel.start+match[0], "GPU kernel "+kernel.name+" computes lane-private vector "+name+"["+bound+"] in every lane but only lane 0 writes it; screen a lane-owned decomposition with broadcast shared state, checking cross-lane dependencies and reduction order, and gate on same-command AB/BA GPU events plus an end-to-end promotion threshold (advisory, no automatic fix)")
				break
			}
		}
	})
	return nil, nil
}

func ps6159LargeBound(bound string) bool {
	if bound == "" {
		return false
	}
	if bound[0] >= '0' && bound[0] <= '9' {
		n := 0
		for _, c := range bound {
			if c < '0' || c > '9' {
				return false
			}
			n = n*10 + int(c-'0')
		}
		return n >= 8
	}
	return ps6053FullVectorBound(bound)
}

// ps6159Assigned reports whether the index expression closing after offset is
// followed by an assignment operator.
func ps6159Assigned(body string, offset int) bool {
	depth := 1
	index := offset
	for index < len(body) && depth > 0 {
		switch body[index] {
		case '[':
			depth++
		case ']':
			depth--
		}
		index++
	}
	rest := strings.TrimLeft(body[index:], " \t")
	if strings.HasPrefix(rest, "==") {
		return false
	}
	for _, op := range []string{"=", "+=", "-=", "*=", "/="} {
		if strings.HasPrefix(rest, op) {
			return true
		}
	}
	return false
}

// ps6159Stored reports whether the array read at offset sits on the right of
// a store into another array (out[...] = name[...]).
func ps6159Stored(body string, offset int) bool {
	lineStart := strings.LastIndexAny(body[:offset], ";{}") + 1
	statement := body[lineStart:offset]
	return strings.Contains(statement, "]") && strings.Contains(statement, "=") && !strings.Contains(statement, "==")
}
