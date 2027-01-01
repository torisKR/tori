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
		{"win98", "", "", "", false},
		{"win98", "", "", "", true},
		{"poi-light", "", "", "", false},
		{"poi-machine", "", "", "", true},
		{"poi-samaritan", "", "", "", true},
		{"tori-studio-light", "", "tori-studio-light", "tori-studio-light", false},
		{"tori-studio-dark", "", "tori-studio-dark", "tori-studio-dark", true},
		{"tori-grid-dark", "", "tori-grid-dark", "tori-grid-dark", true},
		{"tori-studio-light", "", "", "", true},
		{"tori-grid-dark", "", "", "", false},
	}
	wantBackground := map[string]string{
		"tori-harbor": "#172432", "tori-orbit": "#281D36",
		"tori-daybreak": "#FAF5EA", "tori-glacier": "#F0F8FB",
		"tori-studio-light": "#F4F4E9", "tori-studio-dark": "#192D2B", "tori-grid-dark": "#242D3D",
	}
	for _, tc := range cases {
		a := &App{settingsTree: map[string]any{"themeConfig": map[string]any{
			tcSlot(tc.dark): tc.name,
			"styles":        map[string]any{tc.name: map[string]any{"chrome": "win98", "background": "old-image"}},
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

// TestToriPaletteMigrationHeldExclusion exercises old names in both modes,
// stored custom chrome choices, hover/remote preview, and legacy renderer
// tables. These are in-memory fixtures; no preferences are written.
func TestToriPaletteMigrationHeldExclusion(t *testing.T) {
	held := []string{"poi-light", "poi-machine", "poi-samaritan", "win98", "winxp", "longhorn", "longhorn-dark"}
	if len(tcThemes) != 7 || len(tcThemeList) != 7 {
		t.Errorf("native catalog/list sizes: %d/%d, want 7/7", len(tcThemes), len(tcThemeList))
	}
	for _, id := range held {
		for _, dark := range []bool{false, true} {
			cfg := map[string]any{tcSlot(dark): id, "styles": map[string]any{id: map[string]any{"chrome": "win98", "background": "old-image"}}}
			a := &App{settingsTree: map[string]any{"themeConfig": cfg}}
			if p, u := a.tcPalette(dark); p != nil || u != nil || a.tcSchemeName(dark) != "" || a.retroName(dark) != "" {
				t.Errorf("held %s (dark=%v) did not fall back", id, dark)
			}
			store := a.tcStore()
			store.hover = &id
			if p, u := a.tcPalette(dark); p != nil || u != nil {
				t.Errorf("held %s hovered palette", id)
			}
			store.hover, store.preview = nil, &id
			if p, u := a.tcPalette(dark); p != nil || u != nil {
				t.Errorf("held %s preview palette", id)
			}
			if cfg[tcSlot(dark)] != id {
				t.Errorf("held %s rewrote setting", id)
			}
		}
	}
	for _, chrome := range held {
		style := map[string]any{"chrome": chrome, "square": true, "font": "UserFont"}
		cfg := map[string]any{"darkTheme": "tori-harbor", "styles": map[string]any{"tori-harbor": style}}
		a := &App{settingsTree: map[string]any{"themeConfig": cfg}}
		p, u := a.tcPalette(true)
		if a.retroName(true) != "" || a.retroCustom(true) || a.palRetro(true) || p == nil || u == nil || !u.SquareCorners || u.Font != "UserFont" {
			t.Errorf("held chrome %s did not resolve to independent modern style", chrome)
		}
		if style["chrome"] != chrome {
			t.Errorf("held chrome %s rewrote setting", chrome)
		}
	}
	if len(poiColors) != 0 || len(poiChromes) != 0 || len(w3Skins) != 0 || len(w3TabSkins) != 0 || len(gwmRetroSets) != 0 || len(z6rBars) != 0 || len(wxLonghornSkins) != 0 || len(lzXPTileSrc) != 0 {
		t.Fatal("held renderer data still present")
	}
	if palHooks["open-minesweeper"] != nil {
		t.Error("legacy themed Minesweeper remains accessible through direct hook")
	}
}
