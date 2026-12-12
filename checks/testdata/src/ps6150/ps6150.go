package ps6150

// Owner issues #816/#817 shape: base-3 digits of a byte, reconstructible
// from wrapping multiplication by a power of three and a multiply-high.
var digits [256][5]int8 // ps6151: "package-level lookup table digits \\(1280 bytes\\) is exactly"

var pow3 = [5]uint8{1, 3, 9, 27, 81}

var squares [64]uint16 // ps6151: "package-level lookup table squares"

// Literal table: not a reconstruction proof.
var literal = [4]int8{0, 1, -1, 0}

// Filled from a call.
var hashed [16]uint32

// Written elsewhere too.
var patched [16]uint8

// Partial fill.
var partial [16]uint8

// Never read in a loop.
var cold [16]uint8

func init() {
	for b := range 256 {
		for k := range 5 {
			digits[b][k] = int8((uint16(uint8(b*int(1))) * 3) >> 8 >> k & 3)
		}
	}
	for i := 0; i < 64; i++ {
		squares[i] = uint16(i * i)
	}
	for i := range hashed {
		hashed[i] = hash(i)
	}
	for i := range patched {
		patched[i] = uint8(i << 1)
	}
	for i := 0; i < 8; i++ {
		partial[i] = uint8(i)
	}
	for i := range cold {
		cold[i] = uint8(i + 1)
	}
}

func hash(i int) uint32 { return uint32(i) * 2654435761 }

func patch() { patched[3] = 0 }

func dot(packed []byte, x []float32) float32 {
	var sum float32
	for i, b := range packed {
		for k := range 5 {
			sum += float32(digits[b][k]) * x[5*i+k] // want "nested loop reads lookup table digits whose entries are exactly"
			sum += float32(literal[k&3]) + float32(hashed[k]) + float32(patched[k]) + float32(partial[k])
		}
	}
	return sum
}

// Single-level loop: PS6151 sees the read, PS6150 needs nesting.
func squareSum(xs []uint8) (total uint32) {
	for _, x := range xs {
		total += uint32(squares[x&63])
	}
	return total
}

func coldRead() uint8 { return cold[0] }
