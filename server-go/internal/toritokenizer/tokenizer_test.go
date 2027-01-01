package toritokenizer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

type vectorFixture struct {
	Profile      string
	Tokenization []struct{ Input, Expected string }
	Documents    []struct{ ID, Text string }
	Queries      []struct {
		Text, Mode string
		Expected   []string
	}
}

func vectors(t *testing.T) vectorFixture {
	t.Helper()
	b, err := os.ReadFile("../../../tests/tori-tokenizer/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var f vectorFixture
	if err = json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}
func TestProfileGolden(t *testing.T) {
	f := vectors(t)
	b, err := os.ReadFile("../../../docs/tori/tori-cjk-scalar-grams-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	if Profile != f.Profile || Profile != "tori-cjk-scalar-grams-v1:"+hex.EncodeToString(sum[:]) {
		t.Fatal("profile digest mismatch")
	}
	for _, v := range f.Tokenization {
		t.Run(v.Input, func(t *testing.T) {
			got, err := Tokenize(v.Input)
			if err != nil || got != v.Expected {
				t.Fatalf("got %q %v, want %q", got, err, v.Expected)
			}
		})
	}
}
func TestBoundedAdmission(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  error
	}{
		{string([]byte{0xed, 0xa0, 0x80}), ErrInvalidUnicode},
		{"x\x00y", ErrNUL},
		{strings.Repeat("a", MaxIndexBytes+1), ErrTooLarge},
		{strings.Repeat("中", MaxIndexBytes/3+1), ErrTooLarge},
	} {
		if result, err := PrepareIndex(tc.input); result != "" || !errors.Is(err, tc.want) {
			t.Fatalf("expected %v; got bytes %d err %v", tc.want, len(result), err)
		}
	}
	if got, err := Tokenize("x\x00y"); err != nil || got != "x\x00y" {
		t.Fatal("pure profile should preserve valid NUL scalar")
	}
	for _, tc := range []struct {
		query, mode string
		want        error
	}{
		{"", "all", ErrEmptyQuery}, {"\uFEFF \t", "phrase", ErrEmptyQuery}, {"x", "raw", ErrMode}, {"a\x00b", "all", ErrNUL},
		{strings.Repeat("a", MaxQueryBytes+1), "all", ErrTooLarge}, {strings.Repeat("中", 65), "all", ErrQueryTerms},
		{strings.Repeat("x ", MaxQueryTerms+1), "phrase", ErrQueryTerms}, {string([]byte{0xff}), "all", ErrInvalidUnicode},
	} {
		if result, err := LiteralMatch(tc.query, tc.mode); result != "" || !errors.Is(err, tc.want) {
			t.Fatalf("expected %v; got bytes %d err %v", tc.want, len(result), err)
		}
	}
	a := strings.Repeat("x", MaxIndexBytes)
	if got, err := PrepareIndex(a); err != nil || got != a {
		t.Fatal("exact byte boundary failed")
	}
	for _, text := range []string{strings.Repeat("中", MaxIndexBytes/3), strings.Repeat("𠮷", MaxIndexBytes/4), "葛" + strings.Repeat("\U000E0100", MaxIndexBytes/4-2) + "城", strings.Repeat("한A", MaxIndexBytes/4)} {
		got, err := PrepareIndex(text)
		if err != nil || len(got) > 4*len(text) {
			t.Fatalf("bounded output %d→%d %v", len(text), len(got), err)
		}
	}
}
func TestLiteralQuery(t *testing.T) {
	for _, tc := range []struct{ input, mode, want string }{
		{"foo\"bar 東京", "all", "\"foo\"\"bar\" AND \"東\" AND \"東京\" AND \"京\""},
		{"foo\"bar 東京", "phrase", "\"foo\"\"bar  東 東京 京\""},
		{"x\u0085y\uFEFFz", "all", "\"x\u0085y\" AND \"z\""},
		{"AND OR NOT*", "all", "\"AND\" AND \"OR\" AND \"NOT*\""},
	} {
		got, err := LiteralMatch(tc.input, tc.mode)
		if err != nil || got != tc.want {
			t.Fatalf("got %q %v want %q", got, err, tc.want)
		}
	}
}
func BenchmarkTokenize(b *testing.B) {
	for _, tc := range []struct{ name, text string }{
		{"Latin100KiB", strings.Repeat("original ASCII fixture ", 4655)},
		{"Han100KiB", strings.Repeat("開發", 17066)},
		{"Mixed100KiB", strings.Repeat("API 東京駅 한글 ", 5120)},
		{"Modifier100KiB", "葛" + strings.Repeat("\U000E0100", 25600) + "城"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(tc.text)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := Tokenize(tc.text); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
