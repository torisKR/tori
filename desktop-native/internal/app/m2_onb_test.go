package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// The original audio-choice timing test becomes a regression test for the
// static, silent first-launch screen. It still verifies the transition into
// the existing permissions step (rather than skipping onboarding).
func TestToriWelcomeStartsWithoutMedia(t *testing.T) {
	prevLang := i18n.Tag()
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage(prevLang) })
	a := c3OnbSetup(t, map[string]any{})
	a.cvShowOnboarding()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c.Key("m2-under")).Fill()
		a.cvOnboardingOverlay(c)
	}, 1280, 820)
	tt.Frame()
	if _, ok := tt.Find("Start now"); !ok {
		t.Fatal("local start action is not immediately available")
	}
	if _, ok := tt.Find("Play with Sound"); ok {
		t.Fatal("upstream media choice was displayed")
	}
	a.cvOnbLoadMedia()
	o := &a.cvApp().onb
	if !o.muted || o.music != nil || o.video != nil || o.mediaLoad {
		t.Fatal("welcome can attempt to load onboarding media")
	}
	if err := tt.Click("Start now"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.visible || !a.pj().perm.shown {
		t.Fatal("welcome did not continue to the existing permissions step")
	}
}
