// Source-only review fixture. No production filesystem operation or install API.
package windowsownership

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"path"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

type fixtureFile struct {
	path string
	size int64
	sha  string
}
type fixturePlan struct {
	dirs  map[string]map[string]bool // exact child name -> directory
	files map[string]fixtureFile
}

const maxFixtureFile = 64 * 1024

var leafName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)
var scratchName = regexp.MustCompile(`^tori-win-ownership-fixture-[0-9a-f]{32}$`)

func fixtureDigest(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func fixtureComponent(s string) bool {
	if !leafName.MatchString(s) || strings.HasSuffix(s, ".") {
		return false
	}
	stem := strings.ToUpper(strings.SplitN(s, ".", 2)[0])
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9' {
		return false
	}
	return true
}
func planFixture(rows []fixtureFile) (fixturePlan, bool) {
	p := fixturePlan{dirs: map[string]map[string]bool{".": {}}, files: map[string]fixtureFile{}}
	if len(rows) == 0 || len(rows) > 32 {
		return fixturePlan{}, false
	}
	for _, row := range rows {
		if !digest.MatchString(row.sha) || row.size <= 0 || row.size > maxFixtureFile || len(row.path) > 200 {
			return fixturePlan{}, false
		}
		parts := strings.Split(row.path, "/")
		if len(parts) > 5 {
			return fixturePlan{}, false
		}
		parent := "."
		for i, name := range parts {
			if !fixtureComponent(name) {
				return fixturePlan{}, false
			}
			dir := i < len(parts)-1
			for prior, isdir := range p.dirs[parent] {
				if strings.EqualFold(prior, name) && (prior != name || !dir || !isdir) {
					return fixturePlan{}, false
				}
			}
			p.dirs[parent][name] = dir
			parent = path.Join(parent, name)
			if dir {
				if p.dirs[parent] == nil {
					p.dirs[parent] = map[string]bool{}
				}
			} else {
				p.files[parent] = row
			}
		}
	}
	return p, true
}

// Exact DOS spelling solely for a freshly created fixture path. No aliases,
// UNC/device prefixes, parent traversal, streams or reserved names.
func fixtureRootParts(s string) (string, []string, bool) {
	if !utf8.ValidString(s) || len(s) < 8 || len(s) > 4096 || s[0] < 'A' || s[0] > 'Z' || s[1] != ':' || s[2] != '\\' || strings.Contains(s, "/") {
		return "", nil, false
	}
	parts := strings.Split(s[3:], `\`)
	if len(parts) < 3 || parts[len(parts)-1] != "payload" || !scratchName.MatchString(parts[len(parts)-2]) {
		return "", nil, false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || len(part) > 255 {
			return "", nil, false
		}
		for _, c := range part {
			if c < 32 || c == 127 || strings.ContainsRune(`<>:"|?*`, c) {
				return "", nil, false
			}
		}
		if strings.EqualFold(part, ".tori") || strings.EqualFold(part, ".alma") {
			return "", nil, false
		}
		stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		switch stem {
		case "TORI", "ALMA", "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return "", nil, false
		}
		if strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT") {
			suffix := []rune(stem[3:])
			if len(suffix) == 1 && strings.ContainsRune("123456789¹²³", suffix[0]) {
				return "", nil, false
			}
		}
	}
	return s[:3], parts, true
}

// FILE_STREAM_INFO, single unnamed data stream only. Exact fixture length,
// no chained named streams, no unchecked/ambiguous UTF16 stream names.
// The native caller uses a new zero-filled buffer and refuses errors.
func singleFixtureStream(raw []byte, size int64) bool {
	const name = "::$DATA"
	if len(raw) < 24+2*len(name) || binary.LittleEndian.Uint32(raw[:4]) != 0 || binary.LittleEndian.Uint32(raw[4:8]) != uint32(2*len(name)) || binary.LittleEndian.Uint64(raw[8:16]) != uint64(size) {
		return false
	}
	for i, c := range []byte(name) {
		if raw[24+2*i] != c || raw[25+2*i] != 0 {
			return false
		}
	}
	for _, b := range raw[24+2*len(name):] {
		if b != 0 {
			return false
		}
	}
	return true
}

type fixtureACE struct {
	who   string
	flags uint8
	mask  uint32
}

func exactFixtureACL(ownerMatches, present, protected, defaulted bool, dir bool, aces []fixtureACE) bool {
	if !ownerMatches || !present || !protected || defaulted || len(aces) != 3 {
		return false
	}
	const full uint32 = 0x001f01ff
	var flags uint8
	if dir {
		flags = 3
	}
	seen := map[string]bool{}
	for _, a := range aces {
		if (a.who != "owner" && a.who != "system" && a.who != "administrators") ||
			seen[a.who] || a.flags != flags || a.mask != full {
			return false
		}
		seen[a.who] = true
	}
	return seen["owner"] && seen["system"] && seen["administrators"]
}

