package checks

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func ps6156Run(t *testing.T, goSource string, native map[string]string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "backend.go", goSource, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var others []string
	for name, text := range native {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		others = append(others, path)
	}
	var messages []string
	pass := &analysis.Pass{Analyzer: PS6156.Analyzer, Fset: fset, Files: []*ast.File{file}, OtherFiles: others,
		Report: func(d analysis.Diagnostic) { messages = append(messages, d.Message) }}
	if _, err := runPS6156(pass); err != nil {
		t.Fatal(err)
	}
	return messages
}

func TestPS6156(t *testing.T) {
	t.Parallel()
	const plainGo = "package backend\n"
	const metal = "id<MTLLibrary> lib = [device newLibraryWithSource:src options:nil error:&err];\n"
	cases := []struct {
		name   string
		goSrc  string
		native map[string]string
		want   []string
	}{
		{"metalSource", plainGo, map[string]string{"backend.m": metal}, []string{"newLibraryWithSource"}},
		{"cgoPreambleOpenCL", "package backend\n\n/*\n#include <CL/cl.h>\nstatic int build(cl_program p) { return clBuildProgram(p, 0, 0, 0, 0, 0); }\n*/\nimport \"C\"\n", nil, []string{"clBuildProgram"}},
		{"cudaNVRTC", plainGo, map[string]string{"jit.cu": "nvrtcCompileProgram(prog, 0, NULL);\n"}, []string{"nvrtcCompileProgram"}},
		// Negatives.
		{"offlineLoaderPresent", plainGo, map[string]string{"backend.m": metal, "load.m": "id<MTLLibrary> lib = [device newLibraryWithURL:url error:&err];\n"}, nil},
		{"commentOnly", plainGo, map[string]string{"backend.m": "// newLibraryWithSource is avoided here\n"}, nil},
		{"stringOnly", plainGo, map[string]string{"backend.m": "const char *s = \"newLibraryWithSource\";\n"}, nil},
		{"nonCgoComment", "package backend\n\n// clBuildProgram is mentioned in docs only.\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ps6156Run(t, tc.goSrc, tc.native)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d diagnostics %q, want %v", len(got), got, tc.want)
			}
			for i, api := range tc.want {
				if !strings.Contains(got[i], "compiled at runtime with "+api) {
					t.Fatalf("diagnostic %q does not name %s", got[i], api)
				}
			}
		})
	}
}
