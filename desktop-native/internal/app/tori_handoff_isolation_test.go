package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// Tori must not discover or decrypt Alma's saved remote-pairing links.
// Leave the historical import parser/test fixtures available for source
// provenance, but keep even an indirect function-value reference to its
// legacy OS unsealer out of every production source file in this package.
func TestToriLegacyHandoffImportNotReachable(t *testing.T) {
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
			id, ok := n.(*ast.Ident)
			if !ok || declarations[id] {
				return true
			}
			switch id.Name {
			case "x3HandoffImport", "x3ImportElectronHosts", "x3SafeStorageUnsealer":
				t.Errorf("%s: production source references legacy handoff import entry %s", fset.Position(id.Pos()), id.Name)
			}
			return true
		})
	}
}
