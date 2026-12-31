package app

import (
	"context"
	_ "embed"
	"log"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// The tray (menu bar) icon: createTray in electron/main.ts.

var (
	//go:embed menus_assets/almaTrayTemplate@2x.png
	menusTrayTemplate []byte
	//go:embed menus_assets/almaTrayTemplateDark@2x.png
	menusTrayTemplateDark []byte
	//go:embed menus_assets/almaTray@2x.png
	menusTrayColor []byte
	//go:embed menus_assets/alma.png
	menusIconAlma []byte
	//go:embed menus_assets/alma-alt1.png
	menusIconAlt1 []byte
)

const (
	trayIconStyleOriginal   = "original"
	trayIconStyleMonochrome = "monochrome"
)

// menusTrayIcon chooses the tray PNG and whether the OS tints it as a
// template. macOS always uses the template; Linux always uses the two-tone
// portrait; Windows defaults to the two-tone portrait (almaTray@2x.png,
// readable on both dark and light taskbars without inverting the face into a
// white silhouette, Discord: Smb) and switches to the monochrome template when
// general.trayIconStyle is "monochrome".
//
// A template's ink is white on a dark bar, so the drawing for a light one
// would show there as a negative: a black face in white hair (X: @hyou_yhb).
// dark, mygo's Tray.Dark, picks the one drawn for it (scripts/tray_glyph.py).
func menusTrayIcon(goos, style string, dark bool) ([]byte, bool) {
	if goos == "darwin" || goos == "windows" && style == trayIconStyleMonochrome {
		if dark {
			return menusTrayTemplateDark, true
		}
		return menusTrayTemplate, true
	}
	return menusTrayColor, false
}

func normalizeTrayIconStyle(style string) string {
	if style == trayIconStyleMonochrome {
		return trayIconStyleMonochrome
	}
	return trayIconStyleOriginal
}

func (a *App) menusTrayStyle() string {
	v, _ := a.settingAt("general.trayIconStyle").(string)
	return normalizeTrayIconStyle(v)
}

// menusTray shows (createTray) or removes (destroyTray) the icon.
func (a *App) menusTray(show bool) {
	s := &a.menus.sys
	if !show {
		if s.tray != nil {
			a.menusRecorderRetire()
			s.tray.Destroy()
			s.tray = nil
			s.trayStyle, s.trayDark = "", false
		}
		return
	}
	if s.tray != nil || !a.menusLive() {
		return
	}
	style := a.menusTrayStyle()
	icon, template := menusTrayIcon(runtime.GOOS, style, false)
	t, err := mygo.NewTray(mygo.TrayOptions{ID: "alma", Icon: icon, IconIsTemplate: template, ToolTip: "Tori"})
	if err != nil {
		log.Printf("[Tray] %v", err)
		return
	}
	a.menusRecorderRetire()
	s.tray, s.trayMenu, s.trayStyle, s.trayDark = t, "", style, false
	// macOS says how dark the bar is a moment after the icon is in it, and
	// again as the system's appearance or the wallpaper turns.
	t.OnAppearanceChange(func() {
		a.update(func() {
			if s.tray == t {
				a.menusApplyTrayIcon(s.trayStyle)
			}
		})
	})
	a.menusApplyTrayIcon(style)
	// The double click (and Linux's activation) shows the window.
	t.OnClick(func() { a.update(a.menusShowWindow) })
	a.menusTrayMenu()
	go a.menusPollRecorderFor(t, a.client)
}

// menusApplyTrayIcon updates the live tray icon when general.trayIconStyle
// or the bar's appearance changes.
func (a *App) menusApplyTrayIcon(style string) {
	s := &a.menus.sys
	if s.tray == nil || !a.menusLive() {
		return
	}
	style = normalizeTrayIconStyle(style)
	dark := s.tray.Dark()
	if style == s.trayStyle && dark == s.trayDark {
		return
	}
	icon, template := menusTrayIcon(runtime.GOOS, style, dark)
	if err := s.tray.SetIcon(icon, template); err != nil {
		log.Printf("[Tray] SetIcon: %v", err)
		return
	}
	s.trayStyle, s.trayDark = style, dark
}

// menusTrayMenu rebuilds the menu when the recorder's state changed, so
// the labels ("Start recording" / "Stop recording") stay accurate.
func (a *App) menusTrayMenu() {
	s := &a.menus.sys
	if s.tray == nil || !a.menusLive() {
		return
	}
	on, store, canToggle := a.menusRecorderState()
	key := "idle"
	if on {
		key = "rec"
	}
	if store {
		key += "+store"
	}
	if canToggle {
		key += "+toggle"
	}
	if s.recAction != nil {
		key += "+changing"
	}
	// The language is part of the key: a switch in Settings rebuilds the
	// menu in the new language.
	key += "+" + i18n.Catalog()
	if key == s.trayMenu && s.trayMenuClient == a.client {
		return
	}
	s.trayMenu, s.trayMenuClient = key, a.client
	rec := i18n.T("tray.activityRecorder", "Activity Recorder")
	toggle := i18n.T("tray.startRecording", "Start recording")
	tip := "Tori"
	if on {
		recording := i18n.T("tray.recording", "recording")
		rec += " • " + recording
		toggle = i18n.T("tray.stopRecording", "Stop recording")
		tip = "Tori • " + recording
	}
	s.tray.SetToolTip(tip)
	s.tray.SetMenu(mygo.NewMenu(a.menusTrayItems(rec, toggle)))
}

// menusTrayItems is the tray's menu, in the current language.
func (a *App) menusTrayItems(rec, toggle string) []*mygo.MenuItem {
	s := &a.menus.sys
	tray, client := s.tray, a.client
	on, store, canToggle := a.menusRecorderState()
	if !canToggle {
		toggle = i18n.T("tray.recorderStatusUnknown", "Recorder status unavailable")
		if s.recAction != nil {
			toggle = i18n.T("common.loading", "Loading…")
		}
	}
	click := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.update(fn) }
	}
	return []*mygo.MenuItem{
		{Label: strings.ReplaceAll(i18n.T("tray.showApp", "Show Tori"), "Alma", "Tori"), Click: click(a.menusShowWindow)},
		{Label: i18n.T("tray.quickChat", "Quick Chat"), Click: click(a.qwQcShow)}, // qw_a3.go
		mygo.Separator(),
		{Label: rec, Submenu: []*mygo.MenuItem{
			{Label: toggle, Disabled: !canToggle, Click: click(func() { a.menusToggleRecording(tray, client, on) })},
			{Label: i18n.T("tray.showDigest", "Show recent activity digest"), Disabled: !store, Click: click(func() { a.menusDigest(tray, client) })},
			{Label: i18n.T("tray.recorderSettings", "Open recorder settings…"), Click: click(func() { a.showSettings("", "") })},
		}},
		mygo.Separator(),
		{Label: i18n.T("tray.settings", "Settings"), Click: click(func() { a.showSettings("", "") })},
		mygo.Separator(),
		{Label: strings.ReplaceAll(i18n.T("tray.quit", "Quit Tori"), "Alma", "Tori"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.menus.sys.quitting = true // isIntentionalQuit
			lcNoteQuit("tray-menu", nil)
			mygo.App.Quit()
		}},
	}
}

