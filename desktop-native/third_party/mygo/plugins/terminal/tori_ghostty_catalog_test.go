// Tori's optional vendored catalog tests never start a terminal or load a library.
package terminal

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestToriGhosttyCatalog(t *testing.T) {
	// The existing public API checks local Ghostty directories first. Pin
	// every relevant root to a fresh synthetic directory for this test.
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("LOCALAPPDATA", root)

	wantNames := []string{"Tori Daybreak", "Tori Glacier", "Tori Harbor", "Tori Orbit"}
	if got := GhosttyThemes(); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("bundled names = %v, want %v", got, wantNames)
	}
	for _, name := range wantNames {
		th, err := GhosttyTheme(name)
		if err != nil {
			t.Fatal(err)
		}
		if th.Cursor != th.Foreground || th.CursorText != th.Background ||
			th.Selection != th.Palette[4] || th.SelectionText != th.Background {
			t.Errorf("%s: incorrect original terminal role mapping", name)
		}
	}
	first, err := GhosttyTheme("tori harbor")
	if err != nil {
		t.Fatal(err)
	}
	if first.Background.R != 0x17 || first.Background.G != 0x24 || first.Background.B != 0x32 {
		t.Fatalf("unexpected original Harbor background: %v", first.Background)
	}
	first.Background.R = 0
	second, err := GhosttyTheme("Tori Harbor")
	if err != nil || second.Background.R != 0x17 {
		t.Fatalf("returned palettes must be independent: %v, %v", second, err)
	}
	if _, err := GhosttyTheme("Dracula"); err == nil {
		t.Fatal("removed external bundled name unexpectedly resolves")
	}

	dir := filepath.Join(root, "ghostty", "themes")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Tori Harbor")
	const synthetic = "background = #123456\nforeground = #F0E0D0\npalette = 1=#A2B3C4\n"
	if err := os.WriteFile(file, []byte(synthetic), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Tori Harbor", file} {
		th, err := GhosttyTheme(name)
		if err != nil {
			t.Fatal(err)
		}
		if th.Background.R != 0x12 || th.Foreground.R != 0xf0 || th.Palette[1].R != 0xa2 {
			t.Errorf("synthetic file precedence/parse failed for %q", name)
		}
	}
	if got := GhosttyThemes(); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("user override must not duplicate the embedded name: %v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "Local Test"), []byte(synthetic), 0o600); err != nil {
		t.Fatal(err)
	}
	wantWithLocal := append([]string{"Local Test"}, wantNames...)
	if got := GhosttyThemes(); !reflect.DeepEqual(got, wantWithLocal) {
		t.Fatalf("local file discovery = %v, want %v", got, wantWithLocal)
	}
}
