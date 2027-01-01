package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func toriRootTemp(t *testing.T) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestToriPreviewDataRootExactConfigAndNoOverrideDrift(t *testing.T) {
	base := filepath.Join(toriRootTemp(t), "config")
	get := func() (string, error) { return base, nil }
	want := filepath.Join(base, "Tori")
	for _, tc := range []struct {
		name      string
		overrides []string
		ok        bool
	}{
		{"default", nil, true},
		{"identical supplied paths", []string{want, want, want, want}, true},
		{"arbitrary sibling", []string{filepath.Join(base, "other")}, false},
		{"legacy Alma sibling", []string{filepath.Join(base, "Alma")}, false},
		{"lowercase alias", []string{filepath.Join(base, "tori")}, false},
		{"relative", []string{"Tori"}, false},
		{"trailing separator", []string{want + string(filepath.Separator)}, false},
		{"dot alias", []string{base + string(filepath.Separator) + "." + string(filepath.Separator) + "Tori"}, false},
		{"parent alias", []string{want + string(filepath.Separator) + ".." + string(filepath.Separator) + "Tori"}, false},
		{"all overrides independently checked", []string{filepath.Join(base, "Alma"), want, want, want}, false},
		{"inherited ALMA_DATA_DIR", []string{want, want, filepath.Join(base, "alma"), want}, false},
		{"inherited ALMA_USER_DATA_DIR", []string{want, want, want, filepath.Join(base, "alma")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := toriPreviewResolveDataRoot(get, tc.overrides...)
			if tc.ok {
				if err != nil || got != want {
					t.Fatalf("got %q err=%v want %q", got, err, want)
				}
				fi, err := os.Lstat(want)
				if err != nil || !fi.IsDir() {
					t.Fatalf("validated root was not provisioned as directory: %v", err)
				}
				if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
					t.Fatalf("mode %v want 0700", fi.Mode())
				}
			} else if err == nil || got != "" {
				t.Fatalf("unsafe override admitted: got %q err=%v", got, err)
			}
		})
	}
}

func TestToriPreviewDataRootRejectsUnsafeConfigBeforeCreating(t *testing.T) {
	parent := toriRootTemp(t)
	for _, tc := range []struct{ name, base string }{
		{"relative", "relative"},
		{"dot", parent + string(filepath.Separator) + "." + string(filepath.Separator) + "cfg"},
		{"traversal", parent + string(filepath.Separator) + "side" + string(filepath.Separator) + ".." + string(filepath.Separator) + "cfg"},
		{"legacy", filepath.Join(parent, "AlMa")},
		{"legacy hidden", filepath.Join(parent, ".ALMA", "child")},
		{"legacy native", filepath.Join(parent, "alma-native")},
		{"legacy app identity", filepath.Join(parent, "com.yetone.alma")},
		{"control character", parent + string(filepath.Separator) + "bad\tname"},
		{"DEL", parent + string(filepath.Separator) + "bad\x7fname"},
		{"empty", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := toriPreviewResolveDataRoot(func() (string, error) { return tc.base, nil })
			if got != "" || err == nil {
				t.Fatalf("unsafe config admitted: %q err=%v", got, err)
			}
		})
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
		t.Fatalf("validation wrote fixtures on rejection: %v err=%v", entries, err)
	}
	if got, err := toriPreviewResolveDataRoot(func() (string, error) { return "", errors.New("no config") }); got != "" || err == nil {
		t.Fatal("config lookup failure must not choose a fallback")
	}
	base := filepath.Join(parent, "never-created")
	if _, err := toriPreviewResolveDataRoot(func() (string, error) { return base, nil }, filepath.Join(parent, "unrelated")); err == nil {
		t.Fatal("mismatched override should fail")
	}
	if _, err := os.Lstat(base); !os.IsNotExist(err) {
		t.Fatalf("rejected override created a path: %v", err)
	}
}

