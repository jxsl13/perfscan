package ps6149

// Owner issue #819 shape: Q4_1-style affine nibbles q*d+m.
func dot(qs []byte, x []float32, d, m float32) float32 {
	var sum float32
	for j, b := range qs { // want "decodes both affine nibbles \\(q\\*d\\+m\\) of packed byte b"
		sum += (float32(b&0x0f)*d + m) * x[j]
		sum += (float32(b>>4)*d + m) * x[j+16]
	}
	return sum
}

func dotIndexed(qs []byte, x []float64, d, m float64) float64 {
	var sum float64
	for j := 0; j < len(qs); j++ { // want "decodes both affine nibbles"
		lo := m + d*float64(qs[j]&15)
		hi := m + float64(qs[j]>>4&0x0f)*d
		sum = sum + lo*x[j] + hi*x[j+16]
	}
	return sum
}

// --- negatives ---

// Symmetric decode without a minimum (no affine add).
func symmetric(qs []byte, x []float32, d float32) float32 {
	var sum float32
	for j, b := range qs {
		sum += float32(int8(b&0x0f)-8) * d * x[j]
		sum += float32(int8(b>>4)-8) * d * x[j+16]
	}
	return sum
}

// Only the low nibble.
func lowOnly(qs []byte, x []float32, d, m float32) float32 {
	var sum float32
	for j, b := range qs {
		sum += (float32(b&0x0f)*d + m) * x[j]
	}
	return sum
}

// Materialized weights, no accumulation.
func materialize(qs []byte, out []float32, d, m float32) {
	for j, b := range qs {
		out[j] = float32(b&0x0f)*d + m
		out[j+16] = float32(b>>4)*d + m
	}
}
