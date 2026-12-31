package app

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

var usageSummaryLocales = map[string][6]string{
	"en":    {"Total cost", "Messages", "Input tokens", "Output tokens", "Cache read", "Cache write"},
	"ko":    {"총비용", "메시지", "입력 토큰", "출력 토큰", "캐시 읽기", "캐시 쓰기"},
	"ja":    {"総コスト", "メッセージ数", "入力トークン", "出力トークン", "キャッシュ読取", "キャッシュ書込"},
	"zh":    {"总费用", "消息数", "输入 Token", "输出 Token", "缓存读取", "缓存写入"},
	"zh-TW": {"總費用", "訊息數", "輸入 Token", "輸出 Token", "快取讀取", "快取寫入"},
	"ru":    {"Общая стоимость", "Сообщения", "Входные токены", "Выходные токены", "Чтение из кэша", "Запись в кэш"},
	"tr":    {"Toplam maliyet", "Mesajlar", "Giriş token'ları", "Çıkış token'ları", "Önbellek okuma", "Önbellek yazma"},
	"vi":    {"Tổng chi phí", "Tin nhắn", "Token đầu vào", "Token đầu ra", "Đọc bộ nhớ đệm", "Ghi bộ nhớ đệm"},
}

func TestToriUsageSummaryContrast(t *testing.T) {
	luminance := func(c ui.Color) float64 {
		linear := func(v uint8) float64 {
			f := float64(v) / 255
			if f <= .04045 {
				return f / 12.92
			}
			return math.Pow((f+.055)/1.055, 2.4)
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
	}
	for _, p := range []*theme.Palette{theme.Light(), theme.Dark(), theme.SoftDark()} {
		x, y := luminance(p.CardForeground), luminance(p.Card)
		if r := (max(x, y) + .05) / (min(x, y) + .05); r < 4.5 {
			t.Errorf("default card text contrast %.2f", r)
		}
	}
}

func TestToriUsageSummaryHeadless(t *testing.T) {
	old := i18n.Tag()
	t.Cleanup(func() { i18n.SetLanguage(old) })
	values := [5]string{"42.0K", "123.4M", "20.0M", "1.0M", "2.0M"}
	ids := [5]string{"messages", "input", "output", "cache-read", "cache-write"}
	keys := [5]string{"messages", "inputTokens", "outputTokens", "cacheRead", "cacheWrite"}
	for _, lang := range []string{"en", "ko", "ja", "zh", "zh-TW", "ru", "tr", "vi"} {
		for _, appearance := range []struct {
			name string
			p    *theme.Palette
		}{{"light", theme.Light()}, {"dark", theme.Dark()}, {"soft-dark", theme.SoftDark()}} {
			t.Run(lang+"/"+appearance.name, func(t *testing.T) {
				i18n.SetLanguage(lang)
				want := usageSummaryLocales[lang]
				label := i18n.T("settings.usage.totalCost", "")
				if label != want[0] {
					t.Fatalf("cost label %q, want %q", label, want[0])
				}
				var metrics []toriUsageMetric
				for i, key := range keys {
					s := i18n.T("settings.usage."+key, "")
					if s != want[i+1] {
						t.Fatalf("label %q, want %q", s, want[i+1])
					}
					metrics = append(metrics, toriUsageMetric{ids[i], s, values[i]})
				}
				note := i18n.T("settings.usage.includedModelsNote", "", "count", "3") + " · " +
					i18n.T("settings.usage.unpricedModelsNote", "", "count", "7")
				p := appearance.p
				builds := 0
				natural := map[string]float32{}
				tt := ui.NewTester(func(c *ui.Context) {
					builds++
					for _, m := range metrics {
						natural[m.label], _ = c.MeasureText(0, ui.Span{Text: m.label, Size: 12, Weight: 400})
						natural[m.value], _ = c.MeasureText(0, ui.Span{Text: m.value, Size: 17, Weight: 600, Features: "tnum"})
					}
					ui.Column(c).Fill().Background(p.Background).Children(func() {
						card := ui.Column(c.Key("card")).Radius(12).Border(1, p.Border).Background(p.Card)
						toriUsageSummaryView(c, p, card, 14, 12, label, "$19.23", note, metrics)
					})
				}, 348, 380)
				tt.SetDark(p.Dark)
				check := func(w, columns int) {
					t.Helper()
					firstRow := 0
					var y float32
					all := map[string]ui.Rect{}
					for _, s := range append([]string{label, "$19.23", note}, append(want[1:], values[:]...)...) {
						r := tt.FindAll(s)
						if len(r) != 1 || r[0].X < 0 || r[0].X+r[0].W > float32(w)+.1 || r[0].Y < 0 || r[0].Y+r[0].H > 380.1 || r[0].W <= 0 || r[0].H <= 0 {
							t.Fatalf("missing, duplicated, or out of bounds %q: %+v (width %d)", s, r, w)
						}
						all[s] = r[0]
						if n, ok := natural[s]; ok && n > r[0].W+1 {
							t.Errorf("label/value %q has width %.1f, text needs %.1f", s, r[0].W, n)
						}
					}
					for i, m := range metrics {
						r, v := all[m.label], all[m.value]
						if v.Y < r.Y+r.H-.1 || math.Abs(float64(v.X-r.X)) > 1 {
							t.Errorf("metric %s label and value misaligned: %+v %+v", m.id, r, v)
						}
						if i == 0 {
							y = r.Y
						}
						if math.Abs(float64(r.Y-y)) < 1 {
							firstRow++
						}
					}
					if firstRow != columns {
						t.Errorf("width %d first row has %d metrics, want %d: %+v", w, firstRow, columns, all)
					}
					if tt.FramePending() || tt.SceneBackdropEffects() != 0 {
						t.Fatal("static summary failed to settle or emitted backdrop effect")
					}
					before, n := bytes.Clone(tt.Image().Pix), builds
					tt.Advance(30 * time.Second)
					if tt.FramePending() || builds != n || !bytes.Equal(before, tt.Image().Pix) {
						t.Fatal("unchanged summary requested/painted an idle frame")
					}
				}
				check(348, 2)
				tt.SetSize(528, 380)
				check(528, 3)
				tt.SetSize(728, 380)
				check(728, 5)
			})
		}
	}
}

func TestToriUsageSummaryLongNoteWrap(t *testing.T) {
	p := theme.SoftDark()
	note := strings.Repeat("7 models with unknown pricing · ", 8)
	longLabel := strings.Repeat("Long localized metric label ", 3)
	// Two equal, deliberately very long labels exercise stable non-text
	// identity and actual wrapping in a constrained row.
	metrics := []toriUsageMetric{{"messages", longLabel, "123.4M"}, {"input", longLabel, "432.1M"}}
	tt := ui.NewTester(func(c *ui.Context) {
		toriUsageSummaryView(c, p, ui.Column(c.Key("card")).FillWidth().Background(p.Card), 14, 12, "Total cost", "$19.23", note, metrics)
	}, 348, 440)
	if r, ok := tt.Find(note); !ok || r.H < 30 || r.X+r.W > 348 || r.Y+r.H > 440 {
		t.Errorf("long note not wrapped: %+v (%v)", r, ok)
	}
	if rs := tt.FindAll(longLabel); len(rs) != 2 {
		t.Fatalf("duplicate translated labels were lost: %+v", rs)
	} else {
		for _, r := range rs {
			if r.H < 30 || r.X+r.W > 348 || r.Y+r.H > 440 {
				t.Errorf("long metric label not wrapped: %+v", r)
			}
		}
	}
	for _, value := range []string{"123.4M", "432.1M"} {
		if r, ok := tt.Find(value); !ok || r.W <= 0 || r.H <= 0 || r.X+r.W > 348 || r.Y+r.H > 440 {
			t.Errorf("wrapped label hid its value %q: %+v", value, r)
		}
	}
	if tt.FramePending() {
		t.Fatal("long note layout did not settle")
	}
}
