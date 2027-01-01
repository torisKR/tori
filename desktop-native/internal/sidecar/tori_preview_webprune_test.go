package sidecar

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// Wb1PruneWeb has a Windows-only deletion path. Inspect the actual first
// guard on all platforms without opening or deleting installation contents.
func TestToriPreviewWebPruneRefusedBeforeAccess(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "wb1_webprune.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Wb1PruneWeb" {
			continue
		}
		guard, ok := fn.Body.List[0].(*ast.IfStmt)
		if !ok {
			t.Fatal("no direct preview guard")
		}
		call, ok := guard.Cond.(*ast.CallExpr)
		if !ok {
			t.Fatal("preview refusal must precede platform/path check")
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok || id.Name != "toriPreviewWebPruneBlocked" {
			t.Fatal("missing preview refusal")
		}
		if len(guard.Body.List) != 1 {
			t.Fatal("must return before touching installation")
		}
		if _, ok := guard.Body.List[0].(*ast.ReturnStmt); !ok {
			t.Fatal("must return before touching installation")
		}
		return
	}
	t.Fatal("Wb1PruneWeb missing")
}
