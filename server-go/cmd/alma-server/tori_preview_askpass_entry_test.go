package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Parse the actual source rather than execute this command with legacy
// environment variables, which could start the old network helper. The
// production entrypoint must terminate before any command dispatch or child
// process startup and must not import the legacy helper at all.
func TestToriPreviewAskpassEntryGuard(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var entry *ast.FuncDecl
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			if imp.Path.Value == `"github.com/yetone/alma/server-go/internal/sshlogin"` {
				t.Errorf("%s still imports the legacy SSH askpass helper", name)
			}
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "main" {
				entry = fn
			}
		}
	}
	if entry == nil || entry.Body == nil || len(entry.Body.List) == 0 {
		t.Fatal("actual main entrypoint not found")
	}
	guard, ok := entry.Body.List[0].(*ast.IfStmt)
	if !ok || guard.Init != nil || guard.Else != nil || len(guard.Body.List) != 1 {
		t.Fatal("first executable statement must be the unconditional askpass rejection guard")
	}
	var cond, body bytes.Buffer
	if err := format.Node(&cond, fset, guard.Cond); err != nil {
		t.Fatal(err)
	}
	if err := format.Node(&body, fset, guard.Body.List[0]); err != nil {
		t.Fatal(err)
	}
	if cond.String() != "toriPreviewAskpassRequested(os.LookupEnv)" {
		t.Errorf("unexpected entry guard condition: %s", cond.String())
	}
	if body.String() != `log.Fatal("Tori source preview: SSH askpass is disabled")` {
		t.Errorf("askpass rejection must exit nonzero without dispatch or logging inherited values: %s", body.String())
	}
}
