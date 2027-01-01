package app

import "github.com/egoist/mygo/ui"

// Held inherited game sprites and classic chrome glyphs are not included.
// The old themed game is not registered, and special chrome is unavailable.
var (
	gwmSprMine, gwmSprWrongFlag, gwmSprFlag, gwmSprMineApp *ui.SVG
	gwmGlyphMin, gwmGlyphMax, gwmGlyphClose                *ui.SVG
	gwmW98Min, gwmW98Max, gwmW98Close                      *ui.SVG
	gwmSprFace                                             [4]*ui.SVG
	gwmSprDigits                                           map[byte]*ui.SVG
)

const (
	gwmMoodSmile = iota
	gwmMoodGasp
	gwmMoodDead
	gwmMoodCool
)
