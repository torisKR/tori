package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func TestToriDefaultPaletteParity(t *testing.T) {
	old := x2Theme
	defer func() { x2Theme = old }()
	for _, dark := range []bool{false, true} {
		name, base := "tori-daybreak", w2B16Light
		if dark {
			name, base = "tori-harbor", w2B16Dark
		}
		record := tcThemes[name]
		if record == nil {
			t.Fatal("original source record missing")
		}
		for key, value := range record.Base16 {
			if base[key] != value {
				t.Errorf("%s fallback %s=%s, want %s", name, key, base[key], value)
			}
		}
		x2Theme = [2]x2ThemeSlot{}
		code := x2CodePal(dark)
		want := map[artRole]string{artRText: "base05", artRPunct: "base05", artRKeyword: "base0E", artRFunction: "base0D", artRString: "base0B", artRComment: "base03", artROperator: "base05", artRProperty: "base08", artRDecl: "base08", artRObject: "base08", artRVariable: "base08", artRType: "base0A", artRNumber: "base09", artRConstant: "base09", artRTag: "base08", artRAttribute: "base09", artREscape: "base0C", artRMeta: "base0D", artRHeading: "base0D", artRLink: "base0C", artRCode: "base0B", artRInserted: "base0B", artRDeleted: "base08"}
		if len(want) != int(artRCount) {
			t.Fatal("test role inventory incomplete")
		}
		for role, key := range want {
			if code[role] != ui.Hex(record.Base16[key]) {
				t.Errorf("%s code role %d=%v want %s", name, role, code[role], record.Base16[key])
			}
		}
		a := &App{}
		p := theme.For(dark)
		ct := editor.DefaultTheme(p.UI())
		a.w2MdSchemeTokens(p, ct)
		for kind, key := range map[editor.TokenKind]string{
			editor.TokenText: "base05", editor.TokenComment: "base03", editor.TokenVariable: "base08",
			editor.TokenKeyword: "base0E", editor.TokenType: "base0A", editor.TokenFunction: "base0D",
			editor.TokenNumber: "base09", editor.TokenString: "base0B", editor.TokenEscape: "base0C",
		} {
			if ct.Tokens[kind].Color != ui.Hex(record.Base16[key]) {
				t.Errorf("%s Markdown token %v=%v want %s", name, kind, ct.Tokens[kind].Color, record.Base16[key])
			}
		}
		surface := record.Base30["black"]
		if dark {
			surface = record.Base30["one_bg"]
		}
		stock := a.e1TermTheme(p)
		if stock.bg != ui.Hex(surface) || stock.fg != ui.Hex(record.Base30["white"]) || stock.sel != ui.Hex(record.Base16["base02"]) {
			t.Errorf("%s terminal default background/foreground/selection mismatch", name)
		}
		for i, k := range []string{"base08", "base0B", "base0A", "base0D", "base0E", "base0C"} {
			if stock.ansi[i+1] != ui.Hex(record.Base16[k]) || stock.ansi[i+9] != ui.Hex(record.Base16[k]) {
				t.Errorf("%s terminal ANSI %s mismatch", name, k)
			}
		}
		// Existing custom/plugin surfaces still win when explicitly chosen.
		plugin := &App{settingsTree: map[string]any{"themeConfig": map[string]any{tcSlot(dark): "plugin:synthetic"}}}
		custom := *p
		custom.Background = ui.Hex("#456789")
		custom.Foreground = ui.Hex("#123456")
		pt := plugin.e1TermTheme(&custom)
		if pt.bg != custom.Background || pt.fg != custom.Foreground {
			t.Errorf("%s plugin surface lost", name)
		}
	}
}
