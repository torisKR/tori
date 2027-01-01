package pluginspath

import (
	"path/filepath"
	"testing"
)

func TestToriPreviewPluginPathUnavailable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, override := range []string{"", filepath.Join(home, "fixture-plugins")} {
		t.Run(override, func(t *testing.T) {
			t.Setenv("ALMA_PLUGINS_DIR", override)
			t.Setenv("TORI_SOURCE_PREVIEW", "1")
			if p, ok := Dir(); ok || p != "" {
				t.Errorf("preview exposed inherited plugin dir %q", p)
			}
			t.Setenv("TORI_SOURCE_PREVIEW", "")
			want := override
			if want == "" {
				want = filepath.Join(home, ".config", "alma", "plugins")
			}
			if p, ok := Dir(); !ok || p != want {
				t.Errorf("legacy directory changed: %q %v", p, ok)
			}
		})
	}
}
