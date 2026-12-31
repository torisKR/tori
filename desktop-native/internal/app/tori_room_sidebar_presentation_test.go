package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Drive the actual sidebar row, with explicit read-model status values.
// The connection lifecycle and state projection are exercised separately.
func TestToriRoomSidebarPresentation(t *testing.T) {
	prev := i18n.Tag()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(prev) })
	titles := []string{"Design studio", "Build pipeline", "Release checklist", "Marketing", "Server review", "Gameplay concept", "Bug triage", "QA & Accessibility", "Billing systems"}
	statuses := []roomSidebarStatus{
		{Known: true, Working: 2},
		{Known: true, Working: 3, Queued: 4},
		{Known: true, Queued: 5},
		{Known: true, Paused: true},
		{Known: true, Working: 1, Paused: true},
		{Known: true, Working: 2, Queued: 7, Paused: true},
		{Known: true},
		{Working: 8, Queued: 6, Paused: true}, // stale values must not render
		{Known: true, Working: 9},
	}
	for _, dark := range []bool{false, true} {
		for _, width := range []int{200, 340, 500} {
			t.Run(fmt.Sprintf("%v/%d", dark, width), func(t *testing.T) {
				a := &App{}
				p := theme.For(dark)
				clicked := -1
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(p.UI())
					ui.Column(c).FillWidth().FillHeight().Background(p.Sidebar).Children(func() {
						for i, title := range titles {
							room := api.BotRoom{Title: title, ThreadID: fmt.Sprint(i), Members: make([]api.BotRoomMember, 10)}
							row := a.sbBotRoomRow(c, p, &room, i == 1, statuses[i])
							if row.Clicked() {
								clicked = i
							}
						}
					})
				}, width, 300)
				tt.SetDark(dark)
				for range 40 {
					tt.Advance(16 * time.Millisecond)
				}
				contained := func(row, child ui.Rect) bool {
					return child.W > 0 && child.H > 0 && child.X >= row.X && child.Y >= row.Y && child.X+child.W <= row.X+row.W+.5 && child.Y+child.H <= row.Y+row.H+.5
				}
				within := func(row ui.Rect, label string) (ui.Rect, bool) {
					for _, r := range tt.FindAll(label) {
						if contained(row, r) {
							return r, true
						}
					}
					return ui.Rect{}, false
				}
				for i, title := range titles {
					rs := tt.FindAll(title)
					if len(rs) < 2 || rs[0].H != 28 || !contained(rs[0], rs[1]) || rs[1].W < 15 {
						t.Fatalf("room %d title/row clipped: %+v", i, rs)
					}
					if _, ok := within(rs[0], "10"); !ok {
						t.Errorf("room %d lost member count", i)
					}
				}
				for _, want := range []struct {
					i     int
					label string
				}{{0, "2"}, {1, "3"}, {1, "4"}, {2, "5"}, {4, "1"}, {5, "2"}, {5, "7"}, {6, "0"}, {7, "Unknown"}, {8, "9"}} {
					row, _ := tt.Find(titles[want.i])
					if _, ok := within(row, want.label); !ok {
						t.Errorf("room %d missing/overflowing %q", want.i, want.label)
					}
				}
				row, _ := tt.Find(titles[7])
				for _, hidden := range []string{"8", "6", "0"} {
					if _, ok := within(row, hidden); ok {
						t.Errorf("unknown room displayed runtime %s", hidden)
					}
				}
				if tt.SceneBackdropEffects() != 0 {
					t.Error("room row introduced a backdrop-reading effect")
				}
				if tt.FramePending() {
					t.Error("settled static rows request another frame")
				}
				// Optional actual renderer capture, no user data.
				if dir := os.Getenv("TORI_ROOM_SHOTS"); dir != "" {
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("rooms-%v-%d.png", dark, width)))
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(f, tt.Image()); err != nil {
						_ = f.Close()
						t.Fatal(err)
					}
					if err := f.Close(); err != nil {
						t.Fatal(err)
					}
				}
				// The badge is not a nested button: click its visible number
				// and retain the parent row's navigation and focus.
				first, _ := tt.Find(titles[0])
				r, _ := within(first, "2")
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				if clicked != 0 {
					t.Errorf("badge interrupted room action: %d", clicked)
				}
			})
		}
	}
}

func TestToriRoomSidebarLabelsAndContrast(t *testing.T) {
	prev := i18n.Tag()
	t.Cleanup(func() { i18n.SetLanguage(prev) })
	for _, lang := range []string{"en", "ja", "zh", "zh-TW", "ru", "ko", "vi", "tr"} {
		i18n.SetLanguage(lang)
		known := roomSidebarStatusLabel(10, roomSidebarStatus{Known: true, Working: 2, Queued: 5, Paused: true})
		for _, label := range []string{i18n.T("settings.bots.members", "Members") + ": 10", i18n.T("lead.nWorking", "{{count}} working", "count", 2), i18n.T("chat.crew.queued", "Queued") + " (5)", i18n.T("settings.bots.paused", "Paused")} {
			if !strings.Contains(known, label) {
				t.Errorf("%s missing %q from %q", lang, label, known)
			}
		}
		unknown := roomSidebarStatusLabel(10, roomSidebarStatus{Working: 2, Queued: 5, Paused: true})
		if !strings.Contains(unknown, i18n.T("artifactsUi.unknownStatus", "Unknown")) || strings.Contains(unknown, i18n.T("settings.bots.paused", "Paused")) || strings.Contains(unknown, "2") || strings.Contains(unknown, "5") {
			t.Errorf("%s unknown misrepresented: %q", lang, unknown)
		}
	}
	// Pair actual production badge colors; opaque contrasting fg/bg
	// retain legibility even over selected/hovered sidebar surfaces.
	lum := func(c ui.Color) float64 {
		lin := func(v uint8) float64 {
			s := float64(v) / 255
			if s <= .04045 {
				return s / 12.92
			}
			return math.Pow((s+.055)/1.055, 2.4)
		}
		return .2126*lin(c.R) + .7152*lin(c.G) + .0722*lin(c.B)
	}
	for _, p := range []*theme.Palette{theme.Light(), theme.Dark(), theme.SoftDark()} {
		for _, kind := range []string{"working", "queued", "neutral"} {
			ink, fill := roomSidebarBadgeColors(p, kind)
			hi, lo := max(lum(ink), lum(fill)), min(lum(ink), lum(fill))
			if ink.A != 255 || fill.A != 255 || (hi+.05)/(lo+.05) < 4.5 {
				t.Errorf("dark=%v %s badge contrast %.2f", p.Dark, kind, (hi+.05)/(lo+.05))
			}
		}
	}
}