func TestToriPreviewDataRootRejectsNonDirectoryAndLinks(t *testing.T) {
	parent := toriRootTemp(t)
	real := filepath.Join(parent, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "sentinel"), []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(parent, "file")
	if err := os.WriteFile(file, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{file, filepath.Join(file, "child")} {
		if got, err := toriPreviewResolveDataRoot(func() (string, error) { return base, nil }); got != "" || err == nil {
			t.Fatalf("file as directory permitted %q %v", got, err)
		}
	}
	leafBase := filepath.Join(parent, "leaf-file")
	if err := os.Mkdir(leafBase, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leafBase, "Tori"), []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := toriPreviewResolveDataRoot(func() (string, error) { return leafBase, nil }); got != "" || err == nil {
		t.Fatalf("file leaf permitted %q %v", got, err)
	}
	link := filepath.Join(parent, "alias")
	if err := os.Symlink(real, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink privilege unavailable: %v", err)
		}
		t.Fatal(err)
	}
	for _, base := range []string{link, filepath.Join(link, "missing")} {
		if got, err := toriPreviewResolveDataRoot(func() (string, error) { return base, nil }); got != "" || err == nil {
			t.Fatalf("ancestor alias permitted %q %v", got, err)
		}
	}
	linkedLeafBase := filepath.Join(parent, "linked-leaf")
	if err := os.Mkdir(linkedLeafBase, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(linkedLeafBase, "Tori")); err != nil {
		t.Fatal(err)
	}
	if got, err := toriPreviewResolveDataRoot(func() (string, error) { return linkedLeafBase, nil }); got != "" || err == nil {
		t.Fatalf("leaf alias permitted %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(real, "sentinel")); err != nil || string(got) != "untouched" {
		t.Fatalf("target modified: %q %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(real, "Tori")); !os.IsNotExist(err) {
		t.Fatalf("target tree modified: %v", err)
	}
}

func TestToriPreviewDataRootRequiresPrivateExistingLeaf(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX ownership/mode contract")
	}
	base := toriRootTemp(t)
	want := filepath.Join(base, "Tori")
	if err := os.Mkdir(want, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0o755, 0o770, 0o777, 0o500} {
		if err := os.Chmod(want, mode); err != nil {
			t.Fatal(err)
		}
		if got, err := toriPreviewResolveDataRoot(func() (string, error) { return base, nil }); got != "" || err == nil {
			t.Fatalf("unsafe mode %o admitted: %q %v", mode, got, err)
		}
		if fi, err := os.Stat(want); err != nil || fi.Mode().Perm() != mode {
			t.Fatalf("validation changed user data mode: %v", err)
		}
	}
	if err := os.Chmod(want, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := toriPreviewResolveDataRoot(func() (string, error) { return base, nil }); got != want || err != nil {
		t.Fatalf("private root denied: %q %v", got, err)
	}
}

func TestToriPreviewDataRootSetsEveryConsumer(t *testing.T) {
	base := toriRootTemp(t)
	path := filepath.Join(base, "Tori")
	legacy := filepath.Join(base, "alma")
	env := []string{"tori_data_dir=" + path, "Alma_User_Data_Dir=" + legacy, "ALMA_DATA_DIR=" + path, "OTHER=keep"}
	values := toriPreviewDataRootEnvValues(env)
	if len(values) != 3 || values[0] != path || values[1] != legacy || values[2] != path {
		t.Fatalf("casefold scan omitted an override: %v", values)
	}
	if got, err := toriPreviewResolveDataRoot(func() (string, error) { return base, nil }, values...); got != "" || err == nil {
		t.Fatalf("mixed-case legacy env was admitted: %q %v", got, err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("rejection nevertheless created root: %v", err)
	}

	got := map[string]string{}
	removed := map[string]bool{}
	unset := func(k string) error { removed[k] = true; return nil }
	set := func(k, v string) error { got[k] = v; return nil }
	if !toriPreviewSetDataRoot(path, env, unset, set) {
		t.Fatal("failed to publish valid root")
	}
	for _, key := range []string{"TORI_DATA_DIR", "ALMA_DATA_DIR", "ALMA_USER_DATA_DIR"} {
		if got[key] != path {
			t.Fatalf("%s = %q", key, got[key])
		}
	}
	for _, key := range []string{"tori_data_dir", "Alma_User_Data_Dir", "ALMA_DATA_DIR"} {
		if !removed[key] {
			t.Fatalf("alias not removed: %s", key)
		}
	}
	if len(got) != 3 || len(removed) != 3 || removed["OTHER"] {
		t.Fatalf("unexpected environment edits: %v %v", got, removed)
	}
	if toriPreviewSetDataRoot(path, env, func(string) error { return errors.New("unset denied") }, set) {
		t.Fatal("unset failure reported success")
	}
	if toriPreviewSetDataRoot(path, nil, unset, func(k, v string) error {
		if strings.HasPrefix(k, "ALMA_") {
			return errors.New("set refused")
		}
		return nil
	}) {
		t.Fatal("partial update reported success")
	}
}

func TestToriPreviewInformationalOutput(t *testing.T) {
	for _, tc := range []struct{ command, version, want string }{
		{"version", "  tori-test  ", "tori-test"},
		{"version", "", "dev"},
		{"build-version", "  ", "dev"},
		{"build-version", "tori-test", "tori-test"},
	} {
		if got, ok := toriPreviewInformationalOutput(tc.command, tc.version); !ok || got != tc.want {
			t.Fatalf("%+v returned %q %v", tc, got, ok)
		}
	}
	if got, ok := toriPreviewInformationalOutput("help", ""); !ok || !strings.Contains(got, "EXACT_TORI_CONFIG_DIRECTORY") || !strings.Contains(got, "disabled") {
		t.Fatalf("unexpected help: %q %v", got, ok)
	}
	for _, command := range []string{"serve", "daemon", "pair", "unknown"} {
		if got, ok := toriPreviewInformationalOutput(command, "version"); ok || got != "" {
			t.Fatalf("unexpected informational handling %s: %q %v", command, got, ok)
		}
	}
}
