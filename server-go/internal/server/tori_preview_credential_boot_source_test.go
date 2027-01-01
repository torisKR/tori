package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// These checks deliberately inspect the actual startup call sites rather
// than start a real listener, external bot, provider, MCP process, or email
// runner. A guard on an HTTP endpoint is not enough to protect startup.
func TestToriPreviewCredentialBootCallSites(t *testing.T) {
	cases := []struct {
		file, fn string
		calls    []string
	}{
		{"server.go", "Run", []string{
			"s.Webhooks.Start", "s.Caps.Prewarm", "GatewayLimits.Run",
			"s.TelegramBrain.Boot", "s.WeixinBrain.Boot", "s.Dingtalk.Boot",
			"s.Raft.Boot", "s.DiscordBrain.Boot", "s.FeishuBrain.Boot",
			"s.Plugins.Run",
		}},
		{"server.go", "New", []string{
			"s.Dingtalk.SettingsWritten", "s.DiscordBrain.SettingsWritten",
			"s.TelegramBrain.SettingsWritten", "s.FeishuBrain.SettingsWritten",
			"s.WeixinBrain.SettingsWritten", "s.Raft.SettingsWritten",
		}},
		{"lazy.go", "lazyBoot", []string{"s.MCP.Initialize"}},
		{"g23_bootneed.go", "lazyBootWork", []string{"s.Email.Sync", "s.registerComputerUse"}},
	}
	for _, tc := range cases {
		t.Run(tc.fn, func(t *testing.T) {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, tc.file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			var fn *ast.FuncDecl
			for _, d := range f.Decls {
				if d, ok := d.(*ast.FuncDecl); ok && d.Name.Name == tc.fn {
					fn = d
					break
				}
			}
			if fn == nil {
				t.Fatalf("missing %s", tc.fn)
			}
			seen := map[string]int{}
			var stack []ast.Node
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				stack = append(stack, n)
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := bootCallName(call.Fun)
				if name == "" {
					return true
				}
				for _, target := range tc.calls {
					if name != target {
						continue
					}
					seen[name]++
					guarded := false
					for _, p := range stack {
						if i, ok := p.(*ast.IfStmt); ok && i.Body.Pos() <= call.Pos() && call.End() <= i.Body.End() && bootRequiresNonPreview(i.Cond) {
							guarded = true
							break
						}
					}
					if !guarded {
						t.Errorf("%s calls %s outside mandatory non-preview guard", fset.Position(call.Pos()), name)
					}
				}
				return true
			})
			for _, name := range tc.calls {
				if seen[name] != 1 {
					t.Errorf("%s occurrences = %d, want exactly 1", name, seen[name])
				}
			}
		})
	}
}

// Parentheses and a conjunctive guard are accepted, but placing the
// policy in an OR expression or in the if statement's else is not.
func bootRequiresNonPreview(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return bootRequiresNonPreview(e.X)
	case *ast.BinaryExpr:
		return e.Op == token.LAND && (bootRequiresNonPreview(e.X) || bootRequiresNonPreview(e.Y))
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			if c, ok := e.X.(*ast.CallExpr); ok && len(c.Args) == 0 {
				return bootCallName(c.Fun) == "secrets.CredentialsDisabled"
			}
		}
	}
	return false
}

func bootCallName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.ParenExpr:
		return bootCallName(e.X)
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			return bootCallName(e.X)
		}
	case *ast.CompositeLit:
		if strings.HasSuffix(bootCallName(e.Type), ".GatewayLimits") {
			return "GatewayLimits"
		}
	case *ast.SelectorExpr:
		if left := bootCallName(e.X); left != "" {
			return left + "." + e.Sel.Name
		}
	}
	return ""
}

// The team member watcher is restarted by parkIdle as well as on an
// initial lazy launch. Require the helper itself to short circuit before
// touching the persisted membership or launching a host connection.
func TestToriPreviewCredentialBootTeamMemberHelperGuard(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "g47_teammember.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"teamMemberBootNeed", "teamMemberIdle"} {
		var fn *ast.FuncDecl
		for _, d := range f.Decls {
			if d, ok := d.(*ast.FuncDecl); ok && d.Name.Name == name {
				fn = d
				break
			}
		}
		if fn == nil || len(fn.Body.List) == 0 {
			t.Fatalf("missing %s body", name)
		}
		i, ok := fn.Body.List[0].(*ast.IfStmt)
		if !ok || !bootPreviewShortCircuit(i.Cond) || len(i.Body.List) != 1 {
			t.Errorf("%s does not return before the membership/database access", name)
			continue
		}
		if _, ok := i.Body.List[0].(*ast.ReturnStmt); !ok {
			t.Errorf("%s preview guard does not return", name)
		}
	}
}

func bootPreviewShortCircuit(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return bootPreviewShortCircuit(e.X)
	case *ast.BinaryExpr:
		// The preview test must come before a potentially unsafe other
		// operand; the leftmost OR term is evaluated first.
		return e.Op == token.LOR && bootPreviewShortCircuit(e.X)
	case *ast.CallExpr:
		return len(e.Args) == 0 && bootCallName(e.Fun) == "secrets.CredentialsDisabled"
	}
	return false
}
