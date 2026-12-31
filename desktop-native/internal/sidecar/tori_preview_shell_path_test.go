//go:build !windows && !js

package sidecar

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// This executable fixture acts as SHELL only in the test. The shebang
// starts a non-login interpreter running the synthetic file, not the
// user's actual login shell or profile. All commands are builtins except
// an optional absolute sleep, which replaces the fixture process.
func toriFakePathShell(t *testing.T, block bool) string {
	t.Helper()
	dir := t.TempDir()
	shell, marker := filepath.Join(dir, "synthetic-shell"), filepath.Join(dir, "invocations")
	body := "#!/bin/sh\nprintf 'call\\n' >> \"$TORI_TEST_FA6_SENTINEL\"\n"
	if block {
		exe := "/bin/sleep"
		if _, err := os.Stat(exe); err != nil {
			t.Fatal("synthetic test needs /bin/sleep")
		}
		body += "exec /bin/sleep 30\n"
	} else {
		body += "printf '%s\\n' '_ALMA_SHELL_ENV_' 'PATH=/tori-synthetic/login' '_ALMA_SHELL_ENV_'\n"
	}
	if err := os.WriteFile(shell, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("SHELL", shell)
	t.Setenv("TORI_TEST_FA6_SENTINEL", marker)
	t.Setenv("ALMA_FA6_NO_FIXPATH", "")
	t.Setenv("PATH", "/tori-synthetic/base:/tori-synthetic/base")
	// The production fix-path once/job state is process-global. Tests are
	// serial and cannot leave a pending shell or change PATH for other tests.
	fa6DropPathJob()
	fa6PathOnce = sync.Once{}
	fa6TimedOut.Store(false)
	t.Cleanup(func() {
		fa6DropPathJob()
		fa6PathOnce = sync.Once{}
		fa6TimedOut.Store(false)
	})
	return marker
}

func toriPathShellCalls(t *testing.T, marker string) int {
	t.Helper()
	data, err := os.ReadFile(marker)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "call\n")
}

func toriWaitPathJob(t *testing.T, j *fa6PathJob) {
	t.Helper()
	select {
	case <-j.done:
	case <-time.After(5 * time.Second):
		j.cancel()
		t.Fatal("synthetic path job did not finish")
	}
}

func TestToriPreviewDirectPathSkipsShell(t *testing.T) {
	marker := toriFakePathShell(t, false)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if p, timedOut := fa6ShellPathCtx(context.Background(), 2*time.Second); p != "" || timedOut {
		t.Errorf("preview returned shell result %q, timed out=%v", p, timedOut)
	}
	if p := fa6ShellPath(2 * time.Second); p != "" || fa6TimedOut.Load() {
		t.Errorf("direct wrapper returned shell result %q or timeout", p)
	}
	// Even the private worker path cannot bypass the lower-level guard.
	j := fa6StartPathJob()
	defer j.cancel()
	toriWaitPathJob(t, j)
	if j.path != "" {
		t.Errorf("preview worker returned shell path %q", j.path)
	}
	if n := toriPathShellCalls(t, marker); n != 0 {
		t.Errorf("preview invoked synthetic shell %d times", n)
	}
}

func TestToriPreviewPrewarmSkipsJob(t *testing.T) {
	marker := toriFakePathShell(t, false)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	PrewarmPath()
	if j := fa6TakePathJob(); j != nil {
		j.cancel()
		toriWaitPathJob(t, j)
		t.Error("preview created a prewarm job")
	}
	if n := toriPathShellCalls(t, marker); n != 0 {
		t.Errorf("preview invoked synthetic shell %d times", n)
	}
}

