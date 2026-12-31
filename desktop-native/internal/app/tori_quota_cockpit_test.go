package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Drive the actual native popover with a synthetic server response. No
// provider, backend or network call is needed to exercise presentation.
func TestToriQuotaCockpitPresentation(t *testing.T) {
	prev := i18n.Language()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(prev) })
	now := time.Now()
	longName := strings.Repeat("Work Account ", 12)
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a := New()
			t.Cleanup(a.cancel)
			a.sb.quota.open = true
			a.sb.quota.read = true
			f := &quotaFrom{remote: true, label: "macbook", lastOK: now, at: now, kiroReported: 2,
				ask: func(context.Context, bool) (api.QuotaReply, bool, error) {
					t.Error("presentation started an unexpected request")
					return api.QuotaReply{}, false, nil
				},
				accounts: []api.QuotaAccount{{ID: "synthetic", Provider: "codex", Label: "Work", GatewayQuotaCard: api.GatewayQuotaCard{
					Name:    longName,
					Windows: []api.GatewayQuotaWindow{{Name: "Weekly", Used: 78, ResetsAt: now.Add(time.Hour).Format(time.RFC3339)}},
				}}},
			}
			p := theme.For(dark)
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(p.UI())
				ui.Column(c).FillWidth().FillHeight().Background(p.Background).Children(func() {
					ui.Box(c).Grow(1)
					ww, _ := c.Size()
					ui.Row(c).FillWidth().Height(32).Children(func() { a.quotaMarks(c, p, f, ww, 0) })
				})
			}, 360, 600)
			tt.SetDark(dark)
			for range 40 {
				tt.Advance(16 * time.Millisecond)
			}
			if !tt.HasText("macbook") || !tt.HasText("Reported by this server; may include other computers.") {
				t.Errorf("missing host or provenance: %q", tt.Texts())
			}
			if !tt.HasText("Last server response") {
				t.Errorf("fresh transport timestamp is not visible: %q", tt.Texts())
			}
			if !tt.HasText("Kiro terminal reported on this connection (2); login and usage unknown.") || !tt.HasText("22%") {
				t.Errorf("synthetic state lost: %q", tt.Texts())
			}
			if got := tt.SceneBackdropEffects(); got != 0 {
				t.Errorf("quota popover uses %d backdrop-reading effects", got)
			}
			if tt.FramePending() {
				t.Error("open settled cockpit requests another frame")
			}
			if r, ok := tt.Find(longName); !ok || r.X < 0 || r.X+r.W > 360 {
				t.Errorf("long account title is not contained: %+v found=%v", r, ok)
			}
			f.pending = true
			tt.Frame()
			if !tt.HasText("Loading") {
				t.Errorf("pending report has no loading marker: %q", tt.Texts())
			}
			f.pending = false
			f.failed = true
			tt.Frame()
			if !tt.HasText("Last reported values; current usage unknown") || !tt.HasText("22%") {
				t.Errorf("cached values lost their warning: %q", tt.Texts())
			}
			f.disconnected = true
			tt.Frame()
			if !tt.HasText("Computer disconnected; current usage unknown") || tt.HasText("Kiro terminal reported on this connection (2)") {
				t.Errorf("disconnect state misleading: %q", tt.Texts())
			}
			f.disconnected = false
			f.failed = false
			f.off = true
			tt.Frame()
			if tt.HasText("22%") || !tt.HasText("Usage is unavailable through this paired server; current usage unknown.") {
				t.Errorf("denied quota state misleading: %q", tt.Texts())
			}
			if !tt.HasText("Kiro terminal reported on this connection (2); login and usage unknown.") {
				t.Errorf("denied quota lost separate terminal evidence: %q", tt.Texts())
			}
			if tt.HasText("Last server response") {
				t.Error("denied route displayed old transport response")
			}
			f.off = false
			tt.SetSize(280, 600)
			for _, lang := range []string{"ko", "ja", "ru"} {
				i18n.SetLanguage(lang)
				tt.Frame()
				source := i18n.T("sidebar.quota.reportedByServer", "Reported by this server; may include other computers.")
				for _, label := range []string{longName, source, i18n.T("common.refresh", "Refresh")} {
					if r, ok := tt.Find(label); !ok || r.X < 0 || r.X+r.W > 280 {
						t.Errorf("%s narrow label not contained: %q %+v found=%v", lang, label, r, ok)
					}
				}
				figures := tt.FindAll("22%")
				if len(figures) < 2 {
					t.Errorf("%s narrow detail + footer percentages missing: %v", lang, figures)
				}
				for _, r := range figures {
					if r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > 280 || r.Y+r.H > 600 {
						t.Errorf("%s narrow percent not contained: %+v", lang, r)
					}
				}
			}
			i18n.SetLanguage("en")
			tt.Key(0, ui.KeyEscape)
			for range 30 {
				tt.Advance(16 * time.Millisecond)
			}
			if a.sb.quota.open || tt.HasText("Last server response") {
				t.Error("Escape did not close the quota panel")
			}
		})
	}
}
