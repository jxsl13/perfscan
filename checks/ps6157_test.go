package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6157(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6157.Analyzer, "ps6157")
}

func TestPS6158(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6158.Analyzer, "ps6158")
}
