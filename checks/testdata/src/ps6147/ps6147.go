package ps6147

// Owner issue #813 shape: each nibble holds a 3-bit row field plus a sign bit.
func decode(packed []byte, grid []float32) float32 {
	var sum float32
	for _, b := range packed {
		lo := (b&7)<<5 | (b>>3&1)<<4
		hi := (b>>4&7)<<5 | (b>>7)<<4 // want "re-splits packed byte b into subfields"
		sum += grid[lo] + grid[hi]
	}
	return sum
}

func direct(packed []byte, grid []float32) float32 {
	var sum float32
	for i := range packed {
		sum += grid[uint32(packed[i]&3)<<2+uint32(packed[i]>>2&3)]
		sum += grid[uint32(packed[i]>>4&3)<<2+uint32(packed[i]>>6)] // want "re-splits packed byte packed\\[i\\]"
	}
	return sum
}

// --- negatives ---

// Only one assembled offset per iteration.
func single(packed []byte, grid []float32) float32 {
	var sum float32
	for _, b := range packed {
		sum += grid[(b&7)<<5|(b>>3&1)<<4]
	}
	return sum
}

// Single-field indexes are plain lookups.
func singleFields(packed []byte, grid []float32) float32 {
	var sum float32
	for _, b := range packed {
		sum += grid[b&15] + grid[b>>4]
	}
	return sum
}

// Different packed bytes.
func twoBytes(a, c []byte, grid []float32) float32 {
	var sum float32
	for i := range a {
		sum += grid[(a[i]&7)<<5|(a[i]>>3&1)<<4] + grid[(c[i]&7)<<5|(c[i]>>3&1)<<4]
	}
	return sum
}

// Wider packed values exceed the 256-entry domain.
func words(packed []uint16, grid []float32) float32 {
	var sum float32
	for _, w := range packed {
		sum += grid[(w&7)<<5|(w>>3&1)<<4] + grid[(w>>4&7)<<5|(w>>7&1)<<4]
	}
	return sum
}

// Assembled values that are not used as offsets.
func notOffsets(packed []byte, out []byte) {
	for i, b := range packed {
		lo := (b&7)<<5 | (b>>3&1)<<4
		hi := (b>>4&7)<<5 | (b>>7)<<4
		out[i] = lo ^ hi
	}
}
