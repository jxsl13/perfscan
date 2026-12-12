package ps6143

import "math"

// Owner issue #836 shape: sign clear plus oracle-matching NaN quieting.
func abs32(dst, src []float32) {
	for i, x := range src {
		b := math.Float32bits(x) & 0x7fffffff
		if b > 0x7f800000 {
			b |= 0x00400000 // want "bitwise Abs kernel quiets NaNs"
		}
		dst[i] = math.Float32frombits(b)
	}
}

func abs64(x float64) float64 {
	b := math.Float64bits(x) &^ (1 << 63)
	if math.IsNaN(x) {
		return math.Float64frombits(b | 0x0008000000000000) // want "bitwise Abs kernel quiets NaNs"
	}
	return math.Float64frombits(b)
}

func abs32SelfCompare(x float32) float32 {
	b := math.Float32bits(x)
	b &^= 0x80000000
	if x != x {
		b = 0x00400000 | b // want "bitwise Abs kernel quiets NaNs"
	}
	return math.Float32frombits(b)
}

// --- negatives ---

// Sign clearing alone preserves the payload.
func plain(x float32) float32 {
	return math.Float32frombits(math.Float32bits(x) & 0x7fffffff)
}

// Quieting without sign clearing is not an Abs kernel.
func quietOnly(x float32) float32 {
	b := math.Float32bits(x)
	if b&0x7fffffff > 0x7f800000 {
		b |= 0x00400000
	}
	return math.Float32frombits(b)
}

// An unconditional OR of the bit is not NaN quieting.
func unconditional(x float32) float32 {
	b := math.Float32bits(x) & 0x7fffffff
	return math.Float32frombits(b | 0x00400000)
}

// The float64 quiet bit does not apply to a float32 kernel.
func mismatchedWidth(x float32) float32 {
	b := math.Float32bits(x) & 0x7fffffff
	if b > 0x7f800000 {
		b |= 0x00200000
	}
	return math.Float32frombits(b)
}

// Infinity test (>=) is not a NaN test.
func infinity(x float32) float32 {
	b := math.Float32bits(x) & 0x7fffffff
	if b >= 0x7f800000 {
		b |= 0x00400000
	}
	return math.Float32frombits(b)
}
