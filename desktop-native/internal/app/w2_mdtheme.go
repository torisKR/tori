package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// w2MdScheme remembers which base46 scheme the shared Markdown theme was
// built for, so picking another theme rebuilds the code-block colors.
var w2MdScheme = map[*App]string{}

// w2MdPal is the (theme-mapped) palette the Markdown was last drawn
// with; the code block's chrome takes its colours (mapping.ts's card
// for --code-block background) instead of the built-in palette.
var w2MdPal = map[*App]*theme.Palette{}

// w2CodeBlockPal is the palette for codeBlock: the drawn one when it is
// of the Markdown's mode, else def.
func (a *App) w2CodeBlockPal(def *theme.Palette) *theme.Palette {
	if wp := w2MdPal[a]; wp != nil && wp.Dark == def.Dark {
		return wp
	}
	return def
}

// Default syntax colors derive directly from the original Tori catalog.
// The validated local table supplies every Base16 role.
var w2B16Dark = tcThemes["tori-harbor"].Base16
var w2B16Light = tcThemes["tori-daybreak"].Base16

// w2MdSchemeStale reports (and records) a change of the active base46
// scheme for p's mode since the Markdown theme was last built; the
// message-row derivations copied from it are dropped too.
func (a *App) w2MdSchemeStale(p *theme.Palette) bool {
	w2MdPal[a] = p
	_, _, name := a.e1TermScheme(p.Dark)
	if p.Dark {
		// Dark and Soft Dark are both dark: the background tells them apart.
		name = fmt.Sprintf("d:%02x%02x%02x:", p.Background.R, p.Background.G, p.Background.B) + name
	} else {
		name = "l:" + name
	}
	if old, ok := w2MdScheme[a]; ok && old == name {
		return false
	}
	w2MdScheme[a] = name
	a.msgUI.mdReady = false
	return true
}

// w2MdSchemeTokens is applyBase46ThemeForMode → generateShikiTheme: when
// a base46 (built-in or custom) scheme is picked for this mode, the
// code-block token colors come from its Base16; otherwise use the
// corresponding original Tori default.
func (a *App) w2MdSchemeTokens(p *theme.Palette, ct *editor.Theme) {
	b16, typ, _ := a.e1TermScheme(p.Dark)
	isDark := p.Dark
	if b16 != nil {
		isDark = typ == "dark"
	}
	def := w2B16Light
	if isDark {
		def = w2B16Dark
	}
	get := func(k string) ui.Color {
		if v := b16[k]; v != "" {
			return ui.Hex(v)
		}
		return ui.Hex(def[k])
	}
	tok := func(k editor.TokenKind, c ui.Color, italic bool) {
		ct.Tokens[k] = editor.TokenStyle{Color: c, Italic: italic}
	}
	fg := get("base05")
	ct.Text = fg
	tok(editor.TokenText, fg, false)
	tok(editor.TokenComment, e1TermCommentContrast(get("base03"), get("base00"), isDark), true)
	tok(editor.TokenVariable, get("base08"), false)
	tok(editor.TokenConstant, get("base09"), false)
	tok(editor.TokenNumber, get("base09"), false)
	tok(editor.TokenString, get("base0B"), false)
	tok(editor.TokenEscape, get("base0C"), false)
	tok(editor.TokenRegexp, get("base0C"), false)
	tok(editor.TokenFunction, get("base0D"), false)
	tok(editor.TokenKeyword, get("base0E"), false)
	tok(editor.TokenType, get("base0A"), false)
	tok(editor.TokenTag, get("base08"), false)
	tok(editor.TokenAttribute, get("base09"), false)
	tok(editor.TokenOperator, fg, false)
	tok(editor.TokenPunctuation, fg, false)
	tok(editor.TokenProperty, get("base08"), false)
	tok(editor.TokenMeta, get("base0D"), false)
}
