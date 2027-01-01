package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// Run as a source-only test on Linux. No Windows COM, shortcut, registry,
// application or user-directory operation is executed.
func TestToriLegacyWindowsIdentityRefusedBeforeAccess(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "fa6_aumid_windows.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	required := map[string]bool{"Fa6WindowsIdentity": false, "fa6StampShortcuts": false, "fa6StampShortcut": false}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if _, ok := required[fn.Name.Name]; !ok {
			continue
		}
		required[fn.Name.Name] = true
		if fn.Body == nil || len(fn.Body.List) == 0 {
			t.Errorf("%s missing guard", fn.Name.Name)
			continue
		}
		stmt, ok := fn.Body.List[0].(*ast.IfStmt)
		if !ok {
			t.Errorf("%s has no first-statement preview denial", fn.Name.Name)
			continue
		}
		call, ok := stmt.Cond.(*ast.CallExpr)
		if !ok {
			t.Errorf("%s guard is not a preview policy call", fn.Name.Name)
			continue
		}
		ident, ok := call.Fun.(*ast.Ident)
		if !ok || ident.Name != "toriPreviewCredentialsBlocked" || len(call.Args) != 0 {
			t.Errorf("%s lacks exact preview guard", fn.Name.Name)
		}
		if len(stmt.Body.List) != 1 {
			t.Errorf("%s guard must return before access", fn.Name.Name)
			continue
		}
		if _, ok := stmt.Body.List[0].(*ast.ReturnStmt); !ok {
			t.Errorf("%s guard must return before access", fn.Name.Name)
		}
	}
	for name, seen := range required {
		if !seen {
			t.Errorf("missing %s", name)
		}
	}
}

// Installer/runtime identity is also represented by the inherited app-icon
// synchronization hooks; they must not run OS installers or modify shortcuts.
func TestToriLegacyAppIconSyncRefusedBeforeAccess(t *testing.T) {
	for file, names := range map[string][]string{
		"app_icon_sync.go":        {"appIconSync", "appIconFile"},
		"app_icon_sync_darwin.go": {"appIconSyncOS", "appIconSetBundle"},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			found := false
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Name.Name != name {
					continue
				}
				found = true
				if fn.Body == nil || len(fn.Body.List) == 0 {
					t.Errorf("%s missing guard", name)
					continue
				}
				guard, ok := fn.Body.List[0].(*ast.IfStmt)
				if !ok {
					t.Errorf("%s missing early preview guard", name)
					continue
				}
				cond, ok := guard.Cond.(*ast.BinaryExpr)
				if !ok || cond.Op != token.EQL {
					t.Errorf("%s missing exact preview condition", name)
					continue
				}
				call, ok := cond.X.(*ast.CallExpr)
				x, ok2 := cond.Y.(*ast.BasicLit)
				if !ok || !ok2 || x.Value != `"1"` || len(call.Args) != 1 {
					t.Errorf("%s missing exact preview condition", name)
					continue
				}
				a, ok := call.Args[0].(*ast.BasicLit)
				if !ok || a.Value != `"TORI_SOURCE_PREVIEW"` {
					t.Errorf("%s missing preview env", name)
				}
				if len(guard.Body.List) != 1 {
					t.Errorf("%s guard must immediately return", name)
					continue
				}
				if _, ok := guard.Body.List[0].(*ast.ReturnStmt); !ok {
					t.Errorf("%s guard must immediately return", name)
				}
			}
			if !found {
				t.Errorf("missing %s", name)
			}
		}
	}
}

// The raw direct settings SQL path can start an inherited Node helper before
// the backend database guard. It is not a redacted preview API.
func TestToriPreviewDirectSettingsStoreRefusedBeforeAccess(t *testing.T) {
	for file, name := range map[string]string{"gd1_store.go": "run", "gd1_launch.go": "Gd1Prefetch"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != name {
				continue
			}
			found = true
			guard, ok := fn.Body.List[0].(*ast.IfStmt)
			if !ok {
				t.Errorf("%s must deny preview before any access", name)
				continue
			}
			cond, ok := guard.Cond.(*ast.BinaryExpr)
			if !ok || cond.Op != token.EQL {
				t.Errorf("%s missing exact preview condition", name)
				continue
			}
			call, ok := cond.X.(*ast.CallExpr)
			x, ok2 := cond.Y.(*ast.BasicLit)
			if !ok || !ok2 || x.Value != `"1"` || len(call.Args) != 1 {
				t.Errorf("%s missing exact preview condition", name)
				continue
			}
			a, ok := call.Args[0].(*ast.BasicLit)
			if !ok || a.Value != `"TORI_SOURCE_PREVIEW"` {
				t.Errorf("%s missing preview env", name)
			}
			if len(guard.Body.List) != 1 {
				t.Errorf("%s must immediately return", name)
				continue
			}
			if _, ok := guard.Body.List[0].(*ast.ReturnStmt); !ok {
				t.Errorf("%s must immediately return", name)
			}
		}
		if !found {
			t.Errorf("missing %s", name)
		}
	}
}
