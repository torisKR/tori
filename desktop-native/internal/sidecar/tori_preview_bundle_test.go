package sidecar

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Synthetic files only: the legacy bundle can look complete without being
// a Tori build. It must never be selected by the source-preview resolver.
func TestToriPreviewLegacyBundleNotSelected(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	dir := filepath.Join(t.TempDir(), "alma-server")
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, file := range []string{"runtime/node" + suffix, "runtime/alma-server" + suffix, "lib/server.mjs", "go/alma-server" + suffix, "bin/alma-server"} {
		p := filepath.Join(dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("not executable: "+file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := resolveBundle(dir); got != nil {
		t.Errorf("legacy bundle selected: %s", got.Source)
	}
	node := filepath.Join(dir, "runtime", "node"+suffix)
	if got := Z1BundleNode(dir, node); got != node {
		t.Errorf("selected inherited helper: %s", got)
	}
	if b, err := os.ReadFile(node); err != nil || string(b) != "not executable: runtime/node"+suffix {
		t.Fatal("legacy runtime modified")
	}
}

// StartWith always forces its child's preview marker, even if the parent
// has no marker. Check the resolver seam's default before any discovery.
func TestToriPreviewEntryResolverCannotSelectLegacyBundle(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "sidecar_version.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			v, ok := spec.(*ast.ValueSpec)
			if !ok || len(v.Names) != 1 || v.Names[0].Name != "resolveLaunch" {
				continue
			}
			if len(v.Values) != 1 {
				t.Fatal("missing resolver default")
			}
			id, ok := v.Values[0].(*ast.Ident)
			if !ok || id.Name != "resolvePreviewDevelopment" {
				t.Fatal("preview start must not use inherited bundle resolution")
			}
			return
		}
	}
	t.Fatal("resolver seam missing")
}