func TestToriPreviewFixPathDoesNotChangePATHOrConsumeOnce(t *testing.T) {
	marker := toriFakePathShell(t, false)
	before := os.Getenv("PATH")
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	fa6FixPath()
	if after := os.Getenv("PATH"); after != before {
		t.Errorf("preview changed PATH from %q to %q", before, after)
	}
	if n := toriPathShellCalls(t, marker); n != 0 {
		t.Errorf("preview invoked synthetic shell %d times", n)
	}

	// Positive control: explicit ordinary mode still obtains the synthetic
	// login path once and merges it ahead of the existing PATH.
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	fa6FixPath()
	fa6FixPath()
	if got := os.Getenv("PATH"); got != "/tori-synthetic/login:/tori-synthetic/base" {
		t.Errorf("ordinary merge = %q", got)
	}
	if n := toriPathShellCalls(t, marker); n != 1 {
		t.Errorf("ordinary fix should invoke synthetic shell once; calls=%d", n)
	}
}

func TestToriPreviewPrewarmCancelsPendingOrdinaryJob(t *testing.T) {
	marker := toriFakePathShell(t, true)
	before := os.Getenv("PATH")
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	PrewarmPath()
	fa6JobMu.Lock()
	j := fa6Job
	fa6JobMu.Unlock()
	if j == nil {
		t.Fatal("ordinary mode did not prewarm")
	}
	defer func() {
		j.cancel()
		toriWaitPathJob(t, j)
	}()
	// Wait for the fake shell to have actually started before switching
	// mode. We cannot retroactively undo that ordinary-mode execution.
	deadline := time.Now().Add(2 * time.Second)
	for toriPathShellCalls(t, marker) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if toriPathShellCalls(t, marker) != 1 {
		t.Fatal("synthetic ordinary shell never started")
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	PrewarmPath()
	if pending := fa6TakePathJob(); pending != nil {
		pending.cancel() // safely stop old-version fixture even on red
		t.Error("preview retained obsolete ordinary prewarm job")
	}
	toriWaitPathJob(t, j)
	if j.path != "" || os.Getenv("PATH") != before || toriPathShellCalls(t, marker) != 1 {
		t.Error("obsolete ordinary job published state or preview started another shell")
	}
}

func TestToriPreviewFixDiscardsCompletedOrdinaryJob(t *testing.T) {
	marker := toriFakePathShell(t, false)
	before := os.Getenv("PATH")
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	PrewarmPath()
	fa6JobMu.Lock()
	j := fa6Job
	fa6JobMu.Unlock()
	if j == nil {
		t.Fatal("ordinary prewarm missing")
	}
	toriWaitPathJob(t, j)
	if j.path != "/tori-synthetic/login" {
		t.Fatalf("synthetic prewarm did not complete: %q", j.path)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	fa6FixPath()
	if fa6TakePathJob() != nil || os.Getenv("PATH") != before {
		t.Error("preview consumed or published completed ordinary prewarm")
	}
	if n := toriPathShellCalls(t, marker); n != 1 {
		t.Errorf("preview started a second shell; calls=%d", n)
	}
}

func TestToriPreviewFixRechecksModeAfterTakenJob(t *testing.T) {
	marker := toriFakePathShell(t, false)
	before := os.Getenv("PATH")
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	// Controlled in-memory result, so the wait/transition is deterministic
	// and no real shell or timing-based process termination is required.
	j := &fa6PathJob{done: make(chan struct{}), path: "/obsolete/shell/path", cancel: func() {}}
	fa6JobMu.Lock()
	fa6Job = j
	fa6JobMu.Unlock()
	finished := make(chan struct{})
	go func() {
		fa6FixPath()
		close(finished)
	}()
	release := sync.Once{}
	defer func() {
		release.Do(func() { close(j.done) })
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("synthetic fix-path worker did not finish")
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		fa6JobMu.Lock()
		taken := fa6Job == nil
		fa6JobMu.Unlock()
		if taken {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ordinary fix-path did not take pending result")
		}
		time.Sleep(time.Millisecond)
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	release.Do(func() { close(j.done) })
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("taken synthetic path job did not finish")
	}
	if os.Getenv("PATH") != before || toriPathShellCalls(t, marker) != 0 {
		t.Error("taken ordinary result changed preview PATH")
	}
}

func TestToriPreviewStartWithDropsPathBeforeLaunch(t *testing.T) {
	// Check the real entry point as source data, never call it. StartWith
	// always launches a Tori preview sidecar, even without the GUI marker.
	f, err := parser.ParseFile(token.NewFileSet(), "sidecar.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "StartWith" {
			continue
		}
		drop, resolve := token.NoPos, token.NoPos
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if ident, ok := call.Fun.(*ast.Ident); ok {
					switch ident.Name {
					case "fa6FixPath":
						t.Error("preview-only StartWith still invokes legacy shell path fix")
					case "fa6DropPathJob":
						drop = call.Pos()
					case "resolveLaunch":
						resolve = call.Pos()
					}
				}
			}
			return true
		})
		if drop == token.NoPos || resolve == token.NoPos || drop >= resolve {
			t.Error("preview-only StartWith must discard pending lookup before resolving its launch")
		}
		return
	}
	t.Fatal("StartWith declaration missing")
}

