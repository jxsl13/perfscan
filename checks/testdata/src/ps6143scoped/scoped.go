//go:build !go1.27

// Release-scoped: this build exists for toolchains whose oracle quiets.
package ps6143scoped

import "math"

func abs32(x float32) float32 {
	b := math.Float32bits(x) & 0x7fffffff
	if b > 0x7f800000 {
		b |= 0x00400000
	}
	return math.Float32frombits(b)
}
