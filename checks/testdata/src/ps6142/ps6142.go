package ps6142

import "math"

// Jacobi rotation from owner issue #837: both products of each update read
// the rotated state, so either may become the FMA addend.
func rotate(v []float64, n, i, j int, c, s float64) {
	for k := range n {
		a, b := v[k*n+i], v[k*n+j]
		v[k*n+i] = c*a - s*b // want "loop-carried two-product float sum"
		v[k*n+j] = s*a + c*b // want "loop-carried two-product float sum"
	}
}

// A loop-local result stored back into the carried root is still carried.
func rotateLocal(v []float32, n, i, j int, c, sn float32) {
	for k := 0; k < n; k++ {
		a := v[k*n+i]
		b := v[k*n+j]
		vj := sn*a + c*b // want "loop-carried two-product float sum"
		v[k*n+j] = vj
	}
}

// Scalar recurrence: x is read and written every iteration.
func recurrence(x, y, c, s float64, steps int) float64 {
	for range steps {
		x = x*c + y*s // want "loop-carried two-product float sum"
	}
	return x
}

type state struct{ re, im float64 }

func phasor(z *state, c, s float64, steps int) {
	for range steps {
		re := z.re*c - z.im*s // want "loop-carried two-product float sum"
		z.im = z.re*s + z.im*c // want "loop-carried two-product float sum"
		z.re = re
	}
}

// --- negatives ---

// Elementwise output: the target is never read by its own update.
func elementwise(out, a, b, c, d []float64) {
	for i := range out {
		out[i] = a[i]*b[i] + c[i]*d[i]
	}
}

// Explicit conversion rounds one product: the contraction is pinned.
func rounded(v []float64, n, i, j int, c, s float64) {
	for k := range n {
		a, b := v[k*n+i], v[k*n+j]
		v[k*n+j] = float64(s*a) + c*b
	}
}

// Explicit math.FMA already pins the addend.
func pinned(v []float64, n, i, j int, c, s float64) {
	for k := range n {
		a, b := v[k*n+i], v[k*n+j]
		v[k*n+j] = math.FMA(c, b, s*a)
	}
}

// Outside any loop the sum is one-shot.
func oneShot(v []float64, c, s float64) {
	v[1] = s*v[0] + c*v[1]
}

// Integer arithmetic has no fused operations.
func integers(v []int, c, s int) {
	for k := range v {
		v[k] = c*v[k] + s*v[k]
	}
}

// A single product plus a term is not a two-product addend choice.
func singleProduct(x, c, d float64, steps int) float64 {
	for range steps {
		x = x*c + d
	}
	return x
}

// A loop-local temporary that never reaches carried state stays silent.
func scratch(a, b []float64, c, s float64) float64 {
	total := 0.0
	for i := range a {
		t := c*a[i] + s*b[i]
		_ = t
	}
	return total
}

// A closure inside a loop is a separate iteration context.
func closure(v []float64, c, s float64) {
	for range 2 {
		f := func(x, y float64) float64 { return x }
		_ = f
	}
	g := func() {
		v[0] = c*v[0] + s*v[1]
	}
	g()
}
