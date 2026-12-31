package app

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func TestToriRoomGoalProgressCounts(t *testing.T) {
	run, empty := "synthetic-thread", ""
	for _, c := range []struct {
		name  string
		tasks []api.BotGoalTask
		want  roomGoalProgress
	}{
		{"empty", nil, roomGoalProgress{}},
		{"done", []api.BotGoalTask{{Status: "done", RunThreadID: &empty}}, roomGoalProgress{counts: [goalProgressStates]int{1}, total: 1}},
		{"mixed", []api.BotGoalTask{
			{Status: "done"}, {Status: "running"}, {Status: "review", RunThreadID: &run},
			{Status: "waiting_approval"}, {Status: "failed"}, {Status: "blocked"}, {Status: "todo"},
			{Status: ""}, {Status: "future_status"}, {Status: "DONE"},
		}, roomGoalProgress{counts: [goalProgressStates]int{1, 1, 1, 1, 1, 1, 1, 3}, total: 10, hasRuns: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := append([]api.BotGoalTask(nil), c.tasks...)
			if got := roomGoalProgressOf(c.tasks); got != c.want {
				t.Fatalf("got %+v want %+v", got, c.want)
			}
			if !reflect.DeepEqual(c.tasks, before) {
				t.Fatal("summary changed")
			}
		})
	}
	tasks := make([]api.BotGoalTask, 10000)
	for i := range tasks {
		tasks[i].Status = "running"
	}
	if got := roomGoalProgressOf(tasks); got.total != len(tasks) || got.counts[goalProgressRunning] != len(tasks) {
		t.Fatalf("unexpected large-board summary: %+v", got)
	}
	if a := testing.AllocsPerRun(100, func() {
		got := roomGoalProgressOf(tasks)
		if got.counts[goalProgressRunning] != len(tasks) {
			panic("bad summary")
		}
	}); a != 0 {
		t.Errorf("summary allocated %.1f times per scan, want zero", a)
	}
}

func TestToriRoomGoalProgressContrast(t *testing.T) {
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
	ratio := func(a, b ui.Color) float64 {
		x, y := luminance(a), luminance(b)
		return (max(x, y) + .05) / (min(x, y) + .05)
	}
	for _, p := range []*theme.Palette{theme.Light(), theme.Dark(), theme.SoftDark()} {
		if r := ratio(p.CardForeground, p.Card); r < 4.5 {
			t.Errorf("default card text contrast %.2f", r)
		}
		for state := goalProgressDone; state < goalProgressStates; state++ {
			if r := ratio(roomGoalProgressColor(p, state), p.Card); r < 3 {
				t.Errorf("swatch %d contrast %.2f in dark=%v", state, r, p.Dark)
			}
		}
	}
}

