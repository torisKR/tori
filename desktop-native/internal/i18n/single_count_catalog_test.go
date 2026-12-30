package i18n

import (
	"strings"
	"testing"
)

// The app requests explicit _one keys for count==1. These Japanese and
// Simplified Chinese labels must have the same grammatical content as
// their existing _other text at one, rather than fall through to English.
func TestJapaneseChineseSingleCountLabels(t *testing.T) {
	previous := Tag()
	defer SetLanguage(previous)

	keys := []string{
		"activity.phase.commands",
		"activity.phase.creates",
		"activity.phase.edits",
		"activity.phase.files",
		"activity.phase.places",
		"activity.phase.steps",
		"activity.toolsUsed",
		"chat.endResource.filesChanged",
		"herdr.chat.queued",
		"herdr.sidebar.panes",
		"herdr.steps.agent",
		"herdr.steps.command",
		"herdr.steps.edit",
		"herdr.steps.other",
		"herdr.steps.read",
		"herdr.steps.search",
		"herdr.steps.web",
		"herdr.subagent.calls",
		"team.messages.usedTools",
		"team.search.images",
		"team.search.results",
		"team.settings.membersOnline",
		"team.settings.posts",
	}

	literalOne := map[string]bool{
		"herdr.chat.queued":  true,
		"herdr.steps.search": true,
		"team.search.images": true,
	}

	for _, language := range []string{"ja-JP", "zh-CN"} {
		SetLanguage(language)
		for _, key := range keys {
			t.Run(language+"/"+key, func(t *testing.T) {
				cur := load(Catalog())
				other, ok := cur[key+"_other"]
				if !ok || other == "" {
					t.Fatalf("missing existing plural label %q", key)
				}
				want := other
				if literalOne[key] {
					want = strings.ReplaceAll(want, "{{count}}", "1")
				}
				if got, ok := cur[key+"_one"]; !ok || got != want {
					t.Errorf("singular catalog entry = %q (present=%v), want %q", got, ok, want)
				}
				args := []any{"count", 1, "query", "sample", "online", 1}
				localized := T(key+"_other", "", args...)
				if got := T(key+"_one", "", args...); got != localized || strings.Contains(got, "{{") {
					t.Errorf("single-count label = %q, want %q", got, localized)
				}
				if literalOne[key] {
					if got := T(key+"_one", ""); got != localized || strings.Contains(got, "{{") {
						t.Errorf("single-count label without count = %q, want %q", got, localized)
					}
				}
			})
		}
	}
}
