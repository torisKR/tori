package app

import "testing"

func TestToriPaletteMigrationFallback(t *testing.T) {
	cases := []struct {
		name, plugin, palette, style string
		dark                         bool
	}{
		{"nord", "", "", "", true},
		{"paper", "", "", "", false},
		{"unknown-ordinary-id", "", "", "", true},
		{"tori-harbor", "", "tori-harbor", "tori-harbor", true},
		{"tori-orbit", "", "tori-orbit", "tori-orbit", true},
		{"tori-daybreak", "", "tori-daybreak", "tori-daybreak", false},
		{"tori-glacier", "", "tori-glacier", "tori-glacier", false},
		{"tori-daybreak", "", "", "", true},
		{"custom:MyOwn", "", "custom:MyOwn", "custom:MyOwn", true},
		{"plugin:theme-id", "theme-id", "", "plugin:theme-id", true},
		{"win98", "", "win98", "win98", false},
		{"win98", "", "", "", true},
		{"poi-light", "", "", "", false},
		{"poi-machine", "", "", "", true},
		{"poi-samaritan", "", "", "", true},
		{"tori-studio-light", "", "tori-studio-light", "tori-studio-light", false},
		{"tori-studio-dark", "", "tori-studio-dark", "tori-studio-dark", true},
		{"tori-grid-dark", "", "tori-grid-dark", "tori-grid-dark", true},
		{"tori-studio-light", "", "", "", true},
	}
	wantBackground := map[string]string{
		"tori-harbor": "#172432", "tori-orbit": "#281D36",
		"tori-daybreak": "#FAF5EA", "tori-glacier": "#F0F8FB",
		"tori-studio-light": "#F4F4E9", "tori-studio-dark": "#192D2B", "tori-grid-dark": "#242D3D",
	}
	for _, tc := range cases {
		a := &App{settingsTree: map[string]any{"themeConfig": map[string]any{
			tcSlot(tc.dark): tc.name,
			"styles": map[string]any{tc.name: map[string]any{"chrome": "win98", "background": "old-image"}},
		}}}
		p, n := a.tcModeTheme(a.tcConfig(), tc.dark)
		if p != tc.plugin || n != tc.palette || a.tcSchemeName(tc.dark) != tc.style {
			t.Errorf("%s (dark=%v): plugin=%q palette=%q style=%q", tc.name, tc.dark, p, n, a.tcSchemeName(tc.dark))
		}
		if want, ok := wantBackground[tc.name]; ok && tc.palette != "" {
			if pal, _ := a.tcPalette(tc.dark); pal == nil || pal.Background != tcC(want) {
				t.Errorf("%s: expected original background %s, got palette %v", tc.name, want, pal)
			}
		}
		if tc.style == "" {
			if a.retroName(tc.dark) != "" || a.tcStyleOf(a.tcSchemeName(tc.dark)).bg != "" {
				t.Errorf("%s: removed or opposite-mode theme wore stale style", tc.name)
			}
			if pal, _ := a.tcPalette(tc.dark); pal != nil {
				t.Errorf("%s: removed or opposite-mode theme rendered a palette", tc.name)
			}
		}
		if a.tcConfig()[tcSlot(tc.dark)] != tc.name {
			t.Errorf("%s: read-only fallback rewrote preference", tc.name)
		}
	}
}
