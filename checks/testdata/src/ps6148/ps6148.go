package ps6148

// Owner issue #818 shape with a nested shift loop.
func dotLoop(packed []byte, x []float32, d float32) float32 {
	var sum float32
	for i, b := range packed { // want "decodes all four interleaved 2-bit planes of packed byte b"
		for s := 0; s < 8; s += 2 {
			w := float32(int8(b>>s&3)-1) * d
			sum += w * x[4*i+s/2]
		}
	}
	return sum
}

// Written-out planes.
func dotUnrolled(packed []byte, x []float32, d float32) float32 {
	var sum float32
	for i := range packed { // want "decodes all four interleaved 2-bit planes"
		b := packed[i]
		sum += float32(int8(b&3)-1) * d * x[4*i]
		sum += float32(int8(b>>2&3)-1) * d * x[4*i+1]
		sum += float32(int8(b>>4&3)-1) * d * x[4*i+2]
		sum += float32(int8(b>>6&3)-1) * d * x[4*i+3]
	}
	return sum
}

// --- negatives ---

// Only two planes.
func twoPlanes(packed []byte, x []float32, d float32) float32 {
	var sum float32
	for i, b := range packed {
		sum += float32(b&3) * d * x[2*i]
		sum += float32(b>>2&3) * d * x[2*i+1]
	}
	return sum
}

// Decoded codes never become floating point: integer histogram.
func histogram(packed []byte, counts *[4]int, x []float32) float32 {
	var sum float32
	for _, b := range packed {
		for s := 0; s < 8; s += 2 {
			counts[b>>s&3]++
		}
		sum += x[0] * x[1]
	}
	return sum
}

// No floating-point accumulation: weights are materialized.
func materialize(packed []byte, out []float32, d float32) {
	for i, b := range packed {
		for s := 0; s < 8; s += 2 {
			out[4*i+s/2] = float32(int8(b>>s&3)-1) * d
		}
	}
}
