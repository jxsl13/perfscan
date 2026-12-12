package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6147(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6147.Analyzer, "ps6147")
}
