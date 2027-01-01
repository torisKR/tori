package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestIndependentNativeGuardMustUseDirectReceiverAndAssignment(t *testing.T) {
	for _, x := range []struct {
		name, code string
		want       bool
	}{
		{"direct guard", `if err := p.refuseInheritedNativeStage(); err != nil { return err }`, true},
		{"swallowed nested guard", `if err := swallow(p.refuseInheritedNativeStage()); err != nil { return err }`, false},
		{"wrong receiver", `if err := other.refuseInheritedNativeStage(); err != nil { return err }`, false},
		{"closure swallowing guard", `if err := func() error { _ = p.refuseInheritedNativeStage(); return nil }(); err != nil { return err }`, false},
	} {
		t.Run(x.name, func(t *testing.T) {
			src := "package main\nfunc probe() error { " + x.code + "; return nil }"
			f, err := parser.ParseFile(token.NewFileSet(), "synthetic.go", src, 0)
			if err != nil {
				t.Fatal(err)
			}
			stmt := f.Decls[0].(*ast.FuncDecl).Body.List[0]
			if got := toriStageRefusalBlock(stmt); got != x.want {
				t.Errorf("guard shape falsely accepted/rejected, got %v want %v", got, x.want)
			}
		})
	}
}
func TestIndependentSecondaryRunNativeRefusalBeforeAnyPathReads(t *testing.T) {
	fn := toriStageFunction(t, "main.go", "run")
	firstPath, primary, secondary := len(fn.Body.List), -1, -1
	for i, stmt := range fn.Body.List {
		if toriStageCalls(stmt, "toriPreviewPackGuard") {
			primary = i
		}
		for _, name := range []string{"moduleRoot", "expandHome", "Abs", "repoVersion", "ReadFile", "buildWeb"} {
			if toriStageCalls(stmt, name) && i < firstPath {
				firstPath = i
			}
		}
		if block, ok := stmt.(*ast.IfStmt); ok && block.Else == nil && len(block.Body.List) == 1 {
			if c, ok := block.Cond.(*ast.BinaryExpr); ok && c.Op == token.EQL {
				left, lok := c.X.(*ast.Ident)
				right, rok := c.Y.(*ast.BasicLit)
				if lok && rok && left.Name == "webOnly" && right.Kind == token.STRING && right.Value == `""` && toriStageRefusalBlock(block.Body.List[0]) {
					secondary = i
				}
			}
		}
	}
	if !(primary >= 0 && secondary > primary && secondary < firstPath) {
		t.Errorf("secondary native preflight must deny native before legacy path/read dispatch: primary=%d secondary=%d first path=%d", primary, secondary, firstPath)
	}
}
