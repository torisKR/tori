package main

import (
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"testing"
)

// Register representative actual almapack flags, but run only the pure preview
// guard. No packer, external tool, artifact writer or network is invoked.
func toriPreviewGuardFlags() (*flag.FlagSet, *string) {
	f := flag.NewFlagSet("almapack-test", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	webOnly := f.String("web-only", "", "")
	for _, name := range []string{
		"repo", "version", "publish", "publish-url", "upload-cmd", "verify",
		"x4-win-sign", "check-macos-min", "target", "out", "vendor",
		"feed-url", "channel", "node", "fetch-node", "server-patches",
		"notes", "win-install-dir", "future-release-operation",
	} {
		f.String(name, "", "")
	}
	for _, name := range []string{
		"require-signing", "sign-dry-run", "electron-takeover", "dmg",
		"installer", "skip-feed", "self-test", "appimage", "rpm", "go-server", "rebuild-server", "require-analytics",
	} {
		f.Bool(name, false, "")
	}
	return f, webOnly
}

func TestToriPreviewPackGuard(t *testing.T) {
	web := []string{"-web-only", "synthetic output"}
	cases := []struct {
		name    string
		args    []string
		allowed bool
	}{
		{"only documented web mode", web, true},
		{"repo and version carry web metadata", []string{"--repo", "synthetic-repo", "--version=0.1.0-dev", "--web-only=synthetic-output"}, true},
		{"no mode", nil, false},
		{"metadata without mode", []string{"-version=0.1.0"}, false},
		{"empty explicit mode", []string{"-web-only="}, false},
		{"blank explicit mode", []string{"-web-only= \t"}, false},
		{"release flag mixed", append(append([]string{}, web...), "-publish=synthetic"), false},
		{"publish URL mixed", append(append([]string{}, web...), "-publish-url=synthetic"), false},
		{"upload command flag mixed", append(append([]string{}, web...), "-upload-cmd=synthetic"), false},
		{"release verify mixed", append(append([]string{}, web...), "-verify=synthetic"), false},
		{"sign flag mixed", append(append([]string{}, web...), "-x4-win-sign=synthetic"), false},
		{"legacy app inspect mixed", append(append([]string{}, web...), "-check-macos-min=synthetic"), false},
		{"installer flag false still mixed", append(append([]string{}, web...), "-installer=false"), false},
		{"release flag empty still mixed", append(append([]string{}, web...), "-publish="), false},
		{"selftest still mixed", append(append([]string{}, web...), "-self-test"), false},
		{"target still mixed", append(append([]string{}, web...), "-target=darwin/arm64"), false},
		{"out still mixed", append(append([]string{}, web...), "-out=synthetic"), false},
		{"disable inherited feed is not web mode", append(append([]string{}, web...), "-skip-feed"), false},
		{"extra positional", append(append([]string{}, web...), "extra"), false},
		{"flags after positional", append(append([]string{}, web...), "extra", "-repo=ignored"), false},
		{"flags after sentinel", append(append([]string{}, web...), "--", "-repo=ignored"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, value := toriPreviewGuardFlags()
			if err := f.Parse(tc.args); err != nil {
				t.Fatalf("fixture parse: %v", err)
			}
			err := toriPreviewPackGuard(f, *value)
			if got := err == nil; got != tc.allowed {
				t.Fatalf("admission = %t, want %t", got, tc.allowed)
			}
		})
	}
}

func TestToriPreviewPackRejectsUnknownFlag(t *testing.T) {
	f, _ := toriPreviewGuardFlags()
	if err := f.Parse([]string{"-web-only=synthetic", "-unknown=synthetic"}); err == nil {
		t.Fatal("unknown flag accepted by parser")
	}
}

func TestToriPreviewPackRequiresExplicitParsedMode(t *testing.T) {
	f, _ := toriPreviewGuardFlags()
	if err := toriPreviewPackGuard(f, "synthetic"); err == nil {
		t.Fatal("unparsed mode accepted")
	}
	if err := f.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if err := toriPreviewPackGuard(f, "synthetic"); err == nil {
		t.Fatal("non-explicit mode accepted")
	}
}

// The actual run function is parsed as source data, not executed. Keep the
// explicit deny gate and the web-only return ahead of all inherited release
// dispatchers. This narrowly checks the control flow that previously allowed
// mixed modes to reach native/signing/publishing code; it is not a sandbox.
func TestToriPreviewPackRunOrdering(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var run *ast.FuncDecl
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "run" {
			run = fn
			break
		}
	}
	if run == nil || run.Body == nil {
		t.Fatal("run function not found")
	}
	callNamed := func(node ast.Node, want string) bool {
		found := false
		ast.Inspect(node, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				switch name := call.Fun.(type) {
				case *ast.Ident:
					found = found || name.Name == want
				case *ast.SelectorExpr:
					found = found || name.Sel.Name == want
				}
			}
			return !found
		})
		return found
	}
	parseAt, gateAt, webAt := -1, -1, -1
	for i, stmt := range run.Body.List {
		if callNamed(stmt, "Parse") {
			parseAt = i
		}
		if block, ok := stmt.(*ast.IfStmt); ok {
			if block.Init != nil && callNamed(block.Init, "toriPreviewPackGuard") {
				// An accepted guard call must directly return its error.
				if cond, ok := block.Cond.(*ast.BinaryExpr); ok && cond.Op == token.NEQ &&
					len(block.Body.List) == 1 {
					if ret, ok := block.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
						gateAt = i
					}
				}
			}
			if cond, ok := block.Cond.(*ast.BinaryExpr); ok && cond.Op == token.NEQ {
				left, lok := cond.X.(*ast.Ident)
				right, rok := cond.Y.(*ast.BasicLit)
				if lok && left.Name == "webOnly" && rok && right.Value == `""` && len(block.Body.List) > 0 {
					last := block.Body.List[len(block.Body.List)-1]
					if ret, ok := last.(*ast.ReturnStmt); ok && len(ret.Results) == 1 && callNamed(ret, "buildWeb") {
						webAt = i
					}
				}
			}
		}
	}
	if parseAt < 0 || gateAt <= parseAt || webAt <= gateAt {
		t.Fatalf("guard or web-only return misplaced (parse=%d guard=%d web return=%d)", parseAt, gateAt, webAt)
	}
	for i, stmt := range run.Body.List {
		for _, name := range []string{
			"k2Parsed", "x4Parsed", "m12Parsed", "x4SignPrepare", "gb1RequireKey",
			"k2Prepare", "ensureServer", "stage", "build", "notarize", "release", "runSelfTest",
		} {
			if callNamed(stmt, name) && i <= webAt {
				t.Errorf("legacy %s appears before the source-preview web-only return", name)
			}
		}
	}
}