// Combined guard regression: even a direct StartWith refusal discards a
// previously queued synthetic PATH job. No shell, port probe or resolver runs.
func TestToriPreviewStartRejectsAndDiscardsPendingPath(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	t.Setenv("ELECTRON_RUN_AS_NODE", "")
	t.Setenv("TORI_SERVER_CMD", "synthetic override")
	fa6DropPathJob()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fa6JobMu.Lock()
	fa6Job = &fa6PathJob{done: make(chan struct{}), cancel: cancel}
	fa6JobMu.Unlock()
	defer fa6DropPathJob()
	s, err := StartWith(context.Background(), Options{Port: -1})
	if s != nil || err == nil || err.Error() != toriOverrideRefusal {
		t.Fatalf("unexpected preview start result: %v %v", s, err)
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("refused preview start left pending path work uncanceled")
	}
	if j := fa6TakePathJob(); j != nil {
		j.cancel()
		t.Fatal("refused preview start retained a path result")
	}
}

// Inspect actual native main ordering without compiling or launching the app.
func TestToriPreviewNativeLaunchGuardBeforeSetup(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "../../main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var mainFn *ast.FuncDecl
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "main" {
			mainFn = fn
			break
		}
	}
	if mainFn == nil {
		t.Fatal("native main missing")
	}
	call := func(n ast.Node, name string) bool {
		found := false
		ast.Inspect(n, func(node ast.Node) bool {
			if c, ok := node.(*ast.CallExpr); ok {
				switch fn := c.Fun.(type) {
				case *ast.SelectorExpr:
					found = found || fn.Sel.Name == name
				case *ast.Ident:
					found = found || fn.Name == name
				}
			}
			return !found
		})
		return found
	}
	gate, marker := -1, -1
	for i, stmt := range mainFn.Body.List {
		if call(stmt, "Setenv") {
			ast.Inspect(stmt, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok && len(c.Args) == 2 {
					a, aok := c.Args[0].(*ast.BasicLit)
					b, bok := c.Args[1].(*ast.BasicLit)
					if aok && bok && a.Value == `"TORI_SOURCE_PREVIEW"` && b.Value == `"1"` {
						marker = i
					}
				}
				return true
			})
		}
		if g, ok := stmt.(*ast.IfStmt); ok && g.Init != nil && call(g.Init, "PreviewLaunchEnvError") && call(g.Body, "Exit") {
			gate = i
		}
	}
	if marker < 0 || gate <= marker {
		t.Fatalf("marker=%d gate=%d", marker, gate)
	}
	for i, stmt := range mainFn.Body.List {
		for _, name := range []string{"DataDir", "LaunchMark", "KeepInheritedFDs", "Z1RunAsNode", "SlVDHelperMain", "SlVDProbeMain", "RequestSingleInstanceLock", "Fa6Logs", "LcInstall", "New", "PrewarmPath", "SafeStorageEnv", "StartWith"} {
			if i <= gate && call(stmt, name) {
				t.Errorf("%s before launch refusal", name)
			}
		}
	}
}
