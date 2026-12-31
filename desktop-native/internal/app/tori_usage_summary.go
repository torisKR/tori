package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/theme"
)

// toriUsageMetric keeps a stable identity independent of the displayed locale.
type toriUsageMetric struct {
	id, label, value string
}

// toriUsageSummaryView shows the Usage page's existing formatted values only.
// All metrics share a wrapping row, so the actual card's layout (not window
// width or previous-frame bounds) chooses how many fit. The fixed-size set
// requires no layout state, background requests, animations or custom assets.
func toriUsageSummaryView(c *ui.Context, p *theme.Palette, card ui.Element, padX, padY float32, label, value, note string, metrics []toriUsageMetric) {
	card.Children(func() {
		ui.Column(c.Key("total")).Padding(padY, padX).Gap(4).MinWidth(0).Children(func() {
			ui.Row(c.Key("caption")).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c.Key("accent")).Size(3, 13).Radius(1.5).Background(p.Primary).Shrink(0)
				ui.Text(c.Key("label"), label).FontSize(12).FontWeight(500).LineHeight(1.4).
					TextColor(p.CardForeground).MinWidth(0).Shrink(1)
			})
			ui.Text(c.Key("cost"), value).FontSize(26).FontWeight(600).FontFeatures("tnum").LineHeight(1.25).
				TextColor(p.CardForeground).MinWidth(0)
			if note != "" {
				ui.Text(c.Key("note"), note).FontSize(11).LineHeight(15.5 / 11).
					TextColor(p.CardForeground).MinWidth(0)
			}
		})
		ui.Box(c.Key("rule")).Height(1).Shrink(0).Background(p.Border.Alpha(.6))
		ui.Row(c.Key("metrics")).FillWidth().Padding(padY, padX).Wrap().Gap(8).Children(func() {
			for _, m := range metrics {
				ui.Column(c.Key(m.id)).Basis(132).Grow(1).MinWidth(0).MaxWidthPercent(100).
					Radius(8).Border(1, p.Border).Padding(8).Gap(4).Children(func() {
					ui.Text(c.Key("label"), m.label).FontSize(12).LineHeight(1.4).
						TextColor(p.CardForeground).MinWidth(0).Shrink(1)
					ui.Text(c.Key("value"), m.value).FontSize(17).FontWeight(600).FontFeatures("tnum").LineHeight(1.3).
						TextColor(p.CardForeground).MinWidth(0).Shrink(1)
				})
			}
		})
	})
}
