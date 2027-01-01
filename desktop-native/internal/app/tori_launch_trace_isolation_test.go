package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Read source only: compiling or executing the native package before its
// preview marker is set would itself exercise the legacy package init path.
func TestToriLegacyLaunchTraceHooksRemoved(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"../../main.go"}
	found := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		paths = append(paths, name)
		found[name] = true
	}
	for _, name := range []string{"launch_trace.go", "launch_trace_unix.go", "launch_trace_nosig.go", "launch_trace_darwin.go", "launch_trace_other.go", "view.go"} {
		if !found[name] {
			t.Fatalf("missing native source fixture %s", name)
		}
	}
	fset := token.NewFileSet()
	for _, name := range paths {
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		traceFile := strings.HasPrefix(filepath.Base(name), "launch_trace")
		for _, spec := range f.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if p == "runtime/pprof" || traceFile && p == "os/signal" {
				t.Errorf("%s: production profiling hook dependency %s", fset.Position(spec.Pos()), p)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if n.Kind == token.STRING {
					value, err := strconv.Unquote(n.Value)
					if err == nil {
						switch value {
						case "ALMA_HEAPPROF_DIR", "ALMA_LAUNCH_TRACE", "ALMA_LAUNCH_CPUPROF":
							t.Errorf("%s: legacy profiling environment reference %s", fset.Position(n.Pos()), value)
						}
					}
				}
			case *ast.Ident:
				switch n.Name {
				case "LaunchMark", "launchMarkChats", "launchTraceOn", "launchTraceMu", "launchTraceSeen", "launchCPUProf":
					t.Errorf("%s: production legacy launch tracing hook %s", fset.Position(n.Pos()), n.Name)
				}
			case *ast.FuncDecl:
				if traceFile && n.Name.Name == "init" {
					t.Errorf("%s: launch tracing package init must not run before preview startup", fset.Position(n.Pos()))
				}
			case *ast.GoStmt:
				if traceFile {
					t.Errorf("%s: launch tracing must not spawn a background goroutine", fset.Position(n.Pos()))
				}
			}
			return true
		})
	}
}

// The inherited launch hooks are removed, not the observational counters.
func TestToriLaunchTraceReadOnlyCountersRemain(t *testing.T) {
	files := map[string]string{
		"launch_trace.go":        "memClasses",
		"launch_trace_unix.go":   "processCPU",
		"launch_trace_nosig.go":  "processCPU",
		"launch_trace_darwin.go": "processStart",
		"launch_trace_other.go":  "processStart",
	}
	for name, want := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		var exists bool
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == want && fn.Recv == nil && fn.Body != nil {
				exists = true
			}
		}
		if !exists {
			t.Errorf("%s: read-only counter %s absent", name, want)
		}
	}
}
