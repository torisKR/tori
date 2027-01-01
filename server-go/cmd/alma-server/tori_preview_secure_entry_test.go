package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"testing"
)

// The actual preview command must refuse an inability to scrub inherited
// storage credentials before it copies the environment or invokes any child.
// Do not execute the application: its inherited startup has other side effects.
func TestToriPreviewSecureStoreEntryBeforeDispatch(t *testing.T) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range f.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" || fn.Recv != nil {
			continue
		}
		if len(fn.Body.List) < 2 {
			t.Fatal("main entry incomplete")
		}
		guard, ok := fn.Body.List[1].(*ast.IfStmt)
		if !ok || guard.Init != nil || guard.Else != nil || len(guard.Body.List) != 1 {
			t.Fatal("missing fail-closed pre-dispatch secure-store environment guard")
		}
		var cond, body bytes.Buffer
		if err := format.Node(&cond, fs, guard.Cond); err != nil {
			t.Fatal(err)
		}
		if err := format.Node(&body, fs, guard.Body.List[0]); err != nil {
			t.Fatal(err)
		}
		if cond.String() != "!toriPreviewScrubSecureStoreEnv(os.Environ(), os.Unsetenv)" ||
			body.String() != `log.Fatal("Tori source preview: inherited secure-store environment could not be cleared")` {
			t.Fatal("secure store scrub must run unconditionally and refuse failure")
		}
		return
	}
	t.Fatal("actual main entry not found")
}
