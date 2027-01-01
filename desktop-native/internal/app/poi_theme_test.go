package app

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// The original native studio/grid schemes retain the square frame behavior
// with their own colors until a style is saved. The test names are kept.
func TestPOIThemes(t *testing.T) {
	defer func() { w3Cur = w3State{} }()
	listed := map[string]string{}
	for _, it := range tcThemeList {
		listed[it.name] = it.typ
	}
	if len(poiChromes) != 3 {
		t.Fatalf("got %d native studio/grid chromes, want 3", len(poiChromes))
	}
	for _, retired := range []string{"poi-light", "poi-machine", "poi-samaritan"} {
		if tcThemes[retired] != nil || poiChromes[retired] != nil || listed[retired] != "" {
			t.Fatalf("%s: retired scheme data or chrome remains selectable", retired)
		}
	}
	for name, typ := range map[string]string{"tori-studio-light": "light", "tori-studio-dark": "dark", "tori-grid-dark": "dark"} {
		if b := tcThemes[name]; b == nil || b.Type != typ || listed[name] != typ {
			t.Fatalf("%s: scheme %v, listed %q", name, b, listed[name])
		}
		if o := poiChromes[name]; o == nil || o.flat != (name == "tori-grid-dark") {
			t.Fatalf("%s: missing or wrong studio/grid shape", name)
		}
	}

	cases := []struct {
		name, mode string
		dark       bool
		primary    string
		sel        string
	}{
		{"tori-studio-light", "light", false, "#28586C", "#28586C"},
		{"tori-studio-dark", "dark", true, "#9FE2D4", "#9FE2D4"},
		{"tori-grid-dark", "dark", true, "#B7C8FF", "#B7C8FF"},
	}
	for _, tc := range cases {
		a, _ := liveApp()
		a.themeSetting = tc.mode
		a.settingsTree = map[string]any{"general": map[string]any{"theme": tc.mode},
			"themeConfig": map[string]any{"lightTheme": "tori-studio-light", "darkTheme": tc.name}}
		if tc.mode == "light" {
			a.settingsTree["themeConfig"].(map[string]any)["darkTheme"] = "tori-studio-dark"
		}
		s := a.tcStyleOf(tc.name)
		if s.chrome != "win98" || !s.square || !s.poi {
			t.Fatalf("%s: default style %+v", tc.name, s)
		}
		if a.retroName(tc.dark) != "win98" || !a.retroCustom(tc.dark) {
			t.Fatalf("%s: chrome %q", tc.name, a.retroName(tc.dark))
		}
		pal, th := a.tcPalette(tc.dark)
		if pal == nil || th == nil || pal.Primary != ui.Hex(tc.primary) || !th.SquareCorners {
			t.Fatalf("%s: palette %+v", tc.name, pal)
		}
		if th.Font == gwmTahoma {
			t.Fatalf("%s: Tahoma instead of the system font", tc.name)
		}

		tt := ui.NewTester(a.View, 1200, 800)
		for i := 0; i < 6; i++ {
			tt.Frame()
		}
		if w3Cur.poi != poiChromes[tc.name] || w3Cur.sk.menuHi != ui.Hex(tc.sel) || w3FieldBg() == w3Cur.t.highlight && tc.name != "tori-studio-light" {
			t.Fatalf("%s: chrome not the original preset's: %+v", tc.name, w3Cur.sk)
		}
		// The window's own buttons are at its top right on every OS: the
		// strip's tools end before them.
		if end := a.tbStripEnd(); end < gwmRetroControlsRoom {
			t.Fatalf("%s: the title strip ends %.0f from the edge, under the window buttons (%.0f)", tc.name, end, gwmRetroControlsRoom)
		}
		if out := os.Getenv("ALMA_E2E_SHOTS"); out != "" {
			if f, err := os.Create(filepath.Join(out, tc.name+".png")); err == nil {
				png.Encode(f, tt.Image())
				f.Close()
			}
		}

		// A saved style replaces the preset's own.
		a.settingsTree["themeConfig"].(map[string]any)["styles"] = map[string]any{tc.name: tcStyle{}.value()}
		if s := a.tcStyleOf(tc.name); s.chrome != "" || s.poi {
			t.Fatalf("%s: saved style ignored: %+v", tc.name, s)
		}
	}
}

