package checks

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6142(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6142.Analyzer, "ps6142")
}

func TestPS6142Metadata(t *testing.T) {
	t.Parallel()
	if PS6142.AutoFix || PS6142.NeedsConfig || PS6142.Analyzer.Name != PS6142.ID {
		t.Fatalf("PS6142 must be an advisory, vocabulary-free check: %+v", PS6142)
	}
}
