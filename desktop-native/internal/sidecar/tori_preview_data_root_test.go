package sidecar

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// Every test uses a synthetic home/config location and inert resolver. Never
// open a real user's config directory, spawn a process, or print env contents.
func toriRootFixture(t *testing.T) (base, root string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "config"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	t.Setenv("TORI_SERVER_CMD", "")
	t.Setenv("ELECTRON_RUN_AS_NODE", "")
	for _, key := range []string{"TORI_DATA_DIR", "ALMA_DATA_DIR", "ALMA_USER_DATA_DIR"} {
		t.Setenv(strings.ToLower(key), "")
		t.Setenv(key, "")
	}
	base, err = os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	return base, filepath.Join(base, "Tori")
}

func toriRootInertResolver(t *testing.T) *bool {
	t.Helper()
	called := new(bool)
	saved := resolveLaunch
	t.Cleanup(func() { resolveLaunch = saved })
	resolveLaunch = func() (*Launch, error) {
		*called = true
		return nil, errors.New("synthetic resolver reached; no process started")
	}
	return called
}

func TestToriPreviewRootRefusesConflictingOverrides(t *testing.T) {
	for _, key := range []string{"TORI_DATA_DIR", "ALMA_DATA_DIR", "ALMA_USER_DATA_DIR", "tori_data_dir", "Alma_User_Data_Dir"} {
		t.Run(key, func(t *testing.T) {
			base, root := toriRootFixture(t)
			legacy := filepath.Join(base, "Alma")
			t.Setenv(key, legacy)
			called := toriRootInertResolver(t)
			server, err := StartWith(context.Background(), Options{Port: -1})
			if *called || server != nil || err == nil || strings.Contains(err.Error(), legacy) {
				t.Fatalf("conflicting inherited path was not rejected before resolution; resolver=%t", *called)
			}
			if _, err := os.Lstat(root); !os.IsNotExist(err) {
				t.Fatal("refused launch created the Tori root")
			}
			if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
				t.Fatal("refused launch touched the synthetic legacy root")
			}
		})
	}
	t.Run("options", func(t *testing.T) {
		base, _ := toriRootFixture(t)
		called := toriRootInertResolver(t)
		path := filepath.Join(base, "different")
		server, err := StartWith(context.Background(), Options{Port: -1, DataDir: path})
		if *called || server != nil || err == nil || strings.Contains(err.Error(), path) {
			t.Fatal("explicit sidecar path was not rejected before resolution")
		}
	})
}

