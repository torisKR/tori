package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func toriStageFunction(t *testing.T, file, name string) *ast.FuncDecl {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == name && fn.Body != nil {
			return fn
		}
	}
	t.Fatalf("missing source function %s", name)
	return nil
}

func toriStageCalls(node ast.Node, name string) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				found = found || fn.Name == name
			case *ast.SelectorExpr:
				found = found || fn.Sel.Name == name
			}
		}
		return !found
	})
	return found
}

func toriStageRefusalBlock(stmt ast.Stmt) bool {
	block, ok := stmt.(*ast.IfStmt)
	if !ok || len(block.Body.List) != 1 || block.Else != nil {
		return false
	}
	// Require the direct error from p.refuseInheritedNativeStage(). A
	// nested call whose error a wrapper or closure discards is not a gate.
	init, ok := block.Init.(*ast.AssignStmt)
	if !ok || init.Tok != token.DEFINE || len(init.Lhs) != 1 || len(init.Rhs) != 1 {
		return false
	}
	name, ok := init.Lhs[0].(*ast.Ident)
	if !ok || name.Name != "err" {
		return false
	}
	call, ok := init.Rhs[0].(*ast.CallExpr)
	if !ok || len(call.Args) != 0 || call.Ellipsis.IsValid() {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "refuseInheritedNativeStage" {
		return false
	}
	receiver, ok := selector.X.(*ast.Ident)
	if !ok || receiver.Name != "p" {
		return false
	}
	cond, ok := block.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ {
		return false
	}
	left, lok := cond.X.(*ast.Ident)
	right, rok := cond.Y.(*ast.Ident)
	if !lok || !rok || left.Name != "err" || right.Name != "nil" {
		return false
	}
	ret, ok := block.Body.List[0].(*ast.ReturnStmt)
	if !ok || (len(ret.Results) != 1 && len(ret.Results) != 2) {
		return false
	}
	if len(ret.Results) == 2 {
		first, ok := ret.Results[0].(*ast.BasicLit)
		if !ok || first.Kind != token.STRING || first.Value != `""` {
			return false
		}
	}
	last, ok := ret.Results[len(ret.Results)-1].(*ast.Ident)
	return ok && last.Name == "err"
}

// The secondary refusal must only gate the native (non-web) branch. It
// cannot be moved after inherited filesystem/version resolution again.
func toriSecondaryNativeRefusal(stmt ast.Stmt) bool {
	outer, ok := stmt.(*ast.IfStmt)
	if !ok || outer.Init != nil || outer.Else != nil || len(outer.Body.List) != 1 {
		return false
	}
	cond, ok := outer.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.EQL {
		return false
	}
	left, lok := cond.X.(*ast.Ident)
	right, rok := cond.Y.(*ast.BasicLit)
	return lok && rok && left.Name == "webOnly" && right.Kind == token.STRING && right.Value == `""` && toriStageRefusalBlock(outer.Body.List[0])
}

// Read actual source only. No old packer, toolchain installer or app is run.
func TestToriPreviewInheritedNativeStageRefusedBeforeTools(t *testing.T) {
	for _, row := range []struct{ file, name string }{{"stage.go", "stage"}, {"main.go", "build"}} {
		t.Run(row.name, func(t *testing.T) {
			fn := toriStageFunction(t, row.file, row.name)
			if len(fn.Body.List) == 0 || !toriStageRefusalBlock(fn.Body.List[0]) {
				t.Fatalf("legacy %s can touch staging paths or tools before independent native identity refusal", row.name)
			}
		})
	}
	fn := toriStageFunction(t, "main.go", "run")
	primaryGuard, firstLegacy, webReturn, identityGate := -1, -1, -1, -1
	firstPath := len(fn.Body.List)
	for i, stmt := range fn.Body.List {
		if toriStageCalls(stmt, "toriPreviewPackGuard") {
			primaryGuard = i
		}
		if toriStageCalls(stmt, "buildWeb") {
			webReturn = i
		}
		if toriSecondaryNativeRefusal(stmt) {
			identityGate = i
		}
		for _, name := range []string{"moduleRoot", "Abs", "expandHome", "repoVersion", "ReadFile", "buildWeb"} {
			if toriStageCalls(stmt, name) && i < firstPath {
				firstPath = i
			}
		}
		for _, name := range []string{"k2Parsed", "x4Parsed", "m12Parsed", "x4SignPrepare", "k2Prepare", "ensureServer", "stage", "build"} {
			if toriStageCalls(stmt, name) && firstLegacy == -1 {
				firstLegacy = i
			}
		}
	}
	if primaryGuard < 0 || identityGate <= primaryGuard || identityGate >= firstPath || webReturn <= identityGate || firstLegacy <= webReturn {
		t.Fatalf("secondary native refusal must follow the primary web-only guard, precede inherited path reads and native dispatch, and leave web-only return intact: primary=%d gate=%d path=%d web=%d legacy=%d", primaryGuard, identityGate, firstPath, webReturn, firstLegacy)
	}
}

// Keep the source binding and pure refusal explicit. Otherwise a future
// change could move credential/filesystem operations into the method named
// as the gate, or accidentally detach old mygo identity fields from it.
func TestToriPreviewInheritedNativeIdentitySourceBinding(t *testing.T) {
	fn := toriStageFunction(t, "tori_stage_identity_gate.go", "refuseInheritedNativeStage")
	seenNew, seenRefuse := false, false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		pkg, pkgOK := (*ast.Ident)(nil), false
		if ok {
			pkg, pkgOK = selector.X.(*ast.Ident)
		}
		if !ok || !pkgOK || pkg.Name != "stageidentity" {
			t.Errorf("unreviewed function call in native preflight")
			return true
		}
		switch selector.Sel.Name {
		case "New":
			seenNew = true
		case "RefuseNativeStage":
			seenRefuse = true
		default:
			t.Errorf("unreviewed stageidentity call %s", selector.Sel.Name)
		}
		return true
	})
	if !seenNew || !seenRefuse {
		t.Fatal("missing typed canonical candidate or hard refusal")
	}
	stage := toriStageFunction(t, "stage.go", "stage")
	bound := map[string]bool{
		"legacyStageName": false, "legacyStageSlug": false, "legacyStageIdentifier": false,
		"legacyStageScheme": false, "legacyStageBackend": false, "legacyStageRuntimePackage": false,
		"legacyStageMain": false,
	}
	inGuard := map[string]bool{}
	for name := range bound {
		inGuard[name] = false
	}
	ast.Inspect(stage.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if _, ok := bound[id.Name]; ok {
				bound[id.Name] = true
			}
		}
		return true
	})
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if _, ok := inGuard[id.Name]; ok {
				inGuard[id.Name] = true
			}
		}
		return true
	})
	for name := range bound {
		if !bound[name] || !inGuard[name] {
			t.Errorf("legacy identity literal binding drifted for %s", name)
		}
	}
}
