package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Raft is not available in independent Tori builds. Do not poll an old
// credential-bearing bridge, show a credential form, or change stored data.
func (a *App) chRaft(c *ui.Context, p *theme.Palette, _ *chState) {
	sGroup(c.Key("rf-agent"), p, "", func() {
		sRowOf(c.Key("rf-unavailable"), p, sRowSpec{
			title: i18n.T("settings.raft.unavailable", "Raft is unavailable in this independent Tori build."),
			desc:  i18n.T("settings.raft.unavailableDescription", "Existing settings are retained. No Raft connection is made."),
		})
	})
}