// Under the studio preset the composer is the square field alone: no rounded form round
// it and no accent arc running round that form while a reply comes — it
// lit a stretch of the top or bottom and left the field's corners
// retained as an explicit style behavior.
func TestPOIComposerSquare(t *testing.T) {
	a, _ := liveApp()
	a.themeSetting = "dark"
	a.settingsTree = map[string]any{"general": map[string]any{"theme": "dark"},
		"themeConfig": map[string]any{"lightTheme": "tori-studio-light", "darkTheme": "tori-studio-dark"}}
	tt := ui.NewTester(a.View, 1200, 800)
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if w3Cur.poi == nil {
		t.Fatal("the studio chrome is not on")
	}
	poi := w3Cur
	defer func() { w3Cur = w3State{} }()
	p := theme.For(true)
	var form ui.Element
	gt := ui.NewTester(func(c *ui.Context) {
		w3Cur = poi
		ui.Column(c).Size(700, 200).Padding(40).Background(p.Background).Children(func() {
			form = ui.Column(c).Height(110).Radius(18.875).Border(1, p.Border).Background(p.Background)
			w3Composer(form)
			form.Background(p.Muted) // the hero's tint (fa7RetroHeroForm)
			glComposerEdge(c, form, p, 18.875, true)
		})
	}, 700, 200)
	gt.Advance(100 * time.Millisecond)
	before := glPNG(t, gt.Image())
	gt.Advance(time.Second)
	if !bytes.Equal(before, glPNG(t, gt.Image())) {
		t.Fatal("the accent arc runs round the studio composer")
	}
	im := gt.Image()
	if c := im.RGBAAt(41, 41); c != im.RGBAAt(60, 60) {
		t.Fatalf("the form's corner %v differs from inside it %v: a frame or a round corner", c, im.RGBAAt(60, 60))
	}
}

// A studio/grid button is flat and square inside one 1px line, and the accent
// fills it under the pointer: no beveled button surface.
func TestPOIButtonIsFlat(t *testing.T) {
	defer func() { w3Cur = w3State{} }()
	p := theme.For(true)
	for name, o := range poiChromes {
		cur := w3State{name: "win98", t: o.t, sk: o.skin(), poi: o}
		gt := ui.NewTester(func(c *ui.Context) {
			w3Cur = cur
			ui.Column(c).Size(80, 60).Padding(20).Background(p.Background).Children(func() {
				b := ui.ButtonBase(c.Key("b")).Size(40, 20).Radius(8)
				w3Button(b, btnOutline, b.Hovered(), b.Pressed(), p.Foreground)
			})
		}, 80, 60)
		at := func(x, y int) ui.Color {
			c := gt.Image().RGBAAt(x, y)
			return ui.RGB(c.R, c.G, c.B)
		}
		gt.Advance(100 * time.Millisecond)
		for _, e := range [][2]int{{20, 20}, {59, 20}, {20, 39}, {59, 39}, {40, 20}, {40, 39}, {20, 30}, {59, 30}} {
			if c := at(e[0], e[1]); c != o.t.frame {
				t.Fatalf("%s: the edge at %v is %v, not the line %v", name, e, c, o.t.frame)
			}
		}
		for _, e := range [][2]int{{21, 21}, {58, 38}, {40, 30}} {
			if c := at(e[0], e[1]); c != o.t.surface {
				t.Fatalf("%s: inside the line at %v is %v, not the face %v", name, e, c, o.t.surface)
			}
		}
		gt.Move(40, 30)
		gt.Advance(100 * time.Millisecond)
		if c := at(40, 30); c != o.sel {
			t.Fatalf("%s: under the pointer %v, not the accent %v", name, c, o.sel)
		}
	}
}
