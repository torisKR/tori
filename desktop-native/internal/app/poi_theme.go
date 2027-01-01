package app

import "github.com/egoist/mygo/ui"

// Former native-only POI rendering data is intentionally absent. Keep the
// empty compatibility symbols while old generic rendering hooks are retired.
var poiColors = map[string]map[string]string{}
var poiChromes = map[string]*poiChrome{}

type poiChrome struct {
	t                      gwmRetroTokens
	field, ink, sel, selFg ui.Color
	flat                   bool
}

func (o *poiChrome) skin() *w3Skin { return nil }
func (o *poiChrome) button(hovered, down bool) (ui.Color, ui.Color) {
	return ui.Color{}, ui.Color{}
}
func poiStyle(name string) (tcStyle, bool) { return tcStyle{}, false }
func w3FieldBg() ui.Color                  { return w3Cur.t.highlight }
func w3CtlInk() ui.Color                   { return w3Cur.t.frame }
