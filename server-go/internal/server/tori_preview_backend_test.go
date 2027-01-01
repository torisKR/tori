package server

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/herdr"
	"github.com/yetone/alma/server-go/internal/hooks"
	"github.com/yetone/alma/server-go/internal/jsonx"
)

// All fixture paths are rooted in testing.TempDir. No real HOME or app data
// is consulted; no command, process, server, or application is started.
func toriPreviewHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("APPDATA", filepath.Join(home, "roaming"))
	t.Setenv("TORI_DATA_DIR", "")
	t.Setenv("ALMA_USER_DATA_DIR", "")
	t.Setenv("ALMA_DATA_DIR", "")
	t.Setenv("ALMA_NODE_APP_READY", "")
	t.Setenv(idleThreadHooksKill, "")
	t.Setenv(herdrSkillsKill, "")
	return home
}

func toriPreviewWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func toriPreviewAssertFile(t *testing.T, p, want string) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil || string(got) != want {
		t.Fatalf("fixture %s changed: %q, err=%v", p, got, err)
	}
}

func TestToriPreviewUserDataPrecedence(t *testing.T) {
	home := toriPreviewHome(t)
	data := filepath.Join(home, "explicit-data")
	tori := filepath.Join(home, "tori-only")
	almaUserData := filepath.Join(home, "old-alma-user-data")
	almaData := filepath.Join(home, "old-alma-data")
	t.Setenv("ALMA_USER_DATA_DIR", almaUserData)
	t.Setenv("ALMA_DATA_DIR", almaData)
	t.Setenv("TORI_DATA_DIR", tori)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	s := &Server{}
	s.cfg.DataDir = data
	if got, want := s.leadsFile(), filepath.Join(data, "leads", "leads.json"); got != want {
		t.Fatalf("leads path %q, want explicit %q", got, want)
	}
	if got, want := s.legionFile(), filepath.Join(data, "legion", "legion.json"); got != want {
		t.Fatalf("legion path %q, want explicit %q", got, want)
	}
	if got, want := userDataDir("", "leads"), filepath.Join(tori, "leads"); got != want {
		t.Fatalf("empty cfg fallback %q, want Tori override %q", got, want)
	}
	t.Setenv("TORI_DATA_DIR", "")
	defaultDir := filepath.Join(home, "config", "Tori")
	if runtime.GOOS == "darwin" {
		defaultDir = filepath.Join(home, "Library", "Application Support", "Tori")
	} else if runtime.GOOS == "windows" {
		defaultDir = filepath.Join(home, "roaming", "Tori")
	}
	if got, want := userDataDir("", "leads"), filepath.Join(defaultDir, "leads"); got != want {
		t.Fatalf("preview default %q, want %q (no ALMA override)", got, want)
	}
	// Non-preview behavior must remain unchanged: ALMA_USER_DATA_DIR wins
	// over an explicit cfg.DataDir, then ALMA_DATA_DIR remains fallback.
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	if runtime.GOOS == "linux" {
		t.Setenv("ALMA_DATA_DIR", "")
		t.Setenv("ALMA_USER_DATA_DIR", "")
		if got, want := userDataDir("", "leads"), filepath.Join(home, "data", "Tori", "leads"); got != want {
			t.Fatalf("normal headless default %q, want %q", got, want)
		}
		t.Setenv("ALMA_DATA_DIR", almaData)
		t.Setenv("ALMA_USER_DATA_DIR", almaUserData)
	}
	if got, want := userDataDir(data, "leads"), filepath.Join(almaUserData, "leads"); got != want {
		t.Fatalf("normal override %q, want %q", got, want)
	}
	t.Setenv("ALMA_USER_DATA_DIR", "")
	if got, want := userDataDir("", "leads"), filepath.Join(almaData, "leads"); got != want {
		t.Fatalf("normal fallback %q, want %q", got, want)
	}
}

