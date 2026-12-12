package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6146(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6146.Analyzer, "ps6146")
}
