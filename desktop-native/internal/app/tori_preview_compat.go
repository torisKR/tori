package app

import (
	"sort"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// Independent source preview does not include the upstream audio bundles.
// These are optional presentation hooks; no file, player, timer or model is
// opened in their absence. Notifications and captures still complete.
func asPlayShutter(_ string)           {}
func asPrewarmShutter(_ string)        {}
func chatPlayDemo(_ string, _ float64) {}
func qwNtPlayChime()                   {}

// Seasonal effect is intentionally absent, including composer overlays.
const cvSnowPilingRounded = 0

func (a *App) cvSnowAccumulation(_ *ui.Context, _ *theme.Palette, _ string, _ int, _, _ float32, _ bool) {
}

// Keep the established local-storage behavior used by the team pane.
func cvLocalBool(key string, fallback bool) bool {
	raw, ok := cvLocalGet(key)
	if !ok {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

// Unlicensed artwork is not required for file-kind detection. An original,
// small generic page resolves every resource key and unknown file.
const toriMessagePage = `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 20 20"><path d="M4 2h7l5 5v11H4z" fill="#334155" stroke="#94a3b8" stroke-width="1.2" stroke-linejoin="round"/><path d="M11 2v5h5M6.5 10h7m-7 2.5h7m-7 2.5H11" fill="none" stroke="#e2e8f0" stroke-width="1.1" stroke-linecap="round"/></svg>`

var msgFileIconSVG = func() map[string]string {
	m := map[string]string{"file": toriMessagePage}
	for _, kind := range msgResourceKinds {
		m[kind.key] = toriMessagePage
	}
	for _, kind := range msgSpecialBasenames {
		m[kind] = toriMessagePage
	}
	return m
}()

// Keep factual provider IDs and labels from the classifier while omitting
// the upstream provider-brand SVG bundle. This is a generic service symbol,
// not a representation of any provider logo.
const toriProviderSymbol = `<rect x="4" y="4" width="16" height="16" rx="4" fill="none" stroke="currentColor" stroke-width="2"/><path d="M8 9h8v2H8zm0 4h8v2H8z" fill="currentColor"/>`

const provKimiPath = "M5 5H19V19H5ZM8 8V16H16V8Z"

var provBrandData = func() map[string][2]string {
	m := map[string][2]string{}
	for _, id := range provTypeBrand {
		m[id] = [2]string{"0 0 24 24", toriProviderSymbol}
	}
	return m
}()

var provBrandList = func() []provBrandMeta {
	items := make([]provBrandMeta, 0, len(provBrandData))
	for id := range provBrandData {
		items = append(items, provBrandMeta{id: id, title: id, group: "Providers"})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].id < items[j].id })
	return items
}()
