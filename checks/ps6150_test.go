package checks

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPS6150(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), PS6150.Analyzer, "ps6150")
}

// PS6151 shares the PS6150 fixture; its expectations are marked "ps6151:" so
// both analyzers can assert against one package.
func TestPS6151(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("testdata/src/ps6150/ps6150.go")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(source), "// want \"nested loop", "// shared \"nested loop")
	text = strings.ReplaceAll(text, "// ps6151: ", "// want ")
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"ps6151/ps6151.go": strings.Replace(text, "package ps6150", "package ps6151", 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, PS6151.Analyzer, "ps6151")
}
