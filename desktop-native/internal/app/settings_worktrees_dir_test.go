package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Settings → Projects → Advanced → Worktree folder: the search finds it and
// opens the fold; the field shows the default; the picker's folder is saved
// as general.worktreesDir (X: @lingran7031).
func TestSettingsWorktreesDir(t *testing.T) {
	sh := newSettingsHarness(t, "general", 1200)
	sh.frames(20)
	sh.tt.Key(0, ui.KeySlash)
	sh.frames(2)
	sh.tt.Type("worktree folder")
	sh.frames(10)
	if len(sh.a.sw.srch.hits) == 0 || sh.a.sw.srch.hits[0].title != "Worktree folder" {
		t.Fatalf("hits for worktree folder: %q", sh.tt.Texts())
	}
	sh.tt.Key(0, ui.KeyEnter)
	sh.frames(10)
	if sh.a.sw.tab != "workspace" || a2Anc.id != "settings-workspace-worktrees-dir" {
		t.Fatalf("tab %q anchor %q", sh.a.sw.tab, a2Anc.id)
	}
	if !sh.tt.HasText("Worktree folder") {
		t.Fatalf("Advanced didn't open on the row: %q", sh.tt.Texts())
	}
	wtdShot(t, sh.tt, "settings-worktrees-dir")
	if def := sh.a.wsDirDefault("alma", "worktrees"); filepath.Base(def) != "worktrees" || !filepath.IsAbs(def) {
		t.Errorf("placeholder %q", def)
	}
	picked := filepath.Join(t.TempDir(), "big", "worktrees")
	d1HdsPickHook = func() string { return picked }
	t.Cleanup(func() { d1HdsPickHook = nil })
	before := sh.putCount()
	wtdPick(t, sh, "Worktree folder")
	if got := sh.a.sw.str(wsWorktreesDirPath); got != picked {
		t.Fatalf("setting %q, want %q", got, picked)
	}
	if got := sh.a.sw.str(wsChatsDirPath); got != "" {
		t.Fatalf("the chat folder is %q too", got)
	}
	wtdShot(t, sh.tt, "settings-worktrees-dir-picked")
	sh.waitPut(t, before+1)
	sh.mu.Lock()
	last := sh.puts[len(sh.puts)-1]
	sh.mu.Unlock()
	g, _ := last["general"].(map[string]any)
	if g["worktreesDir"] != picked {
		t.Errorf("saved %v", last)
	}
}

// Settings → Projects → Advanced → Chat folder: found by the search, its
// placeholder is ~/Documents/Alma, and the picker's folder is saved as
// general.sessionWorkspaceRoot (Discord: aLezy).
func TestSettingsChatsDir(t *testing.T) {
	sh := newSettingsHarness(t, "general", 1200)
	sh.frames(20)
	sh.tt.Key(0, ui.KeySlash)
	sh.frames(2)
	sh.tt.Type("chat folder")
	sh.frames(10)
	if len(sh.a.sw.srch.hits) == 0 || sh.a.sw.srch.hits[0].title != "Chat folder" {
		t.Fatalf("hits for chat folder: %q", sh.tt.Texts())
	}
	sh.tt.Key(0, ui.KeyEnter)
	sh.frames(10)
	if sh.a.sw.tab != "workspace" || a2Anc.id != "settings-workspace-chats-dir" || !sh.tt.HasText("Chat folder") {
		t.Fatalf("tab %q anchor %q: %q", sh.a.sw.tab, a2Anc.id, sh.tt.Texts())
	}
	if def := sh.a.wsDirDefault("Documents", "Alma"); !strings.HasSuffix(filepath.ToSlash(def), "/Documents/Alma") || !filepath.IsAbs(def) {
		t.Errorf("placeholder %q", def)
	}
	picked := filepath.Join(t.TempDir(), "big", "chats")
	d1HdsPickHook = func() string { return picked }
	t.Cleanup(func() { d1HdsPickHook = nil })
	before := sh.putCount()
	wtdPick(t, sh, "Chat folder")
	wtdShot(t, sh.tt, "settings-chats-dir-picked")
	sh.waitPut(t, before+1)
	sh.mu.Lock()
	last := sh.puts[len(sh.puts)-1]
	sh.mu.Unlock()
	g, _ := last["general"].(map[string]any)
	if g["sessionWorkspaceRoot"] != picked || g["worktreesDir"] != nil {
		t.Errorf("saved %v", last)
	}
}

// The modern Data page has a static unavailable row, with no control to
// invoke a legacy snapshot or open a cloud folder picker.
func TestSettingsCloudSyncUnavailable(t *testing.T) {
	prev := i18n.Language()
	i18n.SetLanguage("en")
	defer i18n.SetLanguage(prev)
	a := &App{}
	p := theme.For(false)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(p.UI())
		a.dataSCloudGroup(c, p)
	}, 900, 360)
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("Cloud sync is unavailable in this independent Tori build.") {
		t.Fatalf("unavailable notice absent: %q", tt.Texts())
	}
	for _, label := range []string{"Sync settings between computers", "Choose folder…", "Sync now"} {
		if tt.HasText(label) {
			t.Fatalf("legacy cloud control reachable: %q", label)
		}
	}
}

// wtdPick clicks the folder button of the row titled title.
func wtdPick(t *testing.T, sh *settingsHarness, title string) {
	t.Helper()
	rows, btns := sh.tt.FindAll(title), sh.tt.FindAll("Choose folder…")
	for _, row := range rows {
		mid := row.Y + row.H/2
		for _, r := range btns {
			if r.Y < mid && mid < r.Y+r.H {
				sh.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				sh.frames(3)
				return
			}
		}
	}
	t.Fatalf("no folder button beside %q at %v: %v", title, rows, btns)
}

// wtdShot writes the window to $ALMA_E2E_SHOTS/name.png, if set.
func wtdShot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("ALMA_E2E_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
