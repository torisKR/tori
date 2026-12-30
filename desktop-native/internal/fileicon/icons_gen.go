package fileicon

// Tori's original, deliberately minimal fallback icon set. The upstream
// file-type classifier remains intact, but omitted third-party brand artwork
// is not imported or downloaded. Each key resolves to a simple file category.
var svgs = toriFileIcons()

const (
	toriFileOutline = `<path d="M4 2h7l5 5v11H4z" fill="#334155" stroke="#94a3b8" stroke-width="1.2" stroke-linejoin="round"/><path d="M11 2v5h5" fill="none" stroke="#94a3b8" stroke-width="1.2"/>`
	toriTextMark    = `<path d="M6.5 10h7m-7 2.5h7m-7 2.5H11" fill="none" stroke="#e2e8f0" stroke-width="1.1" stroke-linecap="round"/>`
	toriCodeMark    = `<path d="M8 9.5l-2 2.5 2 2.5m4-5 2 2.5-2 2.5m-.8-4.8-2.4 4.6" fill="none" stroke="#5eead4" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"/>`
	toriImageMark   = `<rect x="6" y="9" width="8" height="6.5" rx=".8" fill="#0f766e"/><circle cx="8.5" cy="11" r=".8" fill="#a7f3d0"/><path d="M6.8 15l2.1-2 1.4 1.2 1.8-2 1.2 2.8" fill="none" stroke="#a7f3d0" stroke-width=".8" stroke-linejoin="round"/>`
	toriGridMark    = `<rect x="6" y="9" width="8" height="6" rx=".5" fill="none" stroke="#fde68a" stroke-width="1"/><path d="M6 12h8m-4-3v6" stroke="#fde68a" stroke-width=".8"/>`
	toriArchiveMark = `<path d="M10 8.5v5m-1.2-4h2.4m-2.4 2h2.4m-2.4 2h2.4" fill="none" stroke="#fdba74" stroke-width="1"/><rect x="9" y="14" width="2" height="1.7" rx=".3" fill="#fdba74"/>`
	toriDataMark    = `<path d="M7.5 9.5H6.4v5h1.1m5-5h1.1v5h-1.1" fill="none" stroke="#93c5fd" stroke-width="1.2" stroke-linecap="round"/><circle cx="10" cy="12" r="1.1" fill="#93c5fd"/>`
)

func toriGlyph(mark string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 20 20">` + toriFileOutline + mark + `</svg>`
}

func toriFileIcons() map[string]string {
	m := map[string]string{"document": toriGlyph(toriTextMark)}
	for _, name := range byName {
		m[name] = toriGlyph(toriCodeMark)
	}
	for _, name := range byExt {
		m[name] = toriGlyph(toriCodeMark)
	}
	for _, pair := range byPrefix {
		m[pair[1]] = toriGlyph(toriCodeMark)
	}
	for _, pair := range bySuffix {
		m[pair[1]] = toriGlyph(toriCodeMark)
	}
	for _, name := range []string{"document", "markdown", "mdx", "readme", "license", "changelog", "word", "pdf", "log", "tex", "typst", "powerpoint", "font"} {
		m[name] = toriGlyph(toriTextMark)
	}
	for _, name := range []string{"image", "svg", "video", "figma", "sketch", "blender", "3d"} {
		m[name] = toriGlyph(toriImageMark)
	}
	for _, name := range []string{"table", "jupyter", "database"} {
		m[name] = toriGlyph(toriGridMark)
	}
	for _, name := range []string{"zip", "lock", "exe", "android"} {
		m[name] = toriGlyph(toriArchiveMark)
	}
	for _, name := range []string{"json", "xml", "yaml", "toml", "settings", "tune", "proto", "terraform", "prisma"} {
		m[name] = toriGlyph(toriDataMark)
	}
	return m
}
