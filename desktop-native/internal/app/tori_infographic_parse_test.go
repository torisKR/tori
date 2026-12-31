package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// These are original synthetic DSL strings, not a GUI or an agent response.
func TestToriInfographicParse(t *testing.T) {
	const invalid = "Invalid infographic syntax: expected \"infographic <template>\""
	for _, tc := range []struct {
		name string
		src  string
		want *igDoc
		err  string
	}{
		{name: "empty", err: invalid},
		{name: "only comments and whitespace", src: "\n\t # comment\r\n\r\n", err: invalid},
		{name: "missing template", src: "infographic  \n", err: invalid},
		{name: "invalid header", src: "# comment\n data abc\n", err: invalid},
		{name: "single line", src: "infographic list-grid", want: &igDoc{template: "list-grid"}},
		{name: "leading and trailing blank lines", src: "\n# comment\n\ninfographic list-grid\n\n", want: &igDoc{template: "list-grid"}},
		{name: "CRLF hierarchy and Unicode", src: "infographic list-grid\r\n  title 한글\r\n  desc 日本語\r\n  items\r\n    - label Plan\r\n      desc A \t\r\n      - label Nested\r\n        value 44%\r\n    - label Result\r\n      icon star\r\n", want: &igDoc{
			template: "list-grid", title: "한글", desc: "日本語",
			items: []*igItem{
				{label: "Plan", desc: "A", children: []*igItem{{label: "Nested", value: "44%"}}},
				{label: "Result", icon: "star"},
			},
		}},
		{name: "tabs dash only and no final newline", src: "infographic tree\n\titems\n\t\t-\n\t\t\tlabel A\n\t\t- label B\n\t\t\tunknown value", want: &igDoc{template: "tree", items: []*igItem{{label: "A"}, {label: "B"}}}},
		{name: "top level title remains ignored", src: "infographic list\ntitle ignored\n  title kept\n", want: &igDoc{template: "list", title: "kept"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := igParse(tc.src)
			if err != tc.err || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parse result = %#v, %q; want %#v, %q", got, err, tc.want, tc.err)
			}
		})
	}
}

func toriInfographicSyntheticDoc(n int) string {
	var b strings.Builder
	b.WriteString("infographic list-grid\n  title sample\n  desc synthetic\n  items\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "    - label Item %d\n      desc Long description\n      value %d%%\n      icon X\n", i, i%100)
	}
	return b.String()
}

func TestToriInfographicParseLarge(t *testing.T) {
	d, err := igParse(toriInfographicSyntheticDoc(512))
	if err != "" || d == nil || d.title != "sample" || d.desc != "synthetic" || len(d.items) != 512 {
		t.Fatalf("large synthetic document did not parse: %q", err)
	}
	for i, item := range d.items {
		want := igItem{label: fmt.Sprintf("Item %d", i), desc: "Long description", value: fmt.Sprintf("%d%%", i%100), icon: "X"}
		if !reflect.DeepEqual(*item, want) {
			t.Fatalf("item %d = %#v; want %#v", i, *item, want)
		}
	}
}

var toriInfographicBenchmarkDoc *igDoc
var toriInfographicBenchmarkError string

// Compare the exact same fixture and toolchain before and after a change.
// B/op measures parser allocation traffic, not whole-app RAM; timings can vary.
func BenchmarkToriInfographicParse(b *testing.B) {
	for _, n := range []int{8, 80, 512} {
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			src := toriInfographicSyntheticDoc(n)
			b.ReportAllocs()
			b.SetBytes(int64(len(src)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				toriInfographicBenchmarkDoc, toriInfographicBenchmarkError = igParse(src)
			}
		})
	}
}
