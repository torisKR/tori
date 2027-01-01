package app

// The former POI data tables are retired. The three native-only Tori
// studio/grid presets derive their colors from the local original palette
// data. They retain the existing square/flat control behavior and generic
// frame integration, not the former third-party palette or color overrides.
// The separate inherited retro renderer and its assets remain a release
// HOLD; this file does not establish redistribution rights for that code.

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// The historical internal name is retained for the chrome integration.
type poiChrome struct {
	t              gwmRetroTokens
	field          ui.Color
	band, bandBlur ui.Color
	bandFg         ui.Color
	sel, selFg     ui.Color
	ink            ui.Color
	flat           bool

	once sync.Once
	sk   w3Skin
}

// tcStudioChrome applies original palette roles to the existing square
// frame shape. It never translates a retired POI ID into a new theme.
func tcStudioChrome(name string, flat bool) *poiChrome {
	b := tcThemes[name]
	if b == nil {
		return nil
	}
	c := func(key string) ui.Color { return tcC(b.Base30[key]) }
	o := &poiChrome{
		field: c("black"),
		ink: c("white"),
		sel: c("blue"),
		selFg: c("black"),
		flat: flat,
	}
	if b.Type == "light" {
		o.t = gwmRetroTokens{surface: c("darker_black"), highlight: c("black"), face: c("one_bg3"), shadow: c("grey"), frame: c("grey_fg")}
		o.band, o.bandBlur, o.bandFg = c("blue"), c("grey_fg2"), c("black")
	} else {
		o.t = gwmRetroTokens{surface: c("one_bg2"), highlight: c("grey"), face: c("one_bg3"), shadow: c("darker_black"), frame: c("grey_fg")}
		o.band, o.bandBlur, o.bandFg = c("darker_black"), c("one_bg2"), c("white")
	}
	if flat {
		o.t.surface, o.t.face, o.t.shadow = o.field, o.field, o.field
	}
	return o
}

var poiChromes = map[string]*poiChrome{
	"tori-studio-light": tcStudioChrome("tori-studio-light", false),
	"tori-studio-dark":  tcStudioChrome("tori-studio-dark", false),
	"tori-grid-dark":    tcStudioChrome("tori-grid-dark", true),
}

// skin describes the original preset's solid title bar and selection.
// Keep the existing frame geometry and do not copy the old color table.
func (o *poiChrome) skin() *w3Skin {
	o.once.Do(func() {
		o.sk = w3Skin{
			top: 2, inset: 2, h: 26, angle: 90,
			stops: []ui.GradientStop{{Color: o.band, At: 0}, {Color: o.band, At: 1}},
			blur: []ui.GradientStop{{Color: o.bandBlur, At: 0}, {Color: o.bandBlur, At: 1}},
			fg: o.bandFg,
			sel: o.sel, selFg: o.selFg, menuHi: o.sel,
			bubbleBg: o.field,
			menuShadow: ui.RGBA(0, 0, 0, 0.25), msx: 4, msy: 4,
		}
		if o.flat {
			o.sk.menuShadow = ui.Transparent
		}
	})
	return &o.sk
}

// The square control surface uses the original scheme accent on hover.
func (o *poiChrome) button(hovered, down bool) (bg, ink ui.Color) {
	switch {
	case down:
		return o.sel.Mix(o.ink, 0.18), o.selFg
	case hovered:
		return o.sel, o.selFg
	}
	return o.t.surface, o.ink
}

// These native-only presets retain the square frame integration and use
// the application's normal font. Explicit saved styles still take precedence.
func poiStyle(name string) (tcStyle, bool) {
	if poiChromes[name] == nil {
		return tcStyle{}, false
	}
	return tcStyle{chrome: "win98", square: true, poi: true}, true
}

func w3FieldBg() ui.Color {
	if w3Cur.poi != nil {
		return w3Cur.poi.field
	}
	return w3Cur.t.highlight
}

func w3CtlInk() ui.Color {
	if w3Cur.poi != nil {
		return w3Cur.poi.ink
	}
	return w3Cur.t.frame
}
