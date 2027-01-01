package app

import (
	"github.com/egoist/mygo/ui"
)

// wxLonghornSkin is a Longhorn theme's .win98-window-controls button
// (longhorn.css, longhorn-dark.css): a 3px-rounded vertical gradient tile
// with a 1px outline, a 1px inset top highlight, an inset glow on hover
// and a flat darker gradient while pressed; the glyphs take the theme's
// colour, the close included.
type wxLonghornSkin struct {
	stops      []ui.GradientStop // base: 180deg, 0 / 60% / 100%
	downFrom   ui.Color          // :active gradient
	downTo     ui.Color
	border     ui.Color
	topInset   ui.Color // inset 0 1px
	hoverGlow  ui.Color // inset 0 0 3px 2px
	glyphColor ui.Color
}

var wxLonghornSkins = map[string]wxLonghornSkin{}

// wxLonghornButton skins b for theme name and returns the glyph colour; ok
// is false for the other retro themes, which keep the Win98 bevel. While
// the window is blurred ([data-win98-blurred]) the tile takes
// filter: saturate(0.5) opacity(0.75); the glyph colour comes back
// already desaturated.
func wxLonghornButton(b ui.Element, name string, hovered, down, blurred bool) (glyph ui.Color, ok bool) {
	s, ok := wxLonghornSkins[name]
	if !ok {
		return ui.Color{}, false
	}
	// :hover and :active set filter: none.
	blurred = blurred && !hovered && !down
	sat := func(c ui.Color) ui.Color {
		if blurred {
			return wxSaturate(c, 0.5)
		}
		return c
	}
	b.ForceRadius(3).Border(1, sat(s.border)) // z6: rounds under SquareCorners
	if down {
		b.LinearGradient(ui.LinearGradient{From: sat(s.downFrom), To: sat(s.downTo), Angle: 180})
	} else {
		stops := s.stops
		if blurred {
			stops = make([]ui.GradientStop, len(s.stops))
			for i, st := range s.stops {
				stops[i] = ui.GradientStop{Color: sat(st.Color), At: st.At}
			}
		}
		b.LinearGradient(ui.LinearGradient{Angle: 180, Stops: stops})
		b.InsetShadow(0, 1, 0, 0, sat(s.topInset))
		if hovered {
			b.InsetShadow(0, 0, 3, 2, sat(s.hoverGlow))
		}
	}
	if blurred {
		b.Opacity(0.75)
	}
	return sat(s.glyphColor), true
}

// wxSaturate is CSS filter saturate(amount) on c (the Filter Effects
// matrix, in sRGB).
func wxSaturate(c ui.Color, s float32) ui.Color {
	r, g, b := float32(c.R), float32(c.G), float32(c.B)
	cl := func(v float32) uint8 { return uint8(min(255, max(0, v+0.5))) }
	nr := (0.213+0.787*s)*r + (0.715-0.715*s)*g + (0.072-0.072*s)*b
	ng := (0.213-0.213*s)*r + (0.715+0.285*s)*g + (0.072-0.072*s)*b
	nb := (0.213-0.213*s)*r + (0.715-0.715*s)*g + (0.072+0.928*s)*b
	return ui.RGBA(cl(nr), cl(ng), cl(nb), float32(c.A)/255)
}
