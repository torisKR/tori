package app

// w3: the Settings window under the retro themes: the title band, the
// retro controls and frame over the default layout (the sections in a
// left column). w3TabSkins also colours worn chromes' tabs (tc_style.go).

import (
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// w3TabSkin is a retro tab's look, rest and active.
type w3TabSkin struct {
	stops, activeStops []ui.GradientStop
	active             ui.Color // a solid active ground, when activeStops is nil
	border, activeEdge ui.Color
	accent, accentIn   ui.Color // the hot top edge and the line under it
	fg                 ui.Color
	boldActive         bool
}

var w3TabSkins = map[string]*w3TabSkin{}

// w3SettingsBandH is the title band's height in the Settings window:
// XP's title bar is 29 tall (28 elsewhere), so what is under it starts at 26.
func w3SettingsBandH() float32 {
	if w3Cur.name == "winxp" {
		return 26
	}
	return 25
}

// w3SettingsStrip is the band's room over the page (the hidden header's
// place). The sections are in the left column, as under the default theme
// (Discord: Alex); the column keeps the same room over its search field.
func (a *App) w3SettingsStrip(c *ui.Context, p *theme.Palette) {
	if !w3On() {
		return
	}
	ui.Box(c.Key("w3-bandroom")).Height(w3SettingsBandH()).Shrink(0).DragWindow()
}

// w3SettingsChrome is the Settings window's band, titled "Settings", with
// the retro window controls, and the frame over it all.
func (a *App) w3SettingsChrome(c *ui.Context) {
	gwmSyncTrafficLights(a.sw.win, w3On(), gwmGOOS == "darwin") // the traffic lights; elsewhere its own, below
	a.n1SyncCorners()                                           // n1_wincorners.go: a change shows at once
	if !w3On() {
		p := a.palette(c)
		gwmWindowEdge(c, p, a.sw.win)
		if a.swControlsRoom() > 0 {
			ui.Row(c.Key("sw-ctl")).Absolute().Top(4.875 + (26-gwmCtlSize)/2).Right(6.5).AlignItems(ui.Center).Children(func() {
				gwmWindowControls(c, p, a.sw.win) // the main window's, in the theme's colors (Discord: Xylo)
			})
		}
		return
	}
	w3Band(c, i18n.T("settings.title", "Settings"))
	ui.Row(c.Key("w3-ctl")).Absolute().Top(2).Right(5).Height(26).AlignItems(ui.Center).Children(func() {
		gwmWin98Controls(c, w3Cur.name, a.sw.win)
	})
	w3Frame(c)
}

// swControlsRoom is the room the Settings window's own controls take at its
// top right: those of the main window, off macOS and the browser.
func (a *App) swControlsRoom() float32 {
	if gwmGOOS == "darwin" || webBuild || gwmHideWindowControls() {
		return 0
	}
	return 84.5
}
