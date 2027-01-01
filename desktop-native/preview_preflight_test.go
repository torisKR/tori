//go:build !js

package main

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func dispatchPreviewTest(args, env []string, home string) (bool, int, string, string) {
	var out, errOut bytes.Buffer
	handled, code := toriPreviewPreflightDispatch(args,
		func() []string { return env },
		func() (string, error) { return home, nil }, &out, &errOut)
	return handled, code, out.String(), errOut.String()
}

func TestToriPreviewPreflightOrdinaryArgsDoNotTouchEnvironmentOrWriters(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"--other"}, {"/synthetic/ordinary-file"}, {"--self-test-other"}} {
		handled, code := toriPreviewPreflightDispatch(args,
			func() []string { t.Fatal("ordinary startup queried environment"); return nil },
			func() (string, error) { t.Fatal("ordinary startup queried home"); return "", nil }, nil, nil)
		if handled || code != 0 {
			t.Fatalf("ordinary startup handled: %v %d", handled, code)
		}
	}
}

func TestToriPreviewPreflightUnsafeModesAreExclusive(t *testing.T) {
	for _, args := range [][]string{
		{"--tori-preview-preflight"},
		{"--tori-preview-preflight", "/synthetic/new", "--other"},
		{"--other", "--tori-preview-preflight", "/synthetic/new"},
		{"--tori-preview-preflight=/synthetic/new"},
		{"--tori-preview-preflight", "/synthetic/new", "--tori-preview-preflight"},
		{"--self-test"},
		{"--self-test", "--allow-dev"},
		{"--self-test", "--aumid"},
		{"--self-test", "--update", "https://example.invalid"},
		{"--self-test=unexpected"},
		{"extra", "--self-test"},
		{"--tori-preview-preflight", "--self-test"},
		{"--virtual-display-helper", "1920", "1080", "0"},
		{"--virtual-display-probe"},
		{"--virtual-display-helper=malformed"},
		{"ordinary-file", "--virtual-display-probe"},
		{"--tori-preview-preflight", "--virtual-display-helper"},
	} {
		var out, errOut bytes.Buffer
		handled, code := toriPreviewPreflightDispatch(args,
			func() []string { t.Fatal("invalid arguments queried environment"); return nil },
			func() (string, error) { t.Fatal("invalid arguments queried home"); return "", nil }, &out, &errOut)
		if !handled || code != 2 || out.Len() != 0 || errOut.Len() == 0 {
			t.Errorf("invalid args accepted or leaked to startup: %v, code=%d out=%q err=%q", args, code, out.String(), errOut.String())
		}
		if strings.Contains(errOut.String(), "/synthetic/new") || strings.Contains(errOut.String(), "example.invalid") {
			t.Fatal("diagnostic exposed raw argument")
		}
	}
}

func TestToriPreviewPreflightConflictingEnvironment(t *testing.T) {
	for _, override := range []string{"TORI_DATA_DIR=/private-data", "TORI_SERVER_CMD=secret-cmd", "ALMA_DATA_DIR=/private-data", "ALMA_SELFTEST_REPORT=", "ALMA_NATIVE_PREFS=secret-cmd", "ALMA_=", "TORI_SOURCE_PREVIEW=1", "alma_hEaPpRoF_dIr=secret-cmd"} {
		var out, errOut bytes.Buffer
		handled, code := toriPreviewPreflightDispatch([]string{"--tori-preview-preflight", "/not-read-by-this-test"},
			func() []string { return []string{"PATH=/unused", override} },
			func() (string, error) { t.Fatal("conflicting env queried home"); return "", nil }, &out, &errOut)
		if !handled || code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), "environment") {
			t.Fatalf("invalid env not denied before filesystem: code=%d out=%q err=%q", code, out.String(), errOut.String())
		}
		if strings.Contains(errOut.String(), "private-data") || strings.Contains(errOut.String(), "secret-cmd") {
			t.Fatal("diagnostic exposed override value")
		}
	}
}

func freshPreviewDir(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0700); err != nil {
		t.Fatal(err)
	}
	return p
}

func requireLinuxPreview(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("phase-1 filesystem descriptor checks are Linux only")
	}
}

func TestToriPreviewPreflightValidDirectoryRemainsEmpty(t *testing.T) {
	requireLinuxPreview(t)
	dir := freshPreviewDir(t, "new-root")
	home := freshPreviewDir(t, "fake-home")
	handled, code, out, errOut := dispatchPreviewTest([]string{"--tori-preview-preflight", dir}, []string{"HOME=" + home}, home)
	if !handled || code != 0 || !strings.Contains(out, "main launch skipped") || !strings.Contains(out, "not runtime isolation") || errOut != "" {
		t.Fatalf("valid root not accepted: %v %d %q %q", handled, code, out, errOut)
	}
	if strings.Contains(out, dir) || strings.Contains(out, home) {
		t.Fatal("diagnostic exposed private paths")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("preflight wrote to root: %v, %v", entries, err)
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("preflight changed mode: %v", err)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("preflight touched synthetic home: %v, %v", entries, err)
	}
}

