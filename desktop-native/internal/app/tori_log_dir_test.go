package app

import (
	"path/filepath"
	"testing"
)

func TestToriLogDataDirNoLegacyFallback(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		preview               bool
		legacy, current, want string
	}{
		{"preview ignores old override", true, "/legacy/alma", "/isolated/Tori", "/isolated/Tori"},
		{"preview empty fails closed", true, "/legacy/alma", "", ""},
		{"ordinary explicit retained", false, "/explicit/test", "/isolated/Tori", "/explicit/test"},
		{"ordinary defaults Tori", false, "", "/isolated/Tori", "/isolated/Tori"},
		{"ordinary no path", false, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var called bool
			got := toriLogDataDir(tc.preview, func(key string) string {
				called = true
				if key != "ALMA_DATA_DIR" {
					t.Fatalf("unexpected key: %s", key)
				}
				return tc.legacy
			}, func() string { return tc.current })
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if tc.preview && called {
				t.Fatal("preview consulted legacy override")
			}
		})
	}
}
func TestToriZoomPathRequiresDataDir(t *testing.T) {
	if got := toriZoomPath(""); got != "" {
		t.Fatalf("empty directory produced relative path %q", got)
	}
	dir := t.TempDir()
	if got := toriZoomPath(dir); got != filepath.Join(dir, "native-zoom") {
		t.Fatalf("got %q", got)
	}
}
