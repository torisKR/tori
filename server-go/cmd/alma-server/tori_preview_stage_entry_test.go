package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// Never execute main or open a database/listener. The independent Go-only
// stage cannot use a caller-provided correlation marker as authorization.
func TestToriPreviewStageEntryRefusesBeforeRoot(t *testing.T) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" {
			continue
		}
		gate, info, firstEffect := -1, -1, len(fn.Body.List)
		for i, stmt := range fn.Body.List {
			var b bytes.Buffer
			if err := format.Node(&b, fs, stmt); err != nil {
				t.Fatal(err)
			}
			s := b.String()
			if strings.Contains(s, "toriPreviewInformationalOutput(") {
				info = i
			}
			if strings.Contains(s, "toriPreviewServeGate()") {
				if !strings.Contains(s, "err != nil") || !strings.Contains(s, "log.Fatal(err)") {
					t.Fatal("expected fail-closed stage gate")
				}
				gate = i
			}
			for _, effect := range []string{"toriPreviewResolveDataRoot(", "prepareDaemonEnv(", "schema.CheckPreviewDatabase(", "gctune.Start(", "listenDaemon(", "server.New("} {
				if strings.Contains(s, effect) && i < firstEffect {
					firstEffect = i
				}
			}
		}
		if info < 0 || gate <= info || gate >= firstEffect {
			t.Fatalf("informational commands must precede the stage gate; gate must precede all startup effects: info=%d gate=%d effect=%d", info, gate, firstEffect)
		}
		return
	}
	t.Fatal("main not found")
}

func TestToriPreviewStageGateRejectsSpoofedInstance(t *testing.T) {
	for _, marker := range []string{"", "1", "0123456789abcdef0123456789abcdef"} {
		t.Setenv("TORI_INSTANCE_ID", marker)
		t.Setenv("ALMA_NODE_BIN", "synthetic-untrusted-node")
		t.Setenv("ALMA_NODE_SERVER", "synthetic-untrusted-script")
		if err := toriPreviewServeGate(); err == nil {
			t.Fatalf("marker %q authorized an incomplete backend", marker)
		}
	}
}

// The second guard also refuses to choose any executable/script until a real
// reviewed stage launch provider exists. The test does not execute main.
func TestToriPreviewChildTargetsHaveNoLegacyFallback(t *testing.T) {
	t.Setenv("ALMA_NODE_BIN", "synthetic-caller-node")
	t.Setenv("ALMA_NODE_SERVER", "synthetic-caller-script")
	t.Setenv("PATH", "synthetic-untrusted-path")
	node, script, err := toriPreviewChildTargets()
	if err == nil || node != "" || script != "" {
		t.Fatalf("unreviewed targets selected: %q/%q, %v", node, script, err)
	}
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && (fn.Name.Name == "nodeBin" || fn.Name.Name == "nodeScript") {
			t.Fatalf("legacy fallback helper survived: %s", fn.Name.Name)
		}
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" {
			continue
		}
		childGuard, strictGuard, firstEffect := -1, -1, len(fn.Body.List)
		boundConfig := false
		for i, stmt := range fn.Body.List {
			var b bytes.Buffer
			if err := format.Node(&b, fs, stmt); err != nil {
				t.Fatal(err)
			}
			s := b.String()
			if strings.Contains(s, "toriPreviewChildTargets()") {
				childGuard = i
			}
			if strings.Contains(s, "!filepath.IsAbs(nodePath)") && strings.Contains(s, "!filepath.IsAbs(scriptPath)") && strings.Contains(s, "log.Fatal(") {
				strictGuard = i
			}
			if strings.Contains(s, "server.New(") && strings.Contains(s, "Node:   nodePath") && strings.Contains(s, "Script: scriptPath") {
				boundConfig = true
			}
			for _, effect := range []string{"toriPreviewResolveDataRoot(", "prepareDaemonEnv(", "listenDaemon(", "server.New("} {
				if strings.Contains(s, effect) && i < firstEffect {
					firstEffect = i
				}
			}
		}
		if childGuard < 0 || strictGuard <= childGuard || strictGuard >= firstEffect || !boundConfig {
			t.Fatal("absolute child guard must precede all startup effects")
		}
		return
	}
	t.Fatal("main not found")
}
