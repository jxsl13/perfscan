// Synthetic instruction-level fixture modeled on owner issue #805.
package ps6144

func nested(ptr *byte, n int) uint64 // want `runs a literal 2-trip counter nested under an outer loop`

func once(ptr *byte) uint64 // want `runs a literal 3-trip counter and runs once per call`

func large(ptr *byte) uint64

func counterUsed(ptr *byte) uint64

func innerBranch(ptr *byte) uint64

func fiveTrips(ptr *byte) uint64

func call(ptr *byte) uint64

func withBody(ptr *byte) uint64 { return 0 }
