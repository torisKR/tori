package app

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"strings"
	"testing"
)

// Reject production call and function-value references throughout this package,
// including alternate platform files; historical helper declarations may remain.
func TestToriLegacyLogMigrationNotAutomatic(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		declarations := map[*ast.Ident]bool{}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok {
				declarations[fn.Name] = true
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			i, ok := n.(*ast.Ident)
			if ok && !declarations[i] && (i.Name == "fa6MoveStrayHerdrFiles" || i.Name == "x3ElectronUserData") {
				t.Errorf("%s references legacy Alma relocation or fallback: %s", fset.Position(i.Pos()), i.Name)
			}
			return true
		})
	}
}

func TestToriLegacyLogDataPolicyWired(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "fa6_logs.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "fa6UserData" {
			continue
		}
		found = true
		if len(fn.Body.List) != 1 {
			t.Fatal("unexpected data-directory wrapper body")
		}
		ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			t.Fatal("data-directory wrapper does not return policy")
		}
		call, ok := ret.Results[0].(*ast.CallExpr)
		if !ok || len(call.Args) != 3 {
			t.Fatal("data-directory policy arguments missing")
		}
		name, ok := call.Fun.(*ast.Ident)
		if !ok || name.Name != "toriLogDataDir" {
			t.Fatal("data-directory policy not wired")
		}
		var b strings.Builder
		if err := printer.Fprint(&b, token.NewFileSet(), call); err != nil {
			t.Fatal(err)
		}
		if b.String() != `toriLogDataDir(os.Getenv("TORI_SOURCE_PREVIEW") == "1", os.Getenv, sidecar.DataDir)` {
			t.Fatalf("data-directory marker and canonical Tori resolver not wired: %s", b.String())
		}
	}
	if !found {
		t.Fatal("missing data-directory wrapper")
	}
	z, err := parser.ParseFile(token.NewFileSet(), "fa6_zoom.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var wired bool
	ast.Inspect(z, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "fa6ZoomFile" || len(vs.Values) != 1 {
			return true
		}
		var b strings.Builder
		if err := printer.Fprint(&b, token.NewFileSet(), vs.Values[0]); err != nil {
			t.Fatal(err)
		}
		wired = strings.Contains(b.String(), "return toriZoomPath(fa6UserData())")
		return false
	})
	if !wired {
		t.Fatal("zoom path does not apply empty-data-root guard")
	}
}
