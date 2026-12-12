package ps6146

// Owner issue #815 shape: binary-quantized dot testing all 8 bits per byte.
func dot(packed []byte, x []float32) float32 {
	var sum float32
	k := 0
	for _, b := range packed {
		for bit := 0; bit < 8; bit++ { // want "expands each of the 8 bits of packed value b"
			if b>>bit&1 != 0 {
				sum -= x[k]
			} else {
				sum += x[k]
			}
			k++
		}
	}
	return sum
}

func masks(dst []uint32, packed []uint8) {
	for i := range packed {
		for j := range 8 { // want "expands each of the 8 bits of packed value packed\\[i\\]"
			if packed[i]&(1<<j) != 0 {
				dst[i*8+j] = 0x80000000
			}
		}
	}
}

// --- negatives ---

// Not nested: one byte expanded once.
func single(b byte, dst []bool) {
	for bit := 0; bit < 8; bit++ {
		dst[bit] = b>>bit&1 != 0
	}
}

// Four-bit trip count.
func nibble(packed []byte, dst []bool) {
	for i, b := range packed {
		for bit := 0; bit < 4; bit++ {
			dst[i*4+bit] = b>>bit&1 != 0
		}
	}
}

// The packed value changes inside the inner loop.
func shifting(packed []byte, dst []bool) {
	for i, b := range packed {
		for bit := 0; bit < 8; bit++ {
			dst[i*8+bit] = b>>bit&1 != 0
			b ^= 1
		}
	}
}

// Wider value: 16-bit words are outside the byte-domain rule.
func words(packed []uint16, dst []bool) {
	for i, w := range packed {
		for bit := 0; bit < 8; bit++ {
			dst[i*8+bit] = w>>bit&1 != 0
		}
	}
}

// Bits of two different bytes.
func twoBytes(a, c []byte, dst []bool) {
	for i := range a {
		for bit := 0; bit < 8; bit++ {
			dst[i*8+bit] = a[i]>>bit&1 != c[i]>>bit&1
		}
	}
}
