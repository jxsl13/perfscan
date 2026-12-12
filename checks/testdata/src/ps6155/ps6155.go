// Synthetic instruction-level fixture modeled on owner issue #842.
package ps6155

func network(hdr, dst *byte, n int) // want `expands packed fields through 6 fixed lane permutations`

func withTable(hdr, dst *byte, n int)

func short(hdr, dst *byte, n int)
