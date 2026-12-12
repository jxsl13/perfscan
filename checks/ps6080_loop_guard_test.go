package checks

import (
	"slices"
	"strings"
	"testing"
)

// TestPS6080LoopedValidationGuard pins #1021: a guard that rejects each
// element inside a range or bounded for loop, followed by an accepting
// return, accepts exactly its fall-through set. It must not be reported as
// omitting the variants it accepts, while genuine exclusions stay reported.
func TestPS6080LoopedValidationGuard(t *testing.T) {
	t.Parallel()
	const header = `package p
type QuantType int
const (Q4 QuantType = iota; Q6)
func byteSize(q QuantType) int { switch q { case Q4, Q6: return 1 }; return 0 }
func dequantize(q QuantType) []float32 { switch q { case Q4, Q6: return []float32{1} }; return nil }
func QMatMul(q QuantType) bool { switch q { case Q4, Q6: return true }; return false }
`
	cases := []struct {
		name, triple string
		want         []string
	}{
		{"indexedRange", `func QMatMulTriple(qs [3]QuantType) bool { for i := range qs { if qs[i] != Q4 && qs[i] != Q6 { return false } }; return true }`, nil},
		{"valueRange", `func QMatMulTriple(qs [3]QuantType) bool { for _, q := range qs { if q != Q4 && q != Q6 { return false } }; return true }`, nil},
		{"boundedFor", `func QMatMulTriple(qs []QuantType) bool { for i := 0; i < len(qs); i++ { if qs[i] != Q4 && qs[i] != Q6 { return false } }; return true }`, nil},
		{"scalarControl", `func QMatMulTriple(q QuantType) bool { if q != Q4 && q != Q6 { return false }; return true }`, nil},
		// Genuine exclusions keep their findings, matching the scalar form.
		{"narrowLoop", `func QMatMulTriple(qs [3]QuantType) bool { for _, q := range qs { if q != Q4 { return false } }; return true }`, []string{"Q6"}},
		{"narrowScalar", `func QMatMulTriple(q QuantType) bool { if q != Q4 { return false }; return true }`, []string{"Q6"}},
		{"rejectedInLoop", `func QMatMulTriple(qs [3]QuantType) bool { for _, q := range qs { if q == Q6 { return false } }; return true }`, []string{"Q6"}},
		// Unproven shapes stay conservative: the accepted set is not inferred.
		{"rejectingAfterLoop", `func QMatMulTriple(qs [3]QuantType) bool { for _, q := range qs { if q != Q4 && q != Q6 { return false } }; return false }`, []string{"Q4", "Q6"}},
		// A guard whose body may break out is not a validation guard at all
		// (no site before or after #1021), so it yields no finding.
		{"breakingGuard", `func QMatMulTriple(qs [3]QuantType) bool { for _, q := range qs { if q != Q4 && q != Q6 { if q > 9 { break }; return false } }; return true }`, nil},
		{"extraLoopStatement", `func QMatMulTriple(qs [3]QuantType) bool { for _, q := range qs { if q != Q4 && q != Q6 { return false }; _ = q }; return true }`, []string{"Q4", "Q6"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, message := range ps6080SurfacePreflightDiagnostics(t, header+tc.triple+"\n") {
				for _, variant := range []string{"Q4", "Q6"} {
					if strings.HasPrefix(message, "quant variant "+variant+" ") {
						got = append(got, variant)
					}
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("reported variants %v, want %v", got, tc.want)
			}
		})
	}
}
