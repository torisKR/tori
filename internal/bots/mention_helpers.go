package bots

import (
	"strings"
	"unicode"
)

func isASCIIWordish(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ' ' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func findBareMention(lowerText, needle string, requireWordBounds bool) int {
	if needle == "" {
		return -1
	}
	searchFrom := 0
	for {
		rel := strings.Index(lowerText[searchFrom:], needle)
		if rel < 0 {
			return -1
		}
		idx := searchFrom + rel
		if !requireWordBounds {
			return idx
		}
		leadOK := idx == 0 || !isWordRune(lastRune(lowerText[:idx]))
		end := idx + len(needle)
		trailOK := end == len(lowerText) || !isWordRune(firstRune(lowerText[end:]))
		if leadOK && trailOK {
			return idx
		}
		searchFrom = idx + 1
	}
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func lastRune(s string) rune {
	var last rune
	for _, r := range s {
		last = r
	}
	return last
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}