// menusTrayTicker is the 10s label refresh: the recorder's state from
// the backend.
func (a *App) menusTrayTicker() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		a.menusPollRecorder()
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
	}
}

// menusRecorderState is meaningful only for the currently visible tray and
// its current client. An unknown recorder status must not become a Start
// command: the activity recorder can capture screen activity.
func (a *App) menusRecorderState() (on, store, canToggle bool) {
	s := &a.menus.sys
	if s.tray == nil || a.client == nil || s.recTray != s.tray || s.recClient != a.client {
		return false, false, false
	}
	return s.recKnown && s.recOn, s.recStore, s.recKnown && s.recAction == nil
}

// menusRecorderCancelPoll is called only on the UI thread.
func (a *App) menusRecorderCancelPoll() {
	s := &a.menus.sys
	if s.recPoll != nil {
		s.recPoll.cancel()
		s.recPoll = nil
	}
}

// menusRecorderRetire forgets a removed tray's observations. An explicit
// recording action already in flight remains bound to its original client.
func (a *App) menusRecorderRetire() {
	s := &a.menus.sys
	a.menusRecorderCancelPoll()
	s.recTray, s.recClient, s.trayMenuClient = nil, nil, nil
	s.recOn, s.recKnown, s.recStore = false, false, false
}

// menusPollRecorder runs off the UI thread. With no tray there is no menu
// to update; do not retrieve activity status or a full rich digest.
func (a *App) menusPollRecorder() {
	a.menusPollRecorderFor(nil, nil)
}