func TestToriPreviewLegacyStoreAdoptionDisabled(t *testing.T) {
	home := toriPreviewHome(t)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	for _, tc := range []struct {
		name         string
		merge        func(into, from *jsonx.Object)
		old, current string
	}{
		{"leads", mergeLeads, `{"version":2,"leads":{"herdr:old":{"updatedAt":5}},"handoffs":[]}`, `{"version":2,"leads":{},"handoffs":[]}`},
		{"legion", mergeLegion, `{"version":1,"units":[{"id":"u1"}],"squads":[],"ops":[]}`, `{"version":1,"units":[],"squads":[],"ops":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := filepath.Join(home, ".config", "alma", tc.name, tc.name+".json")
			want := filepath.Join(home, "tori", tc.name, tc.name+".json")
			toriPreviewWrite(t, old, tc.old)
			toriPreviewWrite(t, want, tc.current)
			adoptConfigStore(want, tc.name, tc.merge)
			toriPreviewAssertFile(t, old, tc.old)
			toriPreviewAssertFile(t, want, tc.current)
			for _, p := range []string{old + ".moved", want + ".adopt.tmp"} {
				if _, err := os.Lstat(p); !os.IsNotExist(err) {
					t.Fatalf("unexpected adoption artifact %s: %v", p, err)
				}
			}
		})
	}
}

func TestToriPreviewLegacyStoreNormalAdoptionPreserved(t *testing.T) {
	home := toriPreviewHome(t)
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	old := filepath.Join(home, ".config", "alma", "leads", "leads.json")
	want := filepath.Join(home, "data", "leads", "leads.json")
	const body = `{"version":2,"leads":{"herdr:old":{"updatedAt":5}},"handoffs":[]}`
	toriPreviewWrite(t, old, body)
	adoptConfigStore(want, "leads", mergeLeads)
	if _, err := os.Stat(want); err != nil {
		t.Fatal("legacy migration was disabled in non-preview mode", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("legacy source was not moved", err)
	}
	toriPreviewAssertFile(t, old+".moved", body)
}

func TestToriPreviewAppReadySuppressed(t *testing.T) {
	home := toriPreviewHome(t)
	const body = `{"hooks":{"app.ready":[{"hooks":[{"command":"__synthetic_never_execute__"}]}]}}`
	p := filepath.Join(home, ".config", "alma", "hooks.json")
	toriPreviewWrite(t, p, body)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	for _, kill := range []string{"", "1"} {
		t.Setenv("ALMA_NODE_APP_READY", kill)
		s := &Server{nodeEnv: testHomeEnv(home)}
		st := s.appReadyPlan()
		// Important: stop before child env / fire in the RED baseline if
		// it would invoke the configured command. No subprocess is allowed.
		if len(st.rules) != 0 {
			t.Fatalf("preview parsed %d old hook rules, want none", len(st.rules))
		}
		if !s.appReadyInGo() {
			t.Fatal("preview left app.ready to Node")
		}
		if got := s.appReadyChildEnv(); !slices.Equal(got, []string{hooks.AppReadyEnv + "=1"}) {
			t.Fatalf("preview child skip marker=%v", got)
		}
		s.appReadyFire()
		called := false
		s.appReady.fire.Do(func() { called = true })
		if !called {
			t.Fatal("app.ready fire was entered in preview")
		}
	}
	toriPreviewAssertFile(t, p, body)
}

func TestToriPreviewAppReadyNormalPlanPreserved(t *testing.T) {
	home := toriPreviewHome(t)
	const body = `{"hooks":{"app.ready":[{"hooks":[{"command":"__synthetic_never_execute__"}]}]}}`
	toriPreviewWrite(t, filepath.Join(home, ".config", "alma", "hooks.json"), body)
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	s := &Server{nodeEnv: testHomeEnv(home)}
	st := s.appReadyPlan()
	if st.why != "" || len(st.rules) != 1 || !s.appReadyInGo() {
		t.Fatalf("normal plan rules=%d reason=%q", len(st.rules), st.why)
	}
	// A kill switch leaves this event to Node in the upstream mode only.
	t.Setenv("ALMA_NODE_APP_READY", "1")
	s = &Server{nodeEnv: testHomeEnv(home)}
	if s.appReadyInGo() || s.appReadyChildEnv() != nil {
		t.Fatal("normal app.ready kill switch changed")
	}
}

func TestToriPreviewBootNeedSkipsLegacyHooks(t *testing.T) {
	home := toriPreviewHome(t)
	// Malformed old config would normally wake Node at boot. Only plan/boot
	// eligibility is called here, so even RED can never execute a command.
	const body = `{malformed`
	p := filepath.Join(home, ".config", "alma", "hooks.json")
	toriPreviewWrite(t, p, body)
	db := g23DB(t)
	s := &Server{herdrRT: &herdr.Runtime{}, nodeEnv: testHomeEnv(home)}
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	t.Setenv("TORI_SOURCE_PREVIEW", "1")
	if got := s.bootNeedMore(context.Background(), db, now); got != "" {
		t.Fatalf("preview legacy hooks woke Node: %q", got)
	}
	called := false
	s.appReady.plan.Do(func() { called = true })
	if !called {
		t.Fatal("preview boot path consulted app.ready planning")
	}
	t.Setenv("TORI_SOURCE_PREVIEW", "")
	s = &Server{herdrRT: &herdr.Runtime{}, nodeEnv: testHomeEnv(home)}
	if got := s.bootNeedMore(context.Background(), db, now); got != "hooks.json app.ready" {
		t.Fatalf("non-preview legacy boot need %q, want app.ready", got)
	}
	toriPreviewAssertFile(t, p, body)
}
