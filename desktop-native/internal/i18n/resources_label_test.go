package i18n

import "testing"

// The resource trigger uses this key for both its accessible label and
// tooltip. Exercise the exact fallback it passes, including English, so a
// key missing from every catalog cannot hide behind locale parity.
func TestOutputsSourcesLabel(t *testing.T) {
	const key = "mz.outputsSources"
	const fallback = "Outputs & Sources"
	previous := Tag()
	defer SetLanguage(previous)

	cases := []struct {
		language string
		catalog  string
		want     string
	}{
		{"en-US", "en", "Outputs & Sources"},
		{"ko-KR", "ko", "결과물 및 출처"},
		{"ja-JP", "ja", "成果物とソース"},
		{"zh-CN", "zh", "产出与来源"},
		{"zh-TW", "zh-TW", "產出與來源"},
		{"ru-RU", "ru", "Результаты и источники"},
		{"vi-VN", "vi", "Đầu ra và nguồn"},
		{"tr-TR", "tr", "Çıktılar ve kaynaklar"},
	}
	if !Has(key) {
		t.Errorf("English catalog lacks %q", key)
	}
	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			SetLanguage(tc.language)
			if got := Catalog(); got != tc.catalog {
				t.Fatalf("catalog = %q, want %q", got, tc.catalog)
			}
			if _, ok := load(tc.catalog)[key]; !ok {
				t.Errorf("%s catalog lacks %q", tc.catalog, key)
			}
			if got := T(key, fallback); got != tc.want {
				t.Errorf("resource label = %q, want %q", got, tc.want)
			}
		})
	}
}
