package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6159(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6159.Analyzer, "ps6159")
}

func TestPS6160(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6160.Analyzer, "ps6160")
}

func TestPS6161(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6161.Analyzer, "ps6161")
}