func TestFixturePlanExactInventory(t *testing.T) {
	row := func(p string) fixtureFile { return fixtureFile{p, 1, fixtureDigest([]byte("x"))} }
	p, ok := planFixture([]fixtureFile{row("A.txt"), row("bin/B.dat"), row("bin/C.dat")})
	if !ok || len(p.files) != 3 || len(p.dirs) != 2 || !p.dirs["."]["bin"] || p.dirs["bin"]["B.dat"] {
		t.Fatal("valid fixture plan differs")
	}
	for _, paths := range [][]string{{"A.txt", "a.txt"}, {"A.txt", "A.txt"}, {"bin", "bin/C"}, {"bin/A", "BIN/B"}, {"../A"}, {"/A"}, {`C:\A`}, {"A.txt:stream"}, {"A."}, {"a//b"}, {"NUL.txt"}, {"COM1"}, {"a/b/c/d/e/f"}, {"a/.."}, {"A b"}} {
		var rows []fixtureFile
		for _, p := range paths {
			rows = append(rows, row(p))
		}
		if _, ok := planFixture(rows); ok {
			t.Fatalf("ambiguous input accepted: %q", paths)
		}
	}
}
func TestFixtureRootExactSpelling(t *testing.T) {
	good := `D:\a b\temp\tori-win-ownership-fixture-0123456789abcdef0123456789abcdef\payload`
	if _, _, ok := fixtureRootParts(good); !ok {
		t.Fatal("canonical scratch rejected")
	}
	for _, brand := range []string{".tori", ".Alma", ".TORI", ".ALMA"} {
		if _, _, ok := fixtureRootParts(strings.Replace(good, "temp", brand, 1)); ok {
			t.Error("dot-prefixed existing product root accepted")
		}
	}
	for _, s := range []string{`d:\a\tori-win-ownership-fixture-0123456789abcdef0123456789abcdef\payload`, `D:\a\Tori\tori-win-ownership-fixture-0123456789abcdef0123456789abcdef\payload`, `D:\a\..\tori-win-ownership-fixture-0123456789abcdef0123456789abcdef\payload`, `\\server\a\tori-win-ownership-fixture-0123456789abcdef0123456789abcdef\payload`, `D:\a\tori-win-ownership-fixture-0123456789abcdef0123456789abcdef\PAYLOAD`, `D:\a\other\payload`, `D:\a:stream\tori-win-ownership-fixture-0123456789abcdef0123456789abcdef\payload`} {
		if _, _, ok := fixtureRootParts(s); ok {
			t.Fatal("nonfixture path accepted")
		}
	}
}
func TestFixtureStreamExactlyOne(t *testing.T) {
	raw := make([]byte, 128)
	binary.LittleEndian.PutUint32(raw[4:8], 14)
	binary.LittleEndian.PutUint64(raw[8:16], 5)
	for i, b := range []byte("::$DATA") {
		raw[24+2*i] = b
	}
	if !singleFixtureStream(raw, 5) {
		t.Fatal("unnamed stream rejected")
	}
	for _, i := range []int{0, 4, 8, 24, 25, 127} {
		x := append([]byte(nil), raw...)
		x[i] ^= 1
		if singleFixtureStream(x, 5) {
			t.Fatal("ambiguous stream accepted")
		}
	}
}
func TestFixtureACLExactPolicy(t *testing.T) {
	for _, dir := range []bool{false, true} {
		var flags uint8
		if dir {
			flags = 3
		}
		const full uint32 = 0x001f01ff
		good := []fixtureACE{{"owner", flags, full}, {"system", flags, full}, {"administrators", flags, full}}
		if !exactFixtureACL(true, true, true, false, dir, good) ||
			!exactFixtureACL(true, true, true, false, dir, []fixtureACE{good[2], good[0], good[1]}) {
			t.Fatal("exact ACL refused")
		}
		badRows := [][]fixtureACE{
			nil, {good[0]}, {good[0], good[1]}, {good[0], good[2]},
			{good[1], good[2]}, {good[0], good[0], good[2]},
			{good[0], good[1], good[1]}, {good[0], good[2], good[2]},
			{good[0], good[1], good[2], good[2]},
			{good[0], good[1], {"other", flags, full}},
			{good[0], good[1], {"administrators", flags, 1}},
			{good[0], {"system", flags, 1}, good[2]},
			{{"owner", flags, 1}, good[1], good[2]},
			{{"owner", flags ^ 16, full}, good[1], good[2]},
			{good[0], good[1], {"administrators", flags ^ 16, full}},
			{{"owner", flags, 0x10000000}, good[1], good[2]},
		}
		for i, bad := range badRows {
			if exactFixtureACL(true, true, true, false, dir, bad) {
				t.Errorf("nonexact generated ACL accepted fixture=%d", i)
			}
		}
		if exactFixtureACL(true, true, false, false, dir, good) || exactFixtureACL(true, true, true, true, dir, good) || exactFixtureACL(false, true, true, false, dir, good) {
			t.Fatal("unknown owner/DACL accepted")
		}
	}
}
