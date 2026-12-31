package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// The tray menu follows the UI language (Discord: tangcuyu, Linux).
func TestMenusTrayItemsTranslated(t *testing.T) {
	prev := i18n.Language()
	t.Cleanup(func() { i18n.SetLanguage(prev) })
	want := map[string][]string{
		"en": {"Show Tori", "Quick Chat", "", "Activity Recorder", "", "Settings", "", "Quit Tori"},
		"ko": {"Tori 표시", "퀵챗", "", "Activity Recorder", "", "설정", "", "Tori 종료"},
		"zh": {"显示 Tori", "快速对话", "", "活动记录器", "", "设置", "", "退出 Tori"},
		"ja": {"Tori を表示", "クイックチャット", "", "アクティビティレコーダー", "", "設定", "", "Tori を終了"},
	}
	for lang, labels := range want {
		i18n.SetLanguage(lang)
		a := New()
		items := a.menusTrayItems(i18n.T("tray.activityRecorder", ""), i18n.T("tray.startRecording", ""))
		if len(items) != len(labels) {
			t.Fatalf("%s: %d items, want %d", lang, len(items), len(labels))
		}
		for i, it := range items {
			if it.Label != labels[i] {
				t.Errorf("%s: item %d = %q, want %q", lang, i, it.Label, labels[i])
			}
		}
		for _, sub := range items[3].Submenu {
			if lang != "en" && (sub.Label == "Start recording" || sub.Label == "Show recent activity digest" || sub.Label == "Open recorder settings…") {
				t.Errorf("%s: submenu still English: %q", lang, sub.Label)
			}
		}
	}
}

// Windows defaults to the two-tone portrait (readable on dark and light
// taskbars without inverting the face into a white silhouette, Discord: Smb),
// with an explicit opt-in to the monochrome template.
func TestMenusTrayIconSelection(t *testing.T) {
	cases := []struct {
		goos, style string
		dark        bool
		wantData    []byte
		wantTmpl    bool
	}{
		{"darwin", "", false, menusTrayTemplate, true},
		{"darwin", "", true, menusTrayTemplateDark, true},
		{"darwin", trayIconStyleOriginal, false, menusTrayTemplate, true},
		{"darwin", trayIconStyleOriginal, true, menusTrayTemplateDark, true},
		{"linux", "", false, menusTrayColor, false},
		{"linux", "", true, menusTrayColor, false},
		{"linux", trayIconStyleMonochrome, false, menusTrayColor, false},
		{"linux", trayIconStyleMonochrome, true, menusTrayColor, false},
		{"windows", "", false, menusTrayColor, false},
		{"windows", "", true, menusTrayColor, false},
		{"windows", trayIconStyleOriginal, false, menusTrayColor, false},
		{"windows", trayIconStyleOriginal, true, menusTrayColor, false},
		{"windows", "unknown", false, menusTrayColor, false},
		{"windows", "unknown", true, menusTrayColor, false},
		{"windows", trayIconStyleMonochrome, false, menusTrayTemplate, true},
		{"windows", trayIconStyleMonochrome, true, menusTrayTemplateDark, true},
	}
	for _, tc := range cases {
		got, tmpl := menusTrayIcon(tc.goos, tc.style, tc.dark)
		if tmpl != tc.wantTmpl || !bytes.Equal(got, tc.wantData) {
			t.Errorf("menusTrayIcon(%q, %q, dark %v) = (len=%d, tmpl=%v), want (len=%d, tmpl=%v)",
				tc.goos, tc.style, tc.dark, len(got), tmpl, len(tc.wantData), tc.wantTmpl)
		}
	}
}

// The original Tori brand generator draws a rounded T (crossbar and
// stem) on a 64px transparent canvas, not Alma's portrait. Check the
// actual visible strokes, negative space, and both template polarities;
// the color icon must preserve the same silhouette.
func TestMenusTrayMarkReadsOnBothBars(t *testing.T) {
	const size = 64
	regions := []struct {
		name string
		rect image.Rectangle
		ink  bool
	}{
		{"left crossbar", image.Rect(14, 14, 22, 19), true},
		{"center crossbar", image.Rect(28, 14, 36, 19), true},
		{"right crossbar", image.Rect(42, 14, 50, 19), true},
		{"upper stem", image.Rect(29, 25, 35, 31), true},
		{"lower stem", image.Rect(29, 39, 35, 47), true},
		{"left negative space", image.Rect(10, 28, 22, 48), false},
		{"right negative space", image.Rect(42, 28, 54, 48), false},
		{"left margin", image.Rect(0, 0, 5, size), false},
		{"right margin", image.Rect(59, 0, size, size), false},
		{"top margin", image.Rect(0, 0, size, 7), false},
		{"bottom margin", image.Rect(0, 57, size, size), false},
	}
	var mask []byte
	for _, tc := range []struct {
		name     string
		data     []byte
		template bool
		bar, ink uint8
	}{
		{"light bar", menusTrayTemplate, true, 242, 0},
		{"dark bar", menusTrayTemplateDark, true, 32, 255},
		{"color silhouette", menusTrayColor, false, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := png.Decode(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			if b := img.Bounds(); b != image.Rect(0, 0, size, size) {
				t.Fatalf("tray dimensions %v, want %dx%d", b, size, size)
			}
			alpha := make([]byte, 0, size*size)
			strong, wrongInk, lowContrast := 0, 0, 0
			for y := 0; y < size; y++ {
				for x := 0; x < size; x++ {
					c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
					alpha = append(alpha, c.A)
					if c.A < 224 {
						continue // anti-aliased edges are allowed
					}
					strong++
					if !tc.template {
						continue // color mode retains the mark; no OS contrast claim
					}
					// The template's stored black/white ink and alpha must
					// remain strongly visible on representative opposite bars.
					for _, ch := range []uint8{c.R, c.G, c.B} {
						d := int(ch) - int(tc.ink)
						if d < -8 || d > 8 {
							wrongInk++
							break
						}
					}
					gray := (int(c.R) + int(c.G) + int(c.B)) / 3
					composite := (gray*int(c.A) + int(tc.bar)*(255-int(c.A)) + 127) / 255
					delta := composite - int(tc.bar)
					if delta > -160 && delta < 160 {
						lowContrast++
					}
				}
			}
			// The T must occupy real area, neither a tiny dot nor a filled tile.
			if strong < 600 || strong > 1400 {
				t.Errorf("strong ink area %d pixels, want 600–1400", strong)
			}
			if wrongInk != 0 || lowContrast != 0 {
				t.Errorf("template has %d wrong-polarity and %d low-contrast strong pixels", wrongInk, lowContrast)
			}
			for _, r := range regions {
				good := 0
				for y := r.rect.Min.Y; y < r.rect.Max.Y; y++ {
					for x := r.rect.Min.X; x < r.rect.Max.X; x++ {
						a := alpha[y*size+x]
						if r.ink && a >= 224 || !r.ink && a <= 31 {
							good++
						}
					}
				}
				area := r.rect.Dx() * r.rect.Dy()
				if good*100 < area*95 {
					t.Errorf("%s: %d/%d expected %s pixels", r.name, good, area, map[bool]string{true: "ink", false: "transparent"}[r.ink])
				}
			}
			if mask == nil {
				mask = alpha
			} else if !bytes.Equal(mask, alpha) {
				t.Error("tray themes must preserve identical mark alpha geometry")
			}
		})
	}
}
