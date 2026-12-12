package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6145(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6145.Analyzer, "ps6145")
}
