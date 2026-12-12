package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6162(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6162.Analyzer, "ps6162")
}
