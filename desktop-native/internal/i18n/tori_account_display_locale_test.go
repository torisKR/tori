package i18n

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToriAccountDisplayCatalogs(t *testing.T) {
	keys := []string{
		"settings.general.accountPriorityLocal",
		"settings.general.accountPriorityOffline",
		"settings.general.accountPriorityDrag",
		"settings.general.accountPriorityUp",
		"settings.general.accountPriorityDown",
		"settings.general.accountPauseLocal",
		"settings.general.accountUnpauseLocal",
		"sidebar.quota.usage",
		"sidebar.quota.cached",
		"sidebar.quota.disconnected",
		"sidebar.quota.responseAt",
		"sidebar.quota.notReported",
		"sidebar.quota.kiroUnavailable",
		"sidebar.quota.resetUnknown",
		"herdr.launch.pausedAccount",
		"herdr.launch.chooseAccount",
		"herdr.launch.accountChoiceRequired",
	}
	read := func(lang string) map[string]string {
		t.Helper()
		raw, err := files.ReadFile("locales/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var tree map[string]any
		if err := json.Unmarshal(raw, &tree); err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		flatten("", tree, m)
		return m
	}
	en := read("en")
	old := Tag()
	t.Cleanup(func() { SetLanguage(old) })
	for _, lc := range []struct{ catalog, tag string }{
		{"en", "en-US"}, {"ko", "ko-KR"}, {"ja", "ja-JP"}, {"ru", "ru-RU"},
		{"tr", "tr-TR"}, {"vi", "vi-VN"}, {"zh", "zh-CN"}, {"zh-TW", "zh-Hant"},
	} {
		t.Run(lc.catalog, func(t *testing.T) {
			table := read(lc.catalog)
			SetLanguage(lc.tag)
			for _, key := range keys {
				want, ok := table[key]
				if !ok || strings.TrimSpace(want) == "" {
					t.Errorf("missing display label %s; actual lookup %q", key, T(key, "missing"))
					continue
				}
				if lc.catalog != "en" && want == en[key] {
					t.Errorf("English display text was copied into %s: %s", lc.catalog, key)
				}
				if got := T(key, "missing"); got != want {
					t.Errorf("localized lookup %s = %q, want %q", key, got, want)
				}
				n := strings.Count(en[key], "{{name}}")
				if strings.Count(want, "{{name}}") != n || strings.Count(want, "{{") != n {
					t.Errorf("name placeholder mismatch: %s", key)
				}
				const sample = "Sample A"
				if got := T(key, "missing", "name", sample); got != strings.ReplaceAll(want, "{{name}}", sample) {
					t.Errorf("localized interpolation mismatch: %s", key)
				}
			}
		})
	}
}
