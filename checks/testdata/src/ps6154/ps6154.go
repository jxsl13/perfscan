// Synthetic instruction-level fixture modeled on owner issue #841.
package ps6154

func header(blocks, x *byte, n int) float32 // want `expands a packed header with 6 scalar loads from fixed offsets of R2`

func scalarOnly(blocks *byte, n int) float32

func fewFields(blocks, x *byte, n int) float32
