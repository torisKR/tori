package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/toriupdate"
)

func TestToriReleaseAboutManualOnly(t *testing.T) {
	prevLang := i18n.Language()
	i18n.SetLanguage("en")
	defer i18n.SetLanguage(prevLang)
	prior := toriReleaseCheck
	defer func() { toriReleaseCheck = prior }()
	priorLegacy := aboutUpdatesEnabled
	aboutUpdatesEnabled = pkgUpdatesEnabled
	defer func() { aboutUpdatesEnabled = priorLegacy }()
	var calls atomic.Int32
	started := make(chan struct{}, 1)
	finish := make(chan struct{})
	toriReleaseCheck = func(ctx context.Context, _ toriupdate.Result) toriupdate.Result {
		calls.Add(1)
		started <- struct{}{}
		select {
		case <-finish:
			return toriupdate.Result{Status: toriupdate.SignedCandidate, Version: "2.3.4"}
		case <-ctx.Done():
			return toriupdate.Result{Status: toriupdate.VerificationFailed}
		}
	}
	a := New()
	defer a.cancel()
	posts := make(chan func(), 128)
	a.post = func(fn func()) { posts <- fn }
	a.settingsTree = map[string]any{"general": map[string]any{"theme": "light"}}
	a.themeSetting = "light"
	a.showSettings("about", "")
	tt := ui.NewTester(a.SettingsView, 980, 1500)
	frame := func() {
		for {
			select {
			case fn := <-posts:
				fn()
			default:
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
				return
			}
		}
	}
	for i := 0; i < 10; i++ {
		frame()
	}
	if calls.Load() != 0 {
		t.Fatal("About rendered with a network check")
	}
	if _, ok := tt.Find("Tori release check"); !ok {
		t.Fatal("Tori release row missing")
	}
	if _, ok := tt.Find("Manual stable releases only. Preview updates and installation are unavailable."); !ok {
		t.Fatal("channel/installation limitation missing")
	}
	if err := tt.Click("Check now"); err != nil {
		t.Fatal(err)
	}
	frame()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("manual click did not call checker")
	}
	st := &a.toriRelease
	// The Settings window may close/reopen and discard page-local state while
	// a manual check is in flight. The App-owned state still gates the check.
	a.sw = settingsWindow{}
	a.showSettings("about", "")
	a.toriReleaseManualCheck()
	for i := 0; i < 10; i++ {
		frame()
	}
	if calls.Load() != 1 {
		t.Fatal("concurrent release check")
	}
	close(finish)
	deadline := time.Now().Add(2 * time.Second)
	for st.checking && time.Now().Before(deadline) {
		frame()
		time.Sleep(time.Millisecond)
	}
	frame()
	if st.checking || st.result.Version != "2.3.4" {
		t.Fatalf("manual result absent: %+v", st)
	}
	if _, ok := tt.Find("Signed stable release metadata verified. Installer not verified; installation disabled. 2.3.4"); !ok {
		t.Fatal("metadata-only result missing")
	}
	for _, label := range []string{"Download now", "Restart now", "Download updates automatically", "Restart automatically after updating", "Every 30 minutes"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("inherited update control visible: %s", label)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("automatic second check")
	}
}
func TestToriReleaseLegacyLocalDisabled(t *testing.T) {
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if pkgUpdatesEnabled() || pkgNativeUpdater() != nil || updRestoreAuto() {
		t.Fatal("inherited release enabled")
	}
	if u, e := pkgCheck(context.Background()); u != nil || !errors.Is(e, mygo.ErrUpdatesDisabled) {
		t.Fatal("legacy update check available")
	}
	if e := (&pkgUpdate{}).Install(context.Background(), nil); !errors.Is(e, mygo.ErrUpdatesDisabled) {
		t.Fatal("legacy install available")
	}
	a := New()
	defer a.cancel()
	a.gd1ClientOnlyUpdater()
	a.k2UpdateHostStart(nil) // disabled before binding a listener or accessing the client
	a.cvUpdaterStart()
	if _, ok := k2UpdHosts.Load(a); ok {
		t.Fatal("inherited update listener state created")
	}
	if a.cvApp().updStarted || a.cvApp().updTimer != nil {
		t.Fatal("legacy update schedule started")
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if r := toriReleaseCheckInstalled(context.Background(), toriupdate.Result{}); r.Status != toriupdate.Unsupported || r.InstallReady() {
		t.Fatal("source preview offered update")
	}
}
func TestToriReleaseAllCatalogs(t *testing.T) {
	prior := i18n.Language()
	defer i18n.SetLanguage(prior)
	for _, lang := range []string{"en", "ko", "ja", "zh", "zh-TW", "ru", "tr", "vi"} {
		i18n.SetLanguage(lang)
		w := toriReleaseWords()
		if w != toriUpdateText[lang] {
			t.Fatalf("wrong locale %s: %s", lang, i18n.Catalog())
		}
		for _, status := range []toriupdate.Status{"", toriupdate.Unsupported, toriupdate.TrustUnavailable, toriupdate.InstalledIdentityUnavailable, toriupdate.VerificationFailed, toriupdate.SignedCandidate, toriupdate.Current} {
			if toriReleaseDescription(w, toriupdate.Result{Status: status, Version: "1.2.3"}) == "" {
				t.Fatalf("empty %s %s", lang, status)
			}
		}
	}
}
