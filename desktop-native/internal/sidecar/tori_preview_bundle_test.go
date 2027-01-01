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

// A writable ancestor marker is not executable provenance. The original
// resolver returned bare "node" and an arbitrary ancestor server script.
// The fixture is inert and this test never starts any executable.
func TestToriPreviewUnverifiedDevelopmentCannotLaunch(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"bin", "nested"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"TORI_SOURCE_PREVIEW.md", "bin/server.mjs"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte("synthetic inert marker"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(filepath.Join(root, "nested"))
	t.Setenv("PATH", filepath.Join(root, "untrusted-bin"))
	t.Setenv("TORI_SERVER_CMD", "")
	t.Setenv("ELECTRON_RUN_AS_NODE", "")
	for _, marker := range []string{"", "0", "1"} {
		t.Setenv("TORI_SOURCE_PREVIEW", marker)
		got, err := resolvePreviewDevelopment()
		if got != nil || err == nil {
			t.Fatalf("marker %q selected unverified checkout: %+v, %v", marker, got, err)
		}
	}
	// The independent Go-only stage does not contain Node or prove both
	// backend halves, and must not turn into an implicit production fallback.
	if err := os.Mkdir(filepath.Join(root, "tori-server"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve()
	if got != nil || err == nil {
		t.Fatalf("marked preview selected incomplete stage: %+v, %v", got, err)
	}
	// Preserve the historical non-preview helper's result as an inert
	// resolution result; this is not a Tori source-preview launch.
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	got, err = resolveDevelopment("")
	if err != nil || got == nil || got.Name != "node" || len(got.Args) != 1 {
		t.Fatalf("non-preview discovery changed: %+v, %v", got, err)
	}
}
