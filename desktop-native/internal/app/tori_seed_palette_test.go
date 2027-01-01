package app

import (
	"reflect"
	"testing"
)

func TestToriSeedDefaultMaps(t *testing.T) {
	harbor := tcThemes["tori-harbor"]
	want, ok := tcSimpleOf(harbor.Base30, harbor.Base16)
	if !ok || tcDefaultSimple != want {
		t.Fatalf("new Simple seed does not match original Harbor roles")
	}
	b30, b16 := tcDefaultBase30(), tcDefaultBase16()
	if !reflect.DeepEqual(b30, harbor.Base30) || !reflect.DeepEqual(b16, harbor.Base16) {
		t.Errorf("advanced seeds are not original complete Harbor roles")
	}
	b30["black"] = "#010203"
	b16["base00"] = "#040506"
	if tcDefaultBase30()["black"] != harbor.Base30["black"] || tcDefaultBase16()["base00"] != harbor.Base16["base00"] ||
		harbor.Base30["black"] == "#010203" || harbor.Base16["base00"] == "#040506" {
		t.Fatal("default seed leaked a custom edit into original palette state")
	}
}

func tcSeedContrast(a, b string) float64 {
	x, y := tcLuminance(a), tcLuminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

func TestToriSeedPresetRoles(t *testing.T) {
	type choice struct{ name, accent, secondary string }
	rows := []struct {
		key, label  string
		dark, light choice
	}{
		{"harbor", "Harbor", choice{"tori-harbor", "blue", "green"}, choice{"tori-glacier", "blue", "green"}},
		{"studio", "Studio", choice{"tori-studio-dark", "blue", "green"}, choice{"tori-studio-light", "blue", "green"}},
		{"orbit", "Orbit", choice{"tori-orbit", "blue", "green"}, choice{"tori-daybreak", "blue", "green"}},
		{"grid", "Grid", choice{"tori-grid-dark", "blue", "green"}, choice{"tori-glacier", "purple", "green"}},
		{"warm", "Warm", choice{"tori-harbor", "orange", "yellow"}, choice{"tori-studio-light", "orange", "yellow"}},
	}
	if len(tcPresets) != len(rows) {
		t.Fatalf("got %d preset chips, want %d", len(tcPresets), len(rows))
	}
	darkSeen, lightSeen := map[tcSimple]bool{}, map[tcSimple]bool{}
	for i, row := range rows {
		preset := tcPresets[i]
		if preset.key != row.key || preset.name != row.label {
			t.Errorf("preset %d still exposes non-original label %q/%q", i, preset.key, preset.name)
		}
		for _, mode := range []struct {
			typ  string
			seed tcSimple
			want choice
			seen map[tcSimple]bool
		}{
			{"dark", preset.dark, row.dark, darkSeen}, {"light", preset.light, row.light, lightSeen},
		} {
			rec := tcThemes[mode.want.name]
			b := rec.Base30
			want := tcSimple{b["black"], b["white"], b[mode.want.accent], b[mode.want.secondary]}
			if mode.seed != want || rec.Type != mode.typ {
				t.Errorf("%s %s source roles differ", row.key, mode.typ)
			}
			if mode.seen[mode.seed] {
				t.Errorf("%s %s duplicates another selectable chip", row.key, mode.typ)
			}
			mode.seen[mode.seed] = true
			for _, fg := range []string{mode.seed.foreground, mode.seed.accent, mode.seed.secondary} {
				if c := tcSeedContrast(fg, mode.seed.background); c < 4.5 {
					t.Errorf("%s %s seed contrast %.2f", row.key, mode.typ, c)
				}
			}
			b30, b16 := tcGenerate(mode.seed, mode.typ)
			for _, bg := range []string{b16["base00"], b16["base01"], b16["base02"]} {
				if c := tcSeedContrast(b16["base05"], bg); c < 4.5 {
					t.Errorf("%s %s generated text contrast %.2f", row.key, mode.typ, c)
				}
			}
			if len(b30) != 30 || len(b16) != 16 {
				t.Errorf("%s %s incomplete generation", row.key, mode.typ)
			}
		}
	}
}

func TestToriSeedGenerateUsesOriginalModeAccent(t *testing.T) {
	user := tcSimple{"#111B20", "#E9F3EF", "#83CCB7", "#D8E08F"}
	for _, mode := range []string{"dark", "light"} {
		b30, b16 := tcGenerate(user, mode)
		name := "tori-harbor"
		if mode == "light" {
			name = "tori-daybreak"
		}
		want := tcMix(user.accent, tcThemes[name].Base30["nord_blue"], 50)
		if b30["nord_blue"] != want {
			t.Errorf("%s generation still uses former third-party accent anchor", mode)
		}
		// A previously user-saved advanced role must be read, not regenerated.
		b30["nord_blue"] = "#123456"
		saved30, saved16 := tcCopyMap(b30), tcCopyMap(b16)
		got, ok := tcSimpleOf(b30, b16)
		if !ok || got != user || tcGeneratesTheme(got, mode, b30, b16) {
			t.Errorf("%s cannot conservatively recognize an independently tuned saved theme", mode)
		}
		if !reflect.DeepEqual(saved30, b30) || !reflect.DeepEqual(saved16, b16) {
			t.Fatal("saved maps rewritten during inspection")
		}
	}
}
