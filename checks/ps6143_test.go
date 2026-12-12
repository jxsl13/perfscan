package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6143(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6143.Analyzer, "ps6143", "ps6143scoped")
}
