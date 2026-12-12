package ps6145

var signs [16][4]uint32
var other [16][4]uint32
var wide [32]uint32

// Owner issue #806 shape: one sign byte expanded through two nibble lookups.
func expand(dst []uint32, packed []byte) {
	for i, b := range packed {
		lo := signs[b&0x0f]
		hi := signs[b>>4] // want "split into nibbles to index the same 16-entry table twice"
		copy(dst[i*8:], lo[:])
		copy(dst[i*8+4:], hi[:])
	}
}

func expandWide(dst []uint32, packed []uint16) {
	for i := range packed {
		lo := signs[packed[i]&15]
		hi := signs[(packed[i]>>4)&0x0f] // want "split into nibbles"
		dst[i] = lo[0] ^ hi[0]
	}
}

// --- negatives ---

// Two different tables.
func twoTables(dst []uint32, packed []byte) {
	for i, b := range packed {
		dst[i] = signs[b&0x0f][0] ^ other[b>>4][0]
	}
}

// Two different packed bytes.
func twoBytes(dst []uint32, a, c []byte) {
	for i := range a {
		dst[i] = signs[a[i]&0x0f][0] ^ signs[c[i]>>4][0]
	}
}

// A 16-bit value shifted by four without a mask is not a nibble.
func unmaskedWide(dst []uint32, packed []uint16) {
	for i, v := range packed {
		dst[i] = signs[v&0x0f][0] ^ signs[v>>4][1]
	}
}

// Outside a loop the expansion is not repeated.
func once(b byte) uint32 {
	return signs[b&0x0f][0] ^ signs[b>>4][0]
}

// Not a 16-entry table.
func notNibbleTable(dst []uint32, packed []byte) {
	for i, b := range packed {
		dst[i] = wide[b&0x0f] ^ wide[b>>4]
	}
}