func TestToriRoomGoalProgressHeadless(t *testing.T) {
	old := i18n.Tag()
	t.Cleanup(func() { i18n.SetLanguage(old) })
	statuses := []api.BotGoalTask{
		{Status: "done"}, {Status: "running"}, {Status: "running"}, {Status: "review"}, {Status: "waiting_approval"},
		{Status: "failed"}, {Status: "blocked"}, {Status: "todo"}, {Status: "future_status"},
	}
	s := roomGoalProgressOf(statuses)
	// Exact existing localized labels; these expectations do not call the
	// production translation helper.
	labels := map[string][goalProgressStates]string{
		"en":    {"Done", "Running", "In review", "Waiting approval", "Failed", "Blocked", "To do", "Unknown"},
		"ko":    {"완료", "실행 중", "리뷰 중", "승인 대기 중", "실패", "막힘", "할 일", "알 수 없음"},
		"ja":    {"完了", "実行中", "レビュー中", "承認待ち", "失敗", "ブロック中", "未着手", "不明"},
		"zh":    {"已完成", "运行中", "审核中", "等待确认", "失败", "已阻塞", "待办", "未知"},
		"zh-TW": {"已完成", "執行中", "審核中", "等待確認", "失敗", "已阻塞", "待辦", "未知"},
		"ru":    {"Готово", "Выполняется", "На проверке", "Ждёт одобрения", "Ошибка", "Заблокировано", "К выполнению", "Неизвестно"},
		"tr":    {"Bitti", "Çalışıyor", "İncelemede", "Onay bekleniyor", "Başarısız", "Engellendi", "Yapılacak", "Bilinmiyor"},
		"vi":    {"Xong", "Đang chạy", "Đang duyệt", "Chờ phê duyệt", "Thất bại", "Bị chặn", "Cần làm", "Không rõ"},
	}
	for i, lang := range []string{"en", "ko", "ja", "zh", "zh-TW", "ru", "tr", "vi"} {
		t.Run(lang, func(t *testing.T) {
			i18n.SetLanguage(lang)
			p := theme.For(i%2 != 0)
			builds := 0
			tt := ui.NewTester(func(c *ui.Context) {
				builds++
				ui.Column(c).FillWidth().FillHeight().Padding(4).Background(p.Background).Children(func() {
					roomGoalProgressView(c, p, s)
				})
			}, 420, 240)
			tt.SetDark(p.Dark)
			check := func(w int) {
				t.Helper()
				want := []string{fmt.Sprintf("%s  1 / 9", labels[lang][goalProgressDone])}
				for state := goalProgressRunning; state < goalProgressStates; state++ {
					want = append(want, fmt.Sprintf("%s %d", labels[lang][state], s.counts[state]))
				}
				for _, label := range want {
					r, ok := tt.Find(label)
					if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > float32(w)+.1 || r.Y < 0 || r.Y+r.H > 240.1 {
						t.Errorf("missing or out-of-window %q: %+v %v (width %d)", label, r, ok, w)
					}
				}
				if tt.HasText("future_status") {
					t.Fatal("raw unknown status leaked into summary")
				}
				// Find the actual longest strip scanline. Its solid colors
				// should approximate each known count's share, not merely
				// draw equal-width decorative blocks.
				im := tt.Image()
				colors := goalProgressColors[0]
				if p.Dark {
					colors = goalProgressColors[1]
				}
				var best [goalProgressStates]int
				longest := 0
				for y := 0; y < im.Bounds().Dy(); y++ {
					var row [goalProgressStates]int
					sum := 0
					for x := 0; x < im.Bounds().Dx(); x++ {
						pixel := im.RGBAAt(x, y)
						for state, col := range colors {
							if pixel.R == col.R && pixel.G == col.G && pixel.B == col.B && pixel.A == col.A {
								row[state]++
								sum++
								break
							}
						}
					}
					if sum > longest {
						best, longest = row, sum
					}
				}
				if longest < w-40 {
					t.Errorf("solid strip spans only %d pixels at width %d", longest, w)
				}
				for state, n := range s.counts {
					if expected := float64(longest*n) / float64(s.total); math.Abs(float64(best[state])-expected) > 4 {
						t.Errorf("segment %d has %d pixels, expected about %.1f", state, best[state], expected)
					}
				}
				if tt.FramePending() {
					t.Fatal("static progress requested a frame after settling")
				}
				before, n := bytes.Clone(tt.Image().Pix), builds
				tt.Advance(30 * time.Second)
				if tt.FramePending() || builds != n || !bytes.Equal(before, tt.Image().Pix) {
					t.Fatal("unchanged progress requested or rendered an idle frame")
				}
				if tt.SceneBackdropEffects() != 0 {
					t.Fatal("progress introduced a backdrop effect")
				}
			}
			check(420)
			tt.SetSize(184, 240)
			check(184)
		})
	}
	// Empty snapshot must not show fabricated completion.
	empty := ui.NewTester(func(c *ui.Context) {
		roomGoalProgressView(c, theme.Light(), roomGoalProgress{})
	}, 240, 120)
	if len(empty.Texts()) != 0 {
		t.Fatalf("empty progress emitted texts: %q", empty.Texts())
	}
	i18n.SetLanguage("en")
	for _, c := range []struct {
		name, status, value string
		total               int
	}{
		{"all done", "done", "Done  9 / 9", 9},
		{"large and none done", "running", "Done  0 / 10000", 10000},
	} {
		t.Run(c.name, func(t *testing.T) {
			tasks := make([]api.BotGoalTask, c.total)
			for i := range tasks {
				tasks[i].Status = c.status
			}
			tt := ui.NewTester(func(ctx *ui.Context) {
				roomGoalProgressView(ctx, theme.Light(), roomGoalProgressOf(tasks))
			}, 184, 120)
			if r, ok := tt.Find(c.value); !ok || r.W <= 0 || r.H <= 0 || r.X+r.W > 184.1 {
				t.Fatalf("completion label omitted: %q %+v", c.value, r)
			}
			if c.status == "done" {
				if len(tt.Texts()) != 1 {
					t.Errorf("all-done board rendered extraneous statuses: %q", tt.Texts())
				}
			} else if !tt.HasText("Running 10000") || len(tt.Texts()) != 2 {
				t.Errorf("large board did not stay collapsed to one counted state: %q", tt.Texts())
			}
		})
	}
}

func BenchmarkToriRoomGoalProgressCounts(b *testing.B) {
	for _, size := range []int{1, 100, 10000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			tasks := make([]api.BotGoalTask, size)
			for i := range tasks {
				tasks[i].Status = "running"
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if got := roomGoalProgressOf(tasks); got.total != size {
					b.Fatal("bad summary")
				}
			}
		})
	}
}
