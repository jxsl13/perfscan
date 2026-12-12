package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6152(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6152.Analyzer, "ps6152")
}

func TestPS6153(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6153.Analyzer, "ps6153")
}
