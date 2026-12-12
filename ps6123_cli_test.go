package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestPS6123OmittedConditionCLI pins #1020: a configured PS6123 scan of a
// direct pure helper call inside `for i := 0; ; i++` panicked in
// ps6123StableFor before any finding was emitted.
func TestPS6123OmittedConditionCLI(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	scanner := filepath.Join(root, "perfscan")
	if runtime.GOOS == "windows" {
		scanner += ".exe"
	}
	if output, err := exec.CommandContext(ctx, "go", "build", "-o", scanner, ".").CombinedOutput(); err != nil {
		t.Fatalf("build scanner: %v: %s", err, output)
	}
	header := "package repro\n\nfunc helper(x int) int { return x * 2 }\n\n"
	cases := []struct{ name, body string }{
		{"omittedConditionWithPost", "func Sum(n int) int {\n\tsum := 0\n\tfor i := 0; ; i++ {\n\t\tif i >= n {\n\t\t\treturn sum\n\t\t}\n\t\tsum += helper(i)\n\t}\n}\n"},
		{"omittedConditionWithoutPost", "func Sum(n int) int {\n\tsum := 0\n\tfor i := 0; ; {\n\t\tif i >= n {\n\t\t\treturn sum\n\t\t}\n\t\tsum += helper(i)\n\t\ti++\n\t}\n}\n"},
		{"noInitializer", "func Sum(n int) int {\n\tsum, i := 0, 0\n\tfor {\n\t\tif i >= n {\n\t\t\treturn sum\n\t\t}\n\t\tsum += helper(i)\n\t\ti++\n\t}\n}\n"},
		{"boundedControl", "func Sum(n int) int {\n\tsum := 0\n\tfor i := 0; i < n; i++ {\n\t\tsum += helper(i)\n\t}\n\treturn sum\n}\n"},
		{"unreachableCall", "func Sum(n int) int {\n\tsum := 0\n\tfor i := 0; ; i++ {\n\t\tif i >= n {\n\t\t\treturn sum\n\t\t}\n\t\tif false {\n\t\t\tsum += helper(i)\n\t\t}\n\t}\n}\n"},
	}
	for _, tc := range cases {
		dir := filepath.Join(root, tc.name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{
			"go.mod":        "module example.com/repro\n\ngo 1.25\n",
			"perfscan.yaml": `{"pureComputeFuncs":["helper"]}` + "\n",
			"repro.go":      header + tc.body,
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.CommandContext(ctx, scanner, "-config", "perfscan.yaml", "-checks", "PS6123", "-exit-zero", "-json", "./...")
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) || err != nil {
			t.Errorf("%s: %v: %s", tc.name, err, output)
			continue
		}
		if text := strings.TrimSpace(string(output)); strings.Contains(text, "panic") || text != "[]" {
			t.Errorf("%s: want empty JSON findings, got %s", tc.name, text)
		}
	}
}
