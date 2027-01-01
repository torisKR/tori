// Package toritokenizer is the proposed independent Tori message FTS profile.
// It is not wired into existing Alma/Tori databases, writers, or search routes.
package toritokenizer

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const Profile = "tori-cjk-scalar-grams-v1:2d27c7f93b1bbe94af1bb8e0a62128ce8b2320dfea546ceded328f066ba91ebc"
const MaxIndexBytes = 1 << 20
const MaxQueryBytes = 4096
const MaxQueryTerms = 128

var (
	ErrInvalidUnicode = errors.New("invalid Unicode scalar input")
	ErrTooLarge       = errors.New("tokenizer input exceeds byte limit")
	ErrNUL            = errors.New("FTS input contains NUL")
	ErrEmptyQuery     = errors.New("empty literal FTS query")
	ErrQueryTerms     = errors.New("literal FTS query exceeds term limit")
	ErrMode           = errors.New("unknown literal FTS query mode")
)

type scalarRange struct{ lo, hi rune }

var east = [...]scalarRange{{0x3005, 0x3005}, {0x3007, 0x3007}, {0x3041, 0x3096}, {0x309d, 0x309f}, {0x30a1, 0x30fa}, {0x30fc, 0x30ff}, {0x31f0, 0x31ff}, {0x3400, 0x4dbf}, {0x4e00, 0x9fff}, {0xf900, 0xfaff}, {0xff66, 0xff9d}, {0x1b000, 0x1b16f}, {0x20000, 0x3347f}}
var hangul = [...]scalarRange{{0x1100, 0x11ff}, {0x3130, 0x318f}, {0xa960, 0xa97f}, {0xac00, 0xd7a3}, {0xd7b0, 0xd7ff}, {0xffa0, 0xffdc}}
var suffix = [...]scalarRange{{0x3099, 0x309a}, {0xfe00, 0xfe0f}, {0xff9e, 0xff9f}, {0xe0100, 0xe01ef}}

func within(cp rune, rs []scalarRange) bool {
	for _, r := range rs {
		if cp >= r.lo && cp <= r.hi {
			return true
		}
	}
	return false
}
func family(cp rune) int {
	// No classified base scalar is below U+1100. ASCII/Latin fast path.
	if cp < 0x1100 {
		return 0
	}
	if within(cp, east[:]) {
		return 1
	}
	if within(cp, hangul[:]) {
		return 2
	}
	return 0
}

// Tokenize performs the exact pinned scalar profile for bounded valid text.
// The byte limit is a separate admission policy, never truncation. At most
// two CJK units and one plain span are retained, with <=4x UTF-8 output bytes.
func Tokenize(text string) (string, error) {
	if err := validateBytes(text, MaxIndexBytes); err != nil {
		return "", err
	}
	return tokenizeValid(text), nil
}
func validateBytes(text string, max int) error {
	if len(text) > max {
		return ErrTooLarge
	}
	if !utf8.ValidString(text) {
		return ErrInvalidUnicode
	}
	return nil
}
func tokenizeValid(text string) string {
	type span struct{ start, end int }
	var prev, cur span
	havePrev, haveCur := false, false
	foundCJK := false
	runFamily, plainStart, plainEnd := 0, -1, 0
	var out strings.Builder
	// Most English/ASCII inputs emit a single unchanged span; allocate only
	// when needed, and let Builder grow geometrically for CJK output.
	emit := func(s string) {
		if out.Len() > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(s)
	}
	advance := func() {
		if !haveCur {
			return
		}
		if havePrev {
			emit(text[prev.start:prev.end])
			emit(text[prev.start:cur.end])
		}
		prev, havePrev = cur, true
		haveCur = false
	}
	flushRun := func() {
		advance()
		if havePrev {
			emit(text[prev.start:prev.end])
		}
		havePrev = false
		runFamily = 0
	}
	flushPlain := func() {
		if plainStart >= 0 {
			emit(text[plainStart:plainEnd])
			plainStart = -1
		}
	}
	for start, cp := range text {
		end := start + utf8.RuneLen(cp)
		f := family(cp)
		if f != 0 {
			if !foundCJK {
				out.Grow(len(text))
				foundCJK = true
			}
			flushPlain()
			if runFamily != 0 && f != runFamily {
				flushRun()
			} else {
				advance()
			}
			runFamily = f
			cur = span{start, end}
			haveCur = true
		} else if haveCur && within(cp, suffix[:]) {
			cur.end = end
		} else {
			flushRun()
			if plainStart < 0 {
				plainStart = start
			}
			plainEnd = end
		}
	}
	if !foundCJK {
		return text
	}
	flushRun()
	flushPlain()
	return out.String()
}

// PrepareIndex is a proposed FTS boundary: reject embedded NUL and oversize
// text before any write. A caller must report failure, never skip the message,
// truncate the derived index, or silently fall back to an old profile.
func PrepareIndex(text string) (string, error) {
	if err := validateBytes(text, MaxIndexBytes); err != nil {
		return "", err
	}
	if strings.IndexByte(text, 0) >= 0 {
		return "", ErrNUL
	}
	return tokenizeValid(text), nil
}

// Fixed ECMAScript whitespace set (including BOM, excluding NEL) rather than
// host Unicode properties, to split terms consistently in both languages.
func querySpace(r rune) bool {
	return r == 0x20 || r == 0xa0 || r == 0x1680 || (r >= 0x2000 && r <= 0x200a) || r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000 || r == 0xfeff || (r >= 0x9 && r <= 0xd)
}
func quoted(s string) string { return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\"" }

// LiteralMatch produces a value for a bound MATCH parameter, never SQL.
// "all" requires each emitted word/gram; "phrase" requires their emitted
// sequence under SQLite's tokenizer, NOT an exact literal raw-text substring.
// Punctuation-only may match no rows. Latin terms are whole terms, not prefixes.
func LiteralMatch(query, mode string) (string, error) {
	if mode != "all" && mode != "phrase" {
		return "", ErrMode
	}
	if err := validateBytes(query, MaxQueryBytes); err != nil {
		return "", err
	}
	if strings.IndexByte(query, 0) >= 0 {
		return "", ErrNUL
	}
	text := tokenizeValid(query)
	terms := strings.FieldsFunc(text, querySpace)
	if len(terms) == 0 {
		return "", ErrEmptyQuery
	}
	if len(terms) > MaxQueryTerms {
		return "", ErrQueryTerms
	}
	if mode == "phrase" {
		return quoted(text), nil
	}
	for i, t := range terms {
		terms[i] = quoted(t)
	}
	return strings.Join(terms, " AND "), nil
}
