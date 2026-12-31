package app

import "path/filepath"

// In source preview, ignore the inherited Alma override. Non-preview explicit
// overrides are retained for compatibility, but the default is Tori's path.
// The caller still has to establish safe ownership of any chosen directory.
func toriLogDataDir(preview bool, getenv func(string) string, toriDir func() string) string {
	if !preview {
		if d := getenv("ALMA_DATA_DIR"); d != "" {
			return d
		}
	}
	return toriDir()
}

// An unavailable data root must not turn into a relative file in the current
// working directory.
func toriZoomPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "native-zoom")
}
