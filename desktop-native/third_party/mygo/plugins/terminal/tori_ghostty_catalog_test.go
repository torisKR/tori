// Tori's optional vendored catalog tests never start a terminal or load a library.
package terminal

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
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
	// The host background/text and zero optional roles stay as before;
	// only the stock ANSI table comes from the original generated catalog.
	for _, tc := range []struct {
		name, partialBG string
		index           int
		dark            bool
		fresh           func() *Theme
		host            *ui.Theme
	}{
		{"Tori Harbor", "#123456", toriStockDarkIndex, true, DarkTheme, ui.DarkTheme()},
		{"Tori Daybreak", "#F8F0E8", toriStockLightIndex, false, LightTheme, ui.LightTheme()},
	} {
		if ghosttyThemes[tc.index].name != tc.name {
			t.Fatalf("generated stock index %d is not %s", tc.index, tc.name)
		}
		bundled, err := GhosttyTheme(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		stock := tc.fresh()
		if stock.Foreground != tc.host.Text || stock.Background != tc.host.Background {
			t.Fatalf("%s: stock host background/text changed", tc.name)
		}
		if stock.Palette != bundled.Palette || defaultTheme(tc.dark).Palette != bundled.Palette {
			t.Fatalf("%s: stock or cached ANSI table differs from original bundled roles", tc.name)
		}
		for _, extra := range []ui.Color{stock.Cursor, stock.CursorText, stock.Selection, stock.SelectionText,
			stock.Search, stock.SearchText, stock.SearchSelected, stock.SearchSelectedText} {
			if extra != (ui.Color{}) {
				t.Fatalf("%s: optional stock color defaults changed", tc.name)
			}
		}
		for i, role := range stock.Palette {
			if role.A != 255 {
				t.Errorf("%s: ANSI role %d is not opaque", tc.name, i)
			}
			// Dark ANSI black intentionally tracks the near-black palette
			// surface; this is not a full 16-color accessibility guarantee.
			if !(tc.dark && i == 0) && toriStockContrast(role, stock.Background) < 4.5 {
				t.Errorf("%s: stock ANSI text role %d has insufficient selected contrast", tc.name, i)
			}
		}
		stock.Palette[1] = ui.Color{}
		if tc.fresh().Palette != bundled.Palette || defaultTheme(tc.dark).Palette != bundled.Palette {
			t.Fatalf("%s: modifying a returned stock theme changed another theme", tc.name)
		}
		partial, err := ParseGhosttyTheme([]byte("background = " + tc.partialBG +
			"\nforeground = #334455\npalette = 1=#A2B3C4\npalette = 15=#445566\n"))
		if err != nil {
			t.Fatal(err)
		}
		want := bundled.Palette
		want[1], want[15] = ui.Hex("#A2B3C4"), ui.Hex("#445566")
		if partial.Background != ui.Hex(tc.partialBG) || partial.Foreground != ui.Hex("#334455") ||
			partial.Palette != want {
			t.Fatalf("%s: partial explicit colors or missing-role fallback changed", tc.name)
		}
	}
	darkStock, lightStock := DarkTheme().Palette, LightTheme().Palette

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
	if err := os.WriteFile(filepath.Join(dir, "Tori Daybreak"), []byte(synthetic), 0o600); err != nil {
		t.Fatal(err)
	}
	if DarkTheme().Palette != darkStock || LightTheme().Palette != lightStock {
		t.Fatal("user file override altered stock defaults")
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

func toriStockContrast(a, b ui.Color) float64 {
	luminance := func(c ui.Color) float64 {
		lin := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*lin(c.R) + .7152*lin(c.G) + .0722*lin(c.B)
	}
	x, y := luminance(a), luminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}
