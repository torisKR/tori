package i18n

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToriKiroQuotaCatalogs(t *testing.T) {
	keys := []string{"sidebar.quota.reportedByServer", "sidebar.quota.pairedUnavailable", "sidebar.quota.kiroTerminalReported", "sidebar.quota.kiroTerminalUnknown"}
	old := Tag()
	t.Cleanup(func() { SetLanguage(old) })
	var defaults map[string]string
	for _, lc := range []struct{ catalog, tag string }{
		{"en", "en-US"}, {"ko", "ko-KR"}, {"ja", "ja-JP"}, {"ru", "ru-RU"},
		{"tr", "tr-TR"}, {"vi", "vi-VN"}, {"zh", "zh-CN"}, {"zh-TW", "zh-Hant"},
	} {
		t.Run(lc.catalog, func(t *testing.T) {
			raw, err := files.ReadFile("locales/" + lc.catalog + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var tree map[string]any
			if err := json.Unmarshal(raw, &tree); err != nil {
				t.Fatal(err)
			}
			table := map[string]string{}
			flatten("", tree, table)
			if lc.catalog == "en" {
				defaults = table
			}
			SetLanguage(lc.tag)
			for _, key := range keys {
				want := table[key]
				if strings.TrimSpace(want) == "" || lc.catalog != "en" && want == defaults[key] {
					t.Errorf("missing or untranslated label: %s", key)
				}
				n := 0
				if key == "sidebar.quota.kiroTerminalReported" {
					n = 1
				}
				if strings.Count(want, "{{count}}") != n || strings.Count(want, "{{") != n {
					t.Errorf("count placeholder mismatch: %s", key)
				}
				if got := T(key, "missing", "count", 2); got != strings.ReplaceAll(want, "{{count}}", "2") {
					t.Errorf("localized lookup %s = %q, want %q", key, got, want)
				}
			}
		})
	}
}
