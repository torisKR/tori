package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// Deliberately source-only: native package initialization is outside the
// preview startup marker; credential-store APIs and the app must never run
// during this test, even on a machine with an existing Alma installation.
func TestToriPreviewCredentialBoundaries(t *testing.T) {
	checks := map[string][]string{
		"ss_server_key.go":          {"ssServerKey", "SafeStorageEnv", "ssElectronCBCKey"},
		"ks_keyfile.go":             {"ksSecrets", "Get", "Set", "mirror", "ksReadKeyFile"},
		"handoff_pairing.go":        {"hoHosts", "canRemember", "load", "save", "remember", "open", "forget", "aead", "available"},
		"hdm_remote.go":             {"hdmAdd", "hdmKnows", "hdmLink", "hdmRename"},
		"x3_safestorage_darwin.go":  {"x3SafeStorageUnsealer", "x3SafeStorageCBCKey"},
		"x3_safestorage_linux.go":   {"x3SafeStorageUnsealer"},
		"x3_safestorage_windows.go": {"x3SafeStorageUnsealer", "x3SafeStorageGCMKey", "x3DPAPIOpen"},
		"ks_keyfile_windows.go":     {"ksSealKeyFile", "ksOpenKeyFile"},
		"ks_keyfile_plain.go":       {"ksSealKeyFile", "ksOpenKeyFile"},
		"z6w_kwallet_linux.go":      {"z6wKWalletPassword", "z6wKWalletKey"},
	}
	for path, names := range checks {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			want := name
			found := false
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Name.Name != want {
					continue
				}
				found = true
				if fn.Body == nil || len(fn.Body.List) == 0 {
					t.Errorf("%s:%s has no boundary", path, name)
					continue
				}
				guard, ok := fn.Body.List[0].(*ast.IfStmt)
				if !ok {
					t.Errorf("%s:%s must deny preview before other operations", path, name)
					continue
				}
				call, ok := guard.Cond.(*ast.CallExpr)
				if !ok {
					t.Errorf("%s:%s lacks preview guard", path, name)
					continue
				}
				allowed := false
				switch id := call.Fun.(type) {
				case *ast.Ident:
					allowed = id.Name == "toriPreviewCredentialsBlocked"
				case *ast.SelectorExpr:
					allowed = id.Sel.Name == "credentialsBlocked"
				}
				if !allowed {
					t.Errorf("%s:%s lacks preview guard", path, name)
				}
				if guard.Body == nil || len(guard.Body.List) != 1 {
					t.Errorf("%s:%s preview branch must return immediately", path, name)
					continue
				}
				if _, ok := guard.Body.List[0].(*ast.ReturnStmt); !ok {
					t.Errorf("%s:%s preview branch must return immediately", path, name)
				}
			}
			if !found {
				t.Errorf("%s: expected source boundary %s", path, name)
			}
		}
	}
}

func TestToriMainDoesNotPrewarmCredentialStore(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "../../main.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		s, ok := n.(*ast.SelectorExpr)
		if ok && (s.Sel.Name == "SafeStorageEnv" || s.Sel.Name == "DetectKeychainService") {
			t.Errorf("%s: preview native entry must not invoke %s", fset.Position(s.Pos()), s.Sel.Name)
		}
		return true
	})
}
