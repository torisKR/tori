//go:build !js

package theme

import (
	"github.com/egoist/mygo/ui"
)

var (
	// Ioskeley Mono as the Electron renderer loads it from public/fonts,
	// converted from its woff2.

	ioskeley []byte

	ioskeleyBold []byte
	// JetBrains Mono as Nerd Fonts patched it, the faces iOS and Android
	// bundle for their terminals (prompt glyphs included).

	jetbrainsMono []byte

	jetbrainsMonoBold []byte
)

func registerMonoFonts() {
	if len(ioskeley) > 0 {
		_ = ui.RegisterFont(ioskeley, FontMono)
	}
	if len(ioskeleyBold) > 0 {
		_ = ui.RegisterFont(ioskeleyBold, FontMono)
	}
	if len(jetbrainsMono) > 0 {
		_ = ui.RegisterFont(jetbrainsMono, FontTerminal)
	}
	if len(jetbrainsMonoBold) > 0 {
		_ = ui.RegisterFont(jetbrainsMonoBold, FontTerminal)
	}
}
