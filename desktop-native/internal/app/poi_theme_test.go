package app

import (
	"bytes"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// These #41 originals remain native-only and use modern square styling.
// No preset may activate the held POI/retro renderer.
func TestToriStudioThemes(t *testing.T) {
	cases := []struct {
		name, mode, bg, primary string
		dark                    bool
	}{
		{"tori-studio-light", "light", "#F4F4E9", "#28586C", false},
		{"tori-studio-dark", "dark", "#192D2B", "#9FE2D4", true},
		{"tori-grid-dark", "dark", "#242D3D", "#B7C8FF", true},
	}
	listed := map[string]string{}
	for _, item := range tcThemeList {
		listed[item.name] = item.typ
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if row := tcThemes[tc.name]; row == nil || row.Type != tc.mode || listed[tc.name] != tc.mode {
				t.Fatalf("original preset missing from native picker")
			}
			cfg := map[string]any{tcSlot(tc.dark): tc.name,
				"styles": map[string]any{"tori-orbit": map[string]any{"square": false}}}
			a := &App{settingsTree: map[string]any{"themeConfig": cfg}}
			p, th := a.tcPalette(tc.dark)
			if p == nil || th == nil || p.Background != ui.Hex(tc.bg) || p.Primary != ui.Hex(tc.primary) || !th.SquareCorners || th.Radius != 0 {
				t.Fatalf("wrong Studio palette or modern square style")
			}
			if a.retroName(tc.dark) != "" || a.retroCustom(tc.dark) || a.palRetro(tc.dark) || w3On() || w3Cur.poi != nil || w3Cur.sk != nil {
				t.Fatal("held renderer activated")
			}
			if style := a.tcStyleOf(tc.name); style.font != "" || style.chrome != "" || !style.square || style.poi {
				t.Fatalf("not independent modern square defaults: %+v", style)
			}
			// Explicit saved style, including a false square setting, wins.
			explicit := map[string]any{"square": false, "font": "UserFont", "chrome": "win98"}
			cfg["styles"] = map[string]any{tc.name: explicit}
			p, th = a.tcPalette(tc.dark)
			if p == nil || th == nil || th.SquareCorners || th.Font != "UserFont" || a.retroName(tc.dark) != "" {
				t.Fatal("explicit modern style override ignored")
			}
			if explicit["chrome"] != "win98" || cfg[tcSlot(tc.dark)] != tc.name {
				t.Fatal("read-only style fallback rewrote settings")
			}
		})
	}
}

// New modern square geometry uses a flat, non-animated composer edge,
// retaining the #41 visual intention without any held retro frame.
func TestToriStudioComposerSquare(t *testing.T) {
	a := &App{settingsTree: map[string]any{"themeConfig": map[string]any{"darkTheme": "tori-studio-dark"}}}
	p, th := a.tcPalette(true)
	if p == nil || th == nil || !th.SquareCorners {
		t.Fatal("modern square preset missing")
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(th)
		ui.Column(c).Size(700, 200).Padding(40).Background(p.Background).Children(func() {
			form := ui.Column(c).Height(110).Radius(18.875).Border(1, p.Border).Background(p.Muted)
			glComposerEdge(c, form, p, 18.875, true)
		})
	}, 700, 200)
	tt.Advance(100 * time.Millisecond)
	before := studioPNG(t, tt.Image())
	tt.Advance(time.Second)
	if !bytes.Equal(before, studioPNG(t, tt.Image())) {
		t.Fatal("rounded animated arc remains on square composer")
	}
	im := tt.Image()
	if got, want := im.RGBAAt(42, 42), im.RGBAAt(60, 60); got != want {
		t.Fatalf("square composer interior is clipped: %v != %v", got, want)
	}
}

func studioPNG(t *testing.T, im *image.RGBA) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, im); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

// Verify the normal app button path (not w3Button), with a modern square
// theme. Its solid face reaches the corners and uses the original accent.
func TestToriStudioButtonIsFlat(t *testing.T) {
	for _, name := range []string{"tori-studio-light", "tori-studio-dark", "tori-grid-dark"} {
		t.Run(name, func(t *testing.T) {
			dark := name != "tori-studio-light"
			a := &App{settingsTree: map[string]any{"themeConfig": map[string]any{tcSlot(dark): name}}}
			p, th := a.tcPalette(dark)
			if p == nil || th == nil || !th.SquareCorners {
				t.Fatal("missing square preset")
			}
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(th)
				ui.Column(c).Size(80, 60).Padding(20).Background(p.Background).Children(func() {
					sButton(c.Key("b"), p, btnPrimary, "", false).Size(40, 20)
				})
			}, 80, 60)
			tt.Advance(400 * time.Millisecond)
			at := func(x, y int) ui.Color { v := tt.Image().RGBAAt(x, y); return ui.RGB(v.R, v.G, v.B) }
			for _, xy := range [][2]int{{21, 21}, {58, 21}, {21, 38}, {58, 38}, {40, 30}} {
				if got := at(xy[0], xy[1]); got != p.Primary {
					t.Fatalf("square solid face at %v: got %v want %v", xy, got, p.Primary)
				}
			}
			if w3On() {
				t.Fatal("legacy chrome active")
			}
		})
	}
}
