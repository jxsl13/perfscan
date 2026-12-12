package ps6162

// Owner issue #862 shape: per-block activation sums recomputed for every row.
func matvec(out []float32, w [][]float32, x []float32, rows, blocks int) {
	for r := 0; r < rows; r++ {
		for b := 0; b < blocks; b++ {
			var s float32
			for j := 0; j < 32; j++ { // want "reduction into s reads only inputs that do not change across the enclosing output loop"
				s += x[b*32+j]
			}
			out[r] += w[r][b] * s
		}
	}
}

// Invariant with respect to a middle loop, not the outermost one.
func middle(out []float64, w []float64, x []float64, blocks, rows int) {
	for b := range blocks {
		for r := range rows {
			s := 0.0
			for j := range 8 { // want "reduction into s"
				s = s + x[b*8+j]*x[b*8+j]
			}
			out[r] += w[r*blocks+b] * s
		}
	}
}

// --- negatives ---

// The reduction reads the outer index.
func rowDependent(out []float32, w [][]float32, x []float32) {
	for r := range out {
		var s float32
		for j := range x {
			s += w[r][j] * x[j]
		}
		out[r] = s
	}
}

// The accumulator is carried across outer iterations.
func carried(x []float32, rows int) float32 {
	var s float32
	for r := 0; r < rows; r++ {
		for j := range x {
			s += x[j]
		}
	}
	return s
}

// The input is rewritten inside the outer loop.
func rewritten(out, x []float32) {
	for r := range out {
		x[0] = float32(r)
		var s float32
		for j := range x {
			s += x[j]
		}
		out[r] = s
	}
}

// Calls may have effects.
func withCall(out, x []float32) {
	for r := range out {
		var s float32
		for j := range x {
			s += load(x, j)
		}
		out[r] = s
	}
}

func load(x []float32, j int) float32 { return x[j] }

// Integer reductions are out of scope.
func integers(out []int, x []int) {
	for r := range out {
		s := 0
		for j := range x {
			s += x[j]
		}
		out[r] = s
	}
}