func TestToriPreviewPackRejectsEveryUnlistedExplicitFlag(t *testing.T) {
	f, _ := toriPreviewGuardFlags()
	f.VisitAll(func(fl *flag.Flag) {
		switch fl.Name {
		case "web-only", "repo", "version":
			return
		}
		t.Run(fl.Name, func(t *testing.T) {
			flags, mode := toriPreviewGuardFlags()
			// Even an explicit default/empty value is a mixed-mode flag.
			args := []string{"-web-only=synthetic", "-" + fl.Name + "=" + fl.DefValue}
			if err := flags.Parse(args); err != nil {
				t.Fatal(err)
			}
			if err := toriPreviewPackGuard(flags, *mode); err == nil {
				t.Fatal("unlisted explicit flag admitted")
			}
		})
	})
}

// Alma's retained installer hooks are intrinsically Alma-specific even with
// takeover disabled. This is not permission to execute them: the command-mode
// preview guard still blocks every native package/release operation.
func TestToriLegacyInstallerIdentityGate(t *testing.T) {
	for _, id := range []string{
		"", "com.toris.tori", "com.toris.tori.native", "COM.YETONE.ALMA",
		"com.yetone.alma ", " com.yetone.alma", "com.yetone.alma\x00", "com.yetone.alma.other",
	} {
		t.Run(id, func(t *testing.T) {
			if err := legacyInstallerIdentityGuard(id); err == nil {
				t.Fatal("non-Alma identity admitted to legacy Alma installer hooks")
			}
		})
	}
	if err := legacyInstallerIdentityGuard("com.yetone.alma"); err != nil {
		t.Fatalf("retained upstream Alma identity unexpectedly denied: %v", err)
	}
}

// Check the actual mutation boundaries as source, without invoking an installer,
// touching any registry or constructing a release. The guard must be the
// first statement in each relevant helper, return its error, and appear ahead
// of writes and legacy framework/include generation.
func TestToriLegacyInstallerGuardBeforeHookWrites(t *testing.T) {
	for _, tc := range []struct {
		file, function string
		writes         []string
	}{
		{"fa6_win.go", "fa6Include", []string{"MkdirAll", "WriteFile", "fa6NSIS"}},
		{"z1_electron.go", "z1Config", []string{"z1SquirrelStub", "fa6Include"}},
	} {
		t.Run(tc.function, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), tc.file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			var body *ast.BlockStmt
			for _, decl := range f.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == tc.function {
					body = fn.Body
				}
			}
			if body == nil || len(body.List) < 2 {
				t.Fatal("missing legacy helper body")
			}
			callNamed := func(node ast.Node, want string) bool {
				found := false
				ast.Inspect(node, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok {
						switch name := call.Fun.(type) {
						case *ast.Ident:
							found = found || name.Name == want
						case *ast.SelectorExpr:
							found = found || name.Sel.Name == want
						}
					}
					return !found
				})
				return found
			}
			// z1Config's first statement selects the platform. fa6Include's
			// first statement is the guard itself. Find the guard in the
			// first statement only, and require immediate return of its error.
			guardReturnsErr := false
			ast.Inspect(body.List[0], func(n ast.Node) bool {
				b, ok := n.(*ast.IfStmt)
				if !ok || b.Init == nil || !callNamed(b.Init, "legacyInstallerIdentityGuard") {
					return true
				}
				cond, ok := b.Cond.(*ast.BinaryExpr)
				if !ok || cond.Op != token.NEQ || len(b.Body.List) != 1 {
					return true
				}
				ret, ok := b.Body.List[0].(*ast.ReturnStmt)
				if !ok || len(ret.Results) != 1 {
					return true
				}
				ident, ok := ret.Results[0].(*ast.Ident)
				guardReturnsErr = ok && ident.Name == "err"
				return false
			})
			if !guardReturnsErr {
				t.Fatal("legacy identity guard must return before hook mutations")
			}
			for _, name := range tc.writes {
				if callNamed(body.List[0], name) || !callNamed(body, name) {
					t.Errorf("legacy %s not after the gate", name)
				}
			}
		})
	}
}
