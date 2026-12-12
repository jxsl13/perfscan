package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6148(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6148.Analyzer, "ps6148", "ps6148leaf")
}

func TestPS6149(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6149.Analyzer, "ps6149", "ps6148leaf")
}
