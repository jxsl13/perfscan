// The package ships an ARM64 leaf: this loop is its portable oracle.
package ps6148leaf

func dotLeaf(packed *byte, x *float32, n int, d float32) float32

func dotPortable(packed []byte, x []float32, d float32) float32 {
	var sum float32
	for i, b := range packed {
		for s := 0; s < 8; s += 2 {
			sum += float32(int8(b>>s&3)-1) * d * x[4*i+s/2]
		}
	}
	return sum
}

func dotAffinePortable(qs []byte, x []float32, d, m float32) float32 {
	var sum float32
	for j, b := range qs {
		sum += (float32(b&0x0f)*d + m) * x[j]
		sum += (float32(b>>4)*d + m) * x[j+16]
	}
	return sum
}
