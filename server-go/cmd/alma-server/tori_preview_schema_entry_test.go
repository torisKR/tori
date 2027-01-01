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

// The public HTTP listener is started before Server.Run can complete.
// Check the actual command, without launching a server or touching a DB.
func TestToriPreviewSchemaEntryBeforeListening(t *testing.T) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "main" || fn.Recv != nil {
			continue
		}
		preflight, resolve, ownership := -1, -1, -1
		firstEffect := len(fn.Body.List)
		fatalRun := false
		for i, stmt := range fn.Body.List {
			var b bytes.Buffer
			if err := format.Node(&b, fs, stmt); err != nil {
				t.Fatal(err)
			}
			s := b.String()
			if strings.Contains(s, "prepareDaemonEnv(") {
				resolve = i
			}
			if strings.Contains(s, "schema.CheckPreviewDatabase(") {
				guard, ok := stmt.(*ast.IfStmt)
				if !ok || guard.Init == nil || guard.Else != nil || len(guard.Body.List) != 1 || !strings.Contains(s, "filepath.Join(dataDir, store.DBFile)") || !strings.Contains(s, "err != nil") || !strings.Contains(s, `log.Fatal("Tori source preview: legacy or unreadable credential database denied before startup")`) {
					t.Fatal("expected fail-closed check of the effective database path without logging data")
				}
				preflight = i
			}
			if strings.Contains(s, "!schema.InGo()") && strings.Contains(s, `log.Fatal("Tori source preview requires Go-owned schema migration")`) {
				ownership = i
			}
			for _, effect := range []string{"gctune.Start(", "debugsrv.Start(", "listenDaemon(", "server.New(", "hs.Serve("} {
				if strings.Contains(s, effect) && i < firstEffect {
					firstEffect = i
				}
			}
			if strings.Contains(s, "runErr != nil") && strings.Contains(s, "os.Exit(1)") {
				fatalRun = true
			}
		}
		if resolve < 0 || preflight <= resolve || preflight >= firstEffect {
			t.Fatalf("effective data directory must be checked before startup/listen/constructor: resolve=%d check=%d effect=%d", resolve, preflight, firstEffect)
		}
		if ownership < 0 || ownership >= firstEffect {
			t.Fatal("unsupported Node-owned schema configuration must be refused before the listener")
		}
		if !fatalRun {
			t.Fatal("a startup rejection from Server.Run must not report successful process exit")
		}
		return
	}
	t.Fatal("main not found")
}