func TestToriPreviewPreflightRejectsLexicalHomeLegacyAndMissingPaths(t *testing.T) {
	requireLinuxPreview(t)
	base := freshPreviewDir(t, "base")
	dir := filepath.Join(base, "new")
	home := filepath.Join(base, "home")
	for _, path := range []string{dir, home, filepath.Join(base, "Alma"), filepath.Join(base, ".alma")} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"", "/", ".", "relative", dir + "/", base + "/./new", base + "/home/../new", base + "//new",
		home, base, filepath.Join(base, "Alma"), filepath.Join(base, ".alma"), filepath.Join(base, "missing"), dir + "\000bad",
	} {
		handled, code, out, errOut := dispatchPreviewTest([]string{"--tori-preview-preflight", path}, nil, home)
		if !handled || code != 2 || out != "" || errOut == "" {
			t.Errorf("invalid root accepted: %q %d %q %q", path, code, out, errOut)
		}
		if strings.Contains(errOut, base) {
			t.Fatal("diagnostic exposed raw path")
		}
	}
	var out, errOut bytes.Buffer
	handled, code := toriPreviewPreflightDispatch([]string{"--tori-preview-preflight", dir}, func() []string { return nil },
		func() (string, error) { return "", errors.New("private value") }, &out, &errOut)
	if !handled || code != 2 || out.Len() != 0 || strings.Contains(errOut.String(), "private value") {
		t.Fatal("unknown home was not denied statically")
	}
}

func TestToriPreviewPreflightRejectsFilesystemAliasesModesAndContent(t *testing.T) {
	requireLinuxPreview(t)
	base := freshPreviewDir(t, "base")
	home := freshPreviewDir(t, "fake-home")
	valid := filepath.Join(base, "valid")
	if err := os.Mkdir(valid, 0700); err != nil {
		t.Fatal(err)
	}
	leafLink := filepath.Join(base, "leaf-link")
	parentLink := filepath.Join(base, "parent-link")
	if err := os.Symlink(valid, leafLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(base, parentLink); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	loose := filepath.Join(base, "loose")
	if err := os.Mkdir(loose, 0755); err != nil {
		t.Fatal(err)
	}
	special := freshPreviewDir(t, "sticky")
	if err := os.Chmod(special, 0700|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{leafLink, filepath.Join(parentLink, "valid"), file, loose, special} {
		handled, code, out, errOut := dispatchPreviewTest([]string{"--tori-preview-preflight", dir}, nil, home)
		if !handled || code != 2 || out != "" || errOut == "" {
			t.Errorf("unsafe filesystem path accepted: code=%d out=%q err=%q", code, out, errOut)
		}
	}
	marker := filepath.Join(valid, ".private-marker")
	if err := os.WriteFile(marker, []byte("synthetic confidential"), 0600); err != nil {
		t.Fatal(err)
	}
	handled, code, out, errOut := dispatchPreviewTest([]string{"--tori-preview-preflight", valid}, nil, home)
	if !handled || code != 2 || out != "" || !strings.Contains(errOut, "empty") || strings.Contains(errOut, ".private-marker") {
		t.Fatalf("nonempty root not rejected statically: %d %q %q", code, out, errOut)
	}
	bytes, err := os.ReadFile(marker)
	if err != nil || string(bytes) != "synthetic confidential" {
		t.Fatalf("marker changed: %v", err)
	}
}

type preflightFailWriter struct{}

func (preflightFailWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestToriPreviewPreflightOutputFailure(t *testing.T) {
	requireLinuxPreview(t)
	dir := freshPreviewDir(t, "new-root")
	home := freshPreviewDir(t, "fake-home")
	var errOut bytes.Buffer
	handled, code := toriPreviewPreflightDispatch([]string{"--tori-preview-preflight", dir}, func() []string { return nil },
		func() (string, error) { return home, nil }, preflightFailWriter{}, &errOut)
	if !handled || code != 2 {
		t.Fatal("reported success despite failed output")
	}
}

func TestToriPreviewPreflightMainOrdering(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" {
			continue
		}
		if len(fn.Body.List) == 0 {
			t.Fatal("main is empty")
		}
		first, ok := fn.Body.List[0].(*ast.IfStmt)
		if !ok || first.Init == nil {
			t.Fatal("preflight guard is not first main statement")
		}
		init, ok := first.Init.(*ast.AssignStmt)
		if !ok || len(init.Rhs) != 1 {
			t.Fatal("main guard must call dispatcher directly")
		}
		call, ok := init.Rhs[0].(*ast.CallExpr)
		if !ok {
			t.Fatal("first main statement has no dispatcher call")
		}
		name, ok := call.Fun.(*ast.Ident)
		if !ok || name.Name != "toriPreviewPreflightDispatch" {
			t.Fatal("preflight guard not first in main")
		}
		var selfTestCalls, displayHelperCalls int
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "selfTest" {
					selfTestCalls++
				}
				if id, ok := c.Fun.(*ast.SelectorExpr); ok && (id.Sel.Name == "SlVDHelperMain" || id.Sel.Name == "SlVDProbeMain") {
					displayHelperCalls++
				}
			}
			return true
		})
		if selfTestCalls != 0 {
			t.Fatal("legacy self-test call remains reachable in main")
		}
		if displayHelperCalls != 0 {
			t.Fatal("legacy virtual-display helper call remains reachable in main")
		}
		return
	}
	t.Fatal("main function absent")
}
