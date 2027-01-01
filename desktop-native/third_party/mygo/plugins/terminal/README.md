# terminal

A terminal for [MyGo](https://github.com/egoist/mygo) apps of native UI: a
view that runs the user's shell, or any program, in a pseudo-terminal, with
[Ghostty](https://ghostty.org)'s terminal emulator, libghostty-vt, loaded
at run time with no cgo.

```go
import "github.com/egoist/mygo/plugins/terminal"

term, err := terminal.New(terminal.Options{})
// ...
mygo.NewWindow(mygo.WindowOptions{Title: "Terminal", Content: ui.View(func(c *ui.Context) {
	terminal.View(c, term).Fill().AutoFocus()
})})
```

See [the documentation](../../docs/plugins/terminal.md), and
`examples/terminal` for an app.

`go generate` here builds libghostty-vt for every platform with Zig, from
the commit of Ghostty in `internal/libbuild`, into `build/`, and writes
`mygo-plugin.json`, which names the files and their SHA-256 for the CLI and
this package: publish them as the assets of the release that file points
at. These library-build instructions are inherited and do not establish
Tori binary distribution readiness.

Tori's vendored package retains `GhosttyTheme`, `GhosttyThemes` and
`ParseGhosttyTheme` for user-provided files, including the existing local
file precedence. Its embedded catalog contains only Tori Harbor, Tori
Orbit, Tori Daybreak and Tori Glacier. The former external bundled names
are no longer available unless supplied by the user as local files;
Tori does not download those themes. From the Tori repository root,
`python3 tools/generate_tori_mygo_terminal_catalog.py --check` verifies
the local generated data. The same command with `--write`, or the
existing `go run ./internal/libbuild -themes` in this directory (Python
3 required), regenerates only the four original palettes without Zig or
a theme archive. The historical collection notice is retained.
Existing default palettes, native library assets and other inherited
distribution prerequisites still require separate review.