func TestToriPreviewRootRefusesUnsafeFilesystem(t *testing.T) {
	for _, kind := range []string{"leaf-link", "parent-link", "leaf-file", "legacy-component", "unclean-config", "public-leaf"} {
		t.Run(kind, func(t *testing.T) {
			base, root := toriRootFixture(t)
			switch kind {
			case "leaf-link":
				target := filepath.Join(base, "Alma")
				if err := os.Mkdir(target, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, root); err != nil {
					t.Fatal(err)
				}
			case "parent-link":
				target := filepath.Join(filepath.Dir(base), "Alma")
				if err := os.Mkdir(target, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(base); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, base); err != nil {
					t.Fatal(err)
				}
			case "leaf-file":
				if err := os.WriteFile(root, []byte("fixture"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "legacy-component", "unclean-config":
				if runtime.GOOS == "darwin" {
					target := filepath.Join(filepath.Dir(base), "aLmA")
					if kind == "unclean-config" {
						target += string(filepath.Separator) + ".."
					}
					t.Setenv("HOME", target)
				} else {
					target := filepath.Join(base, "aLmA")
					if kind == "unclean-config" {
						target += string(filepath.Separator) + ".."
					}
					t.Setenv("XDG_CONFIG_HOME", target)
					t.Setenv("APPDATA", target)
				}
			case "public-leaf":
				if runtime.GOOS == "windows" {
					t.Skip("POSIX mode only")
				}
				if err := os.Mkdir(root, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			called := toriRootInertResolver(t)
			server, err := StartWith(context.Background(), Options{Port: -1})
			if *called || server != nil || err == nil {
				t.Fatalf("unsafe root was not rejected before resolving a runtime; resolver=%t", *called)
			}
		})
	}
}

func TestToriPreviewRootAcceptsOnlyExpectedRoot(t *testing.T) {
	for _, kind := range []string{"missing", "private-existing"} {
		t.Run(kind, func(t *testing.T) {
			_, root := toriRootFixture(t)
			if kind == "private-existing" {
				if err := os.Mkdir(root, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for _, key := range []string{"TORI_DATA_DIR", "ALMA_DATA_DIR", "ALMA_USER_DATA_DIR"} {
				t.Setenv(key, root)
			}
			called := toriRootInertResolver(t)
			server, err := StartWith(context.Background(), Options{Port: -1, DataDir: root})
			if !*called || server != nil || err == nil || err.Error() != "synthetic resolver reached; no process started" {
				t.Fatal("expected root did not reach the inert resolver")
			}
		})
	}
}

func TestToriPreviewRootChildEnvPinsDataPaths(t *testing.T) {
	base, root := toriRootFixture(t)
	alien := filepath.Join(base, "Alma")
	// Raw conflicting options and launch env must never supersede a root
	// already validated by the source-preview launch path.
	launch := &Launch{Env: []string{
		"ALMA_DATA_DIR=" + alien, "tori_data_dir=" + alien,
		"ALMA_USER_DATA_DIR=" + alien, "XDG_CONFIG_HOME=" + alien,
		"HOME=" + alien, "USERPROFILE=" + alien, "APPDATA=" + alien,
	}}
	opts := Options{DataDir: root, Env: []string{
		"alma_data_dir=" + alien, "TORI_DATA_DIR=" + alien,
		"alma_user_data_dir=" + alien, "xdg_config_home=" + alien,
		"home=" + alien, "userprofile=" + alien, "appdata=" + alien,
	}}
	cmd := command(launch, 23001, opts)
	got := map[string][]string{}
	for _, entry := range cmd.Env {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			key := strings.ToUpper(k)
			got[key] = append(got[key], v)
		}
	}
	for _, key := range []string{"TORI_DATA_DIR", "ALMA_DATA_DIR", "ALMA_USER_DATA_DIR"} {
		if !reflect.DeepEqual(got[key], []string{root}) {
			t.Errorf("%s was not pinned exactly once", key)
		}
	}
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		if !reflect.DeepEqual(got[key], []string{os.Getenv(key)}) {
			t.Errorf("%s accepted launch/option overrides", key)
		}
	}
}

func TestToriPreviewRootSpawnRechecksAfterAliasChange(t *testing.T) {
	base, root := toriRootFixture(t)
	legacy := filepath.Join(base, "Alma")
	if err := os.Mkdir(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(legacy, root); err != nil {
		t.Fatal(err)
	}
	// Even a direct restart call must refuse before command construction.
	// Empty executable is inert on the old code too.
	s := &Server{Port: -1, Owned: true}
	_, err := s.fa6Spawn(&Launch{Source: "synthetic empty command"}, Options{DataDir: root})
	if err == nil || strings.Contains(err.Error(), "start alma-server") {
		t.Fatalf("unsafe sidecar spawn reached command execution")
	}
}

func TestToriPreviewRootNativeGuardBeforeSetup(t *testing.T) {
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
		t.Fatal("main declaration missing")
	}
	guard, failExit := token.NoPos, token.NoPos
	var firstSetup token.Pos
	ast.Inspect(mainFn.Body, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fun, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch fun.Sel.Name {
		case "PreparePreviewDataDir":
			guard = c.Pos()
		case "KeepInheritedFDs", "Fa6Logs", "RequestSingleInstanceLock", "LcInstall", "StartWith", "Z1RunAsNode":
			if firstSetup == token.NoPos || c.Pos() < firstSetup {
				firstSetup = c.Pos()
			}
		case "Exit":
			if guard != token.NoPos && failExit == token.NoPos && guard < c.Pos() {
				failExit = c.Pos()
			}
		}
		return true
	})
	if guard == token.NoPos || failExit == token.NoPos || firstSetup == token.NoPos || !(guard < failExit && failExit < firstSetup) {
		t.Fatal("native main lacks fail-closed data-root gate before startup")
	}
}

func TestToriPreviewRootPreparePinsPrivateFirstUse(t *testing.T) {
	base, root := toriRootFixture(t)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	previous := previewPreparedDir.Load()
	t.Cleanup(func() { previewPreparedDir.Store(previous) })
	// Missing config base simulates first use. Existing private home remains.
	if err := os.Remove(base); err != nil {
		t.Fatal(err)
	}
	if err := PreparePreviewDataDir(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(root)
	if err != nil || !st.IsDir() || !previewPrivateRoot(st) {
		t.Fatal("first use did not establish the expected private Tori directory")
	}
	for _, key := range previewRootKeys {
		if got := os.Getenv(key); got != root {
			t.Errorf("%s not pinned", key)
		}
	}
	items, err := os.ReadDir(root)
	if err != nil || len(items) != 0 {
		t.Fatal("preparing the root unexpectedly wrote child data")
	}
	// Getters must keep the launch path, not an alternate fallback from
	// later env changes (separate runtime authorization not implied).
	t.Setenv("TORI_DATA_DIR", filepath.Join(base, "Alma"))
	if DataDir() != root || Gd1DataDir() != root {
		t.Fatal("prepared path was replaced by a later legacy override")
	}
}

func TestToriPreviewRootPrepareRefusesAliasedLogTargets(t *testing.T) {
	for _, name := range []string{"logs", "main-crash.log", "main-crash.log.9", "lifecycle.log", "logs/native.log", "logs/native.log.1", "logs/native.log.9", "hardlinked-crash", "directory-log"} {
		t.Run(name, func(t *testing.T) {
			base, root := toriRootFixture(t)
			old := previewPreparedDir.Load()
			t.Cleanup(func() { previewPreparedDir.Store(old) })
			if err := os.Mkdir(root, 0o700); err != nil {
				t.Fatal(err)
			}
			legacy := filepath.Join(base, "Alma")
			if err := os.Mkdir(legacy, 0o700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(legacy, "fixture")
			var fixture []byte
			if name == "logs" {
				if err := os.Symlink(legacy, filepath.Join(root, name)); err != nil {
					t.Fatal(err)
				}
			} else {
				fixture = []byte("legacy fixture untouched")
				if err := os.WriteFile(target, fixture, 0o600); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				switch name {
				case "directory-log":
					if err := os.Mkdir(filepath.Join(root, "main-crash.log"), 0o700); err != nil {
						t.Fatal(err)
					}
				case "hardlinked-crash":
					if runtime.GOOS == "windows" {
						t.Skip("Windows link count is not verified by this preview check")
					}
					if err := os.Link(target, filepath.Join(root, "main-crash.log")); err != nil {
						t.Fatal(err)
					}
				default:
					if err := os.Symlink(target, path); err != nil {
						t.Fatal(err)
					}
				}
			}
			err := PreparePreviewDataDir()
			if err == nil || strings.Contains(err.Error(), target) || previewPreparedDir.Load() != old {
				t.Fatal("native root preparation did not reject an aliased log target")
			}
			for _, key := range previewRootKeys {
				if os.Getenv(key) != "" {
					t.Error("refused native startup published a data root")
				}
			}
			if fixture != nil {
				actual, err := os.ReadFile(target)
				if err != nil || !reflect.DeepEqual(actual, fixture) {
					t.Fatal("legacy log fixture changed")
				}
			}
		})
	}
}

func TestToriPreviewRootPrepareAllowsOrdinaryLogTargets(t *testing.T) {
	_, root := toriRootFixture(t)
	previous := previewPreparedDir.Load()
	t.Cleanup(func() { previewPreparedDir.Store(previous) })
	if err := os.MkdirAll(filepath.Join(root, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main-crash.log", "main-crash.log.1", "lifecycle.log", "logs/native.log", "logs/native.log.9"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := PreparePreviewDataDir(); err != nil {
		t.Fatal("existing ordinary log targets rejected")
	}
	for _, name := range []string{"main-crash.log", "main-crash.log.1", "lifecycle.log", "logs/native.log", "logs/native.log.9"} {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || string(got) != "fixture" {
			t.Fatal("preparation altered an existing log")
		}
	}
}

func TestToriPreviewRootRejectsLegacyComponentVariants(t *testing.T) {
	for _, segment := range []string{"ALMA", ".Alma", "Alma-Native", "com.yetone.alma"} {
		t.Run(segment, func(t *testing.T) {
			base, _ := toriRootFixture(t)
			target := filepath.Join(base, segment)
			if runtime.GOOS == "darwin" {
				t.Setenv("HOME", target)
			} else {
				t.Setenv("XDG_CONFIG_HOME", target)
				t.Setenv("APPDATA", target)
			}
			if _, err := expectedPreviewDataDir(); err == nil {
				t.Fatal("legacy component accepted")
			}
		})
	}
}

func TestToriPreviewRootNoPIDFileFallback(t *testing.T) {
	_, _ = toriRootFixture(t)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if p := fa6PidFile(23171); p != "" {
		t.Fatal("preview inherited an old PID-file lifecycle")
	}
}

func TestToriPreviewRootRejectsAmbiguousLexicalPaths(t *testing.T) {
	segments := []string{"with\tTab", "with\nNewline", "with\rReturn", "with\x01Control", "with\x7fDEL"}
	if runtime.GOOS == "windows" {
		segments = append(segments, "short~1", "trail.", "trail ", "aux", "CON.txt", "name:stream", "a*b")
	} else {
		segments = append(segments, "with\\Backslash")
	}
	for i, segment := range segments {
		t.Run(string(rune('A'+i)), func(t *testing.T) {
			base, _ := toriRootFixture(t)
			target := filepath.Join(base, segment)
			if runtime.GOOS == "darwin" {
				t.Setenv("HOME", target)
			} else {
				t.Setenv("XDG_CONFIG_HOME", target)
				t.Setenv("APPDATA", target)
			}
			if _, err := expectedPreviewDataDir(); err == nil {
				t.Fatal("ambiguous path admitted")
			}
		})
	}
}

func TestToriPreviewRootGetterRefusesUnsafeUnpreparedRoot(t *testing.T) {
	base, root := toriRootFixture(t)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	old := previewPreparedDir.Load()
	previewPreparedDir.Store(nil)
	t.Cleanup(func() { previewPreparedDir.Store(old) })
	legacy := filepath.Join(base, "Alma")
	if err := os.Mkdir(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(legacy, root); err != nil {
		t.Fatal(err)
	}
	if DataDir() != "" || Gd1DataDir() != "" {
		t.Fatal("unprepared data getter exposed an aliased root")
	}
}
