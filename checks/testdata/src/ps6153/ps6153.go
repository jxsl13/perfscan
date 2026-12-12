// Synthetic instruction-level fixture modeled on owner issues #845 and #846.
package ps6153

func single(x, w *float32, n int) float32 // want `loads 8 vectors with 2 structured VLD1, each consumed by a single FMLA`

func paired(x, w0, w1 *float32, n int) float32

func narrow(x, w *float32, n int) float32

func otherUse(x, w *float32, n int) float32
