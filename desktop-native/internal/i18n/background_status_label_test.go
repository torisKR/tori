package i18n

import (
	"fmt"
	"strings"
	"testing"
)

// msgPlural requests _other for Japanese and Chinese even at count 1.
// Keep both suffixes localized and the preexisting bare key available.
func TestBackgroundStatusNoticeLabels(t *testing.T) {
	const key = "chat.backgroundAgentsRunning"
	const one = "{{count}} agent still running in the background · continues automatically when it finishes"
	const other = "{{count}} agents still running in the background · continues automatically when they finish"
	previous := Tag()
	defer SetLanguage(previous)

	cases := []struct {
		language string
		suffix   string
		count    int
		want     string
	}{
		{"ja-JP", "_other", 1, "バックグラウンドで 1 個のエージェントが実行中 · 完了後に自動で続行"},
		{"ja-JP", "_other", 2, "バックグラウンドで 2 個のエージェントが実行中 · 完了後に自動で続行"},
		{"ja-JP", "_one", 1, "バックグラウンドで 1 個のエージェントが実行中 · 完了後に自動で続行"},
		{"ja-JP", "", 1, "バックグラウンドで 1 個のエージェントが実行中 · 完了後に自動で続行"},
		{"ja-JP", "", 2, "バックグラウンドで 2 個のエージェントが実行中 · 完了後に自動で続行"},
		{"zh-CN", "_other", 1, "后台 1 个 agent 运行中 · 完成后自动继续"},
		{"zh-CN", "_other", 2, "后台 2 个 agent 运行中 · 完成后自动继续"},
		{"zh-CN", "_one", 1, "后台 1 个 agent 运行中 · 完成后自动继续"},
		{"zh-CN", "", 1, "后台 1 个 agent 运行中 · 完成后自动继续"},
		{"zh-CN", "", 2, "后台 2 个 agent 运行中 · 完成后自动继续"},
		{"zh-TW", "_other", 1, "背景 1 個 agent 執行中 · 完成後自動繼續"},
		{"zh-TW", "_other", 2, "背景 2 個 agent 執行中 · 完成後自動繼續"},
		{"ko-KR", "_one", 1, "백그라운드에서 에이전트 1개가 아직 실행 중 · 끝나면 자동으로 계속해요"},
		{"ko-KR", "_other", 2, "백그라운드에서 에이전트 2개가 아직 실행 중 · 끝나면 자동으로 계속해요"},
		{"en-US", "_one", 1, "1 agent still running in the background · continues automatically when it finishes"},
		{"en-US", "_other", 2, "2 agents still running in the background · continues automatically when they finish"},
	}

	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%s/%d", tc.language, tc.suffix, tc.count), func(t *testing.T) {
			SetLanguage(tc.language)
			selected := key + tc.suffix
			value, ok := load(Catalog())[selected]
			if !ok || strings.Count(value, "{{count}}") != 1 {
				t.Errorf("catalog entry %q missing or has wrong count marker: %q", selected, value)
			}
			fallback := other
			if tc.suffix == "_one" {
				fallback = one
			}
			if got := T(selected, fallback, "count", tc.count); got != tc.want || strings.Contains(got, "{{") {
				t.Errorf("status notice = %q, want %q", got, tc.want)
			}
		})
	}
}
