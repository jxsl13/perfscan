package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6144(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6144.Analyzer, "ps6144")
}
