package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6154(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6154.Analyzer, "ps6154")
}

func TestPS6155(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6155.Analyzer, "ps6155")
}
