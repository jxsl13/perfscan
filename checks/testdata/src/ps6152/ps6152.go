// Synthetic instruction-level fixture modeled on owner issue #844.
package ps6152

func insert(dst, lo, hi *byte, n int) // want `merges with VBIT under loop-invariant mask V30.B16`

func maskChanges(dst, lo, hi *byte, n int)

func outsideLoop(dst, lo, hi *byte)

func andOr(dst, lo, hi *byte, n int)
