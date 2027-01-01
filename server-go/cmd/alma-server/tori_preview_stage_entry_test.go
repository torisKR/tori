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
