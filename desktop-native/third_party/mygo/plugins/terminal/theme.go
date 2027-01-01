package terminal

import (
	"github.com/egoist/mygo/plugins/terminal/internal/vt"
	"github.com/egoist/mygo/ui"
)

// Theme is the colors of a terminal, which programs may change (OSC 4,
// 10, 11, 12) until the terminal resets. GhosttyTheme reads local Ghostty
// files and the four bundled Tori palettes.
type Theme struct {
	Foreground, Background ui.Color
	// Cursor colors the cursor: the foreground when zero. CursorText
	// colors the text under a block cursor: the background when zero.
	Cursor, CursorText ui.Color
	// Selection highlights the selected text: the foreground, a third
	// opaque, when zero. SelectionText colors the selected text: its own
	// colors when zero.
	Selection, SelectionText ui.Color
	// Search highlights the matches of a search (Terminal.Search) and
	// SearchText colors their text, as Ghostty's search-background and
	// search-foreground; SearchSelected and SearchSelectedText the selected
	// match, as search-selected-background and search-selected-foreground.
	// Ghostty's colors when zero: a light amber and a light orange, under
	// black text.
	Search, SearchText, SearchSelected, SearchSelectedText ui.Color
	// Palette holds the 16 colors of programs: black, red, green, yellow,
	// blue, magenta, cyan and white, then their bright kinds.
	Palette [16]ui.Color
}

// The local generator fixes this array's order as Tori Harbor, Tori Orbit,
// Tori Daybreak, Tori Glacier. The catalog test asserts these stock indices
// against the named generated records. Read the bundled data directly:
// GhosttyTheme would also check user directories, which is not appropriate
// for a stock default or a partial theme's missing colors.
const (
	toriStockDarkIndex  = 0 // Tori Harbor
	toriStockLightIndex = 2 // Tori Daybreak
)

// DarkTheme returns a fresh dark-window theme: the host window's background
// and text, with the original Tori Harbor bundled ANSI palette.
func DarkTheme() *Theme {
	ut := ui.DarkTheme()
	return &Theme{
		Foreground: ut.Text, Background: ut.Background,
		Palette: ghosttyThemes[toriStockDarkIndex].theme().Palette,
	}
}

// LightTheme returns a fresh light-window theme: the host window's background
// and text, with the original Tori Daybreak bundled ANSI palette.
func LightTheme() *Theme {
	ut := ui.LightTheme()
	return &Theme{
		Foreground: ut.Text, Background: ut.Background,
		Palette: ghosttyThemes[toriStockLightIndex].theme().Palette,
	}
}

var themes = [2]*Theme{LightTheme(), DarkTheme()}

func defaultTheme(dark bool) *Theme {
	if dark {
		return themes[1]
	}
	return themes[0]
}

// dark reports whether the theme's background is dark.
func (th *Theme) dark() bool {
	b := th.Background
	return 299*int(b.R)+587*int(b.G)+114*int(b.B) < 128*1000
}

// palette returns the 256 colors of the theme: its 16, the 6×6×6 cube and
// the 24 grays of xterm.
func (th *Theme) palette() *[256]vt.RGB {
	var p [256]vt.RGB
	for i, c := range th.Palette {
		p[i] = rgb(c)
	}
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	for i := range 216 {
		p[16+i] = vt.RGB{R: levels[i/36], G: levels[i/6%6], B: levels[i%6]}
	}
	for i := range 24 {
		v := uint8(8 + 10*i)
		p[232+i] = vt.RGB{R: v, G: v, B: v}
	}
	return &p
}

// apply makes the theme the terminal's defaults.
func (th *Theme) apply(t *vt.Terminal) {
	var cursor *vt.RGB
	if th.Cursor.A > 0 {
		c := rgb(th.Cursor)
		cursor = &c
	}
	t.SetColors(rgb(th.Foreground), rgb(th.Background), cursor, th.palette())
}

func rgb(c ui.Color) vt.RGB { return vt.RGB{R: c.R, G: c.G, B: c.B} }

func color(c vt.RGB) ui.Color { return ui.RGB(c.R, c.G, c.B) }
