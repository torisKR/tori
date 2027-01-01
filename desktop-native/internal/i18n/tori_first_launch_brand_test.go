package i18n

import (
	"strings"
	"testing"
)

// Tori owns these visible app/startup labels. The upstream attribution,
// identity/service paths and user-configured persona are not this copy.
func TestToriFirstLaunchOwnedBrand(t *testing.T) {
	previous := Tag()
	defer SetLanguage(previous)
	keys := []string{
		"app.name", "main.heroSubtitle", "chat.serverStarting",
		"chat.serverDidNotStart", "chat.serverNotAnswering",
		"chat.notConnectedYet", "chat.loadTimedOut", "chat.loadNoServer",
	}
	for _, language := range []string{"en-US", "ko-KR", "ja-JP", "zh-CN", "zh-TW", "ru-RU", "tr-TR", "vi-VN"} {
		t.Run(language, func(t *testing.T) {
			SetLanguage(language)
			for _, key := range keys {
				own, ok := load(Catalog())[key]
				got := T(key, "unexpected missing catalog value")
				if !ok || got != own || !strings.Contains(got, "Tori") || strings.Contains(got, "Alma") {
					t.Errorf("%s: first-launch copy uses wrong app identity: %q", key, got)
				}
				if key == "app.name" && got != "Tori" {
					t.Errorf("app name: %q", got)
				}
			}
		})
	}
}