// menusPollRecorderFor is also the immediate poll on show or after an
// explicit action. A non-nil expected tray binds it to that scope.
func (a *App) menusPollRecorderFor(tray *mygo.Tray, client *api.Client) {
	got := make(chan *menusRecorderPoll, 1)
	a.onUI(func() {
		s := &a.menus.sys
		cl := a.client
		if a.ctx.Err() != nil || s.tray == nil || cl == nil ||
			(tray != nil && (s.tray != tray || cl != client)) {
			got <- nil
			return
		}
		if p := s.recPoll; p != nil {
			if p.tray == s.tray && p.client == cl {
				got <- nil // one active request per scope
				return
			}
			a.menusRecorderCancelPoll()
		}
		if s.recTray != s.tray || s.recClient != cl {
			a.menusRecorderRetire()
			a.menusTrayMenu()
		}
		if s.recAction != nil && s.recAction.client == cl {
			got <- nil // the action will refresh when it settles
			return
		}
		ctx, cancel := context.WithCancel(a.ctx)
		p := &menusRecorderPoll{tray: s.tray, client: cl, ctx: ctx, cancel: cancel}
		s.recPoll = p
		got <- p
	})
	var p *menusRecorderPoll
	select {
	case p = <-got:
	case <-a.ctx.Done():
		return
	}
	if p == nil {
		return
	}
	defer p.cancel()
	if p.ctx.Err() != nil {
		return
	}
	on, known := false, false
	if running, err := p.client.ActivityRecorderRunning(p.ctx); err == nil {
		on, known = running, true
	}
	if p.ctx.Err() != nil {
		return
	}
	_, err := p.client.PalActivityDigest(p.ctx, 5, 1)
	store := err == nil
	if p.ctx.Err() != nil {
		return
	}
	a.onUI(func() {
		s := &a.menus.sys
		if s.recPoll != p {
			return
		}
		s.recPoll = nil
		if a.ctx.Err() != nil || s.tray != p.tray || a.client != p.client {
			return
		}
		changed := s.recTray != p.tray || s.recClient != p.client ||
			s.recOn != on || s.recKnown != known || s.recStore != store
		s.recTray, s.recClient = p.tray, p.client
		s.recOn, s.recKnown, s.recStore = on, known, store
		if changed {
			a.menusTrayMenu()
		}
		// Only the tray reads this state; no whole-window redraw is needed.
	})
}

// menusToggleRecording executes the action that was actually displayed.
// Do not turn a delayed Stop click into Start, switch to another backend,
// or let duplicate clicks overlap an in-flight screen recording action.
func (a *App) menusToggleRecording(tray *mygo.Tray, cl *api.Client, wasOn bool) {
	s := &a.menus.sys
	on, _, canToggle := a.menusRecorderState()
	if a.ctx.Err() != nil || tray == nil || s.tray != tray || a.client != cl || !canToggle || on != wasOn {
		return
	}
	action := &menusRecorderAction{tray: tray, client: cl}
	s.recAction = action
	a.menusRecorderCancelPoll()
	a.menusTrayMenu()
	go func() {
		var err error
		if wasOn {
			err = cl.ActivityRecorderStop(a.ctx)
		} else {
			err = cl.ActivityRecorderStart(a.ctx)
		}
		if err != nil {
			log.Printf("[Tray] toggle recording failed: %v", err)
		}
		a.onUI(func() {
			s := &a.menus.sys
			if a.ctx.Err() != nil || s.recAction != action {
				return
			}
			s.recAction = nil
			if a.client == cl {
				s.recKnown = false
				a.menusTrayMenu()
				if s.tray != nil {
					go a.menusPollRecorderFor(s.tray, cl)
				}
			} else {
				a.menusTrayMenu()
			}
		})
	}()
}

// menusDigest shows the last hour's digest in a message box.
func (a *App) menusDigest(tray *mygo.Tray, cl *api.Client) {
	_, store, _ := a.menusRecorderState()
	if a.ctx.Err() != nil || tray == nil || a.menus.sys.tray != tray || a.client != cl || !store {
		return
	}
	go func() {
		msg, err := cl.PalActivityDigest(a.ctx, 60, 6)
		if err != nil {
			log.Printf("[Tray] digest failed: %v", err)
			return
		}
		if msg == "" {
			msg = "No recent activity recorded yet."
		}
		a.onUI(func() {
			if a.ctx.Err() != nil || a.menus.sys.tray != tray || a.client != cl {
				return
			}
			go func() {
				_, _ = mygo.Dialog.Message(mygo.MessageOptions{
					Type: mygo.MessageInfo, Title: "Activity Digest", Message: "Recent activity", Detail: msg,
					Buttons: []string{"OK"},
				})
			}()
		})
	}()
}
