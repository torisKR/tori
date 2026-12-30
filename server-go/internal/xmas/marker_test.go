package xmas

import "testing"

func TestStripLegacyMarker(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"plain text", "plain text"},
		{"<span christmas>hello", "hello"},
		{"<span christmas>hello<span christmas>", "hello"},
		{"<span other>hello", "<span other>hello"},
	} {
		if got := Strip(tc.input); got != tc.want {
			t.Fatalf("Strip(%q) = %q; want %q", tc.input, got, tc.want)
		}
	}
}
