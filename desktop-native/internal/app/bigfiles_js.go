package app

import (
	"embed"

	"github.com/egoist/mygo/ui/markdown"
)

// The app's big files on the web, fetched when something first needs them:
// inside the page's WebAssembly every visit waited for them.
// Independent build: no on-demand download of unaudited upstream assets.

// Left out: a page has no web views, which show what these are for
// (the previews of artifacts, the live coding engine), nor window captures
// to lay on a background.
var gwcAssets, apAssets, gwlFS embed.FS

// Asked for while a view is built: nil, and drawn again once they are here.
func polTwArchive() []byte { return nil }
func z6wCJDictGz() []byte  { return nil }

// WebFileArrived draws again what was drawn without a file that has come
// (webfiles.Arrived): emoji in the text of messages, and code.
func (a *App) WebFileArrived() {
	markdown.Reread()
	a.update(func() {})
}

// Asked for off the UI's goroutine, which can wait.
func m2BmBundle() []byte     { return nil }
func speechTestClip() []byte { return nil }
