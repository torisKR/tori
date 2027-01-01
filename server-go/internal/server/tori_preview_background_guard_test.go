package server

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"testing"
)

func previewBootFunction(t *testing.T, file, name string) *ast.FuncDecl {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == name {
			return fn
		}
	}
	t.Fatalf("missing %s.%s", file, name)
	return nil
}

func previewBootGuard(e ast.Expr) bool {
	if c, ok := e.(*ast.CallExpr); ok {
		id, _ := c.Fun.(*ast.Ident)
		return id != nil && id.Name == "previewBackgroundDisabled" && len(c.Args) == 0
	}
	return false
}

func previewBootNegatedGuard(e ast.Expr) bool {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.NOT && previewBootGuard(u.X) {
		return true
	}
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.LAND {
		return previewBootNegatedGuard(b.X) || previewBootNegatedGuard(b.Y)
	}
	return false
}

// The actual Run is not launched in this preview test. Require each named
// inherited automatic path to stay under the non-preview branch instead.
func TestToriPreviewBackgroundRunGuards(t *testing.T) {
	fn := previewBootFunction(t, "server.go", "Run")
	needed := map[string]int{
		"s.herdrGoStart": 0, "s.resumeRoomLanes": 0, "s.swarms.Start": 0,
		"s.leads.Start": 0, "s.legion.Start": 0, "s.boards.Start": 0,
		"s.bgResumeHandover": 0, "s.Refs.RunScratchClock": 0, "s.Archive.Run": 0,
		"s.trash.RunTrashSweep": 0, "s.MemSleep.RunScheduler": 0,
		"s.soulGrow.RunScheduler": 0, "s.trash.RunAutoArchive": 0,
		"s.trash.RunWorktreeCleanup": 0, "s.Workspaces.FollowRoot": 0,
	}
	name := func(c *ast.CallExpr) string {
		var b bytes.Buffer
		_ = printer.Fprint(&b, token.NewFileSet(), c.Fun)
		return b.String()
	}
	guarded := map[string]int{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if st, ok := n.(*ast.IfStmt); ok && previewBootNegatedGuard(st.Cond) {
			ast.Inspect(st.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					guarded[name(c)]++
				}
				return true
			})
		}
		if c, ok := n.(*ast.CallExpr); ok {
			if k := name(c); k != "" {
				if _, ok := needed[k]; ok {
					needed[k]++
				}
			}
		}
		return true
	})
	for k, n := range needed {
		if n != 1 || guarded[k] != n {
			t.Errorf("automatic %s calls=%d guarded=%d", k, n, guarded[k])
		}
	}
}

func TestToriPreviewBackgroundHerdrConstructorGuard(t *testing.T) {
	// NewRuntime reads its default shared account/sleep state while
	// constructing the runtime (not only when Start begins). Do not
	// actually instantiate it with an account registry.
	fn := previewBootFunction(t, "g136_herdrgo.go", "herdrGoRuntime")
	if len(fn.Body.List) == 0 {
		t.Fatal("empty constructor")
	}
	g, ok := fn.Body.List[0].(*ast.IfStmt)
	if !ok || !previewBootGuard(g.Cond) || len(g.Body.List) != 1 {
		t.Fatal("constructor has no initial preview guard")
	}
	r, ok := g.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(r.Results) != 1 {
		t.Fatal("preview guard must return nil before construction")
	}
	id, ok := r.Results[0].(*ast.Ident)
	if !ok || id.Name != "nil" {
		t.Fatal("preview guard must return nil before construction")
	}
}
