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

// Test the actual executable's order without starting any listener, child,
// or user-data store.
func TestToriPreviewDataRootEntryBeforeSchemaAndStartup(t *testing.T) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" || fn.Recv != nil {
			continue
		}
		resolve, publish, prepare, schema, construct := -1, -1, -1, -1, -1
		expectFatalOnMismatch := false
		for i, stmt := range fn.Body.List {
			var b bytes.Buffer
			if err := format.Node(&b, fs, stmt); err != nil {
				t.Fatal(err)
			}
			s := b.String()
			switch {
			case strings.Contains(s, "toriPreviewResolveDataRoot("):
				resolve = i
				for _, value := range []string{"os.UserConfigDir", "o.dataDir", "toriPreviewDataRootEnvValues(os.Environ())"} {
					if !strings.Contains(s, value) {
						t.Fatalf("entry root validation omits %s", value)
					}
				}
			case strings.Contains(s, "toriPreviewSetDataRoot("):
				publish = i
				if !strings.Contains(s, "os.Environ(), os.Unsetenv, os.Setenv") {
					t.Fatal("publish must clear every inherited spelling and set canonical aliases")
				}
			case strings.Contains(s, "prepareDaemonEnv("):
				prepare = i
			case strings.Contains(s, "schema.CheckPreviewDatabase("):
				schema = i
			case strings.Contains(s, "server.New("):
				construct = i
			}
			if strings.Contains(s, "dataDir != checkedDataDir") && strings.Contains(s, "log.Fatal(") {
				expectFatalOnMismatch = true
			}
			if resolve == -1 && strings.Contains(s, `os.Unsetenv("ALMA_DATA_DIR")`) {
				t.Fatal("inherited data directory erased before identity validation")
			}
		}
		if resolve < 0 || publish <= resolve || prepare <= publish || schema <= prepare || construct <= schema {
			t.Fatalf("resolve and publish the checked root before preparing environment, schema access, and startup: %d %d %d %d %d", resolve, publish, prepare, schema, construct)
		}
		if !expectFatalOnMismatch {
			t.Fatal("entry must reject any effective data directory drift")
		}
		return
	}
	t.Fatal("main not found")
}

// Informational commands are local and side-effect-free at the command
// boundary. Do not let inherited data-root inputs reach a Node child for
// help/version, and do not create an app data directory just to print text.
func TestToriPreviewDataRootInfoBeforeProvisioning(t *testing.T) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" || fn.Recv != nil {
			continue
		}
		info, resolve := -1, -1
		for i, stmt := range fn.Body.List {
			var b bytes.Buffer
			if err := format.Node(&b, fs, stmt); err != nil {
				t.Fatal(err)
			}
			s := b.String()
			if strings.Contains(s, "execNode(") {
				t.Fatal("informational commands must not dispatch to the Node runtime")
			}
			if strings.Contains(s, "toriPreviewInformationalOutput(") && strings.Contains(s, "fmt.Println(output)") && strings.Contains(s, "return") {
				info = i
			}
			if strings.Contains(s, "toriPreviewResolveDataRoot(") {
				resolve = i
			}
		}
		if info < 0 || resolve <= info {
			t.Fatal("informational command must return before provisioning data")
		}
		return
	}
	t.Fatal("main not found")
}
