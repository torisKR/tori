package torifts

import (
	"encoding/binary"
	"testing"
)

func windowsDotFixture(name string, next uint32) []byte {
	b := make([]byte, 80)
	binary.LittleEndian.PutUint32(b[:4], next)
	binary.LittleEndian.PutUint32(b[56:60], 0x10)
	binary.LittleEndian.PutUint32(b[60:64], uint32(2*len(name)))
	for i, c := range []byte(name) {
		b[68+2*i] = c
	}
	return b
}
func TestWindowsEmptyDirectoryRecordsStrict(t *testing.T) {
	first, last := windowsDotFixture(".", 80), windowsDotFixture("..", 0)
	if v, ok := windowsEmptyDirectoryRecords(append(first, last...), 0); !ok || v != 3 {
		t.Fatalf("valid exact dot records %d %v", v, ok)
	}
	if v, ok := windowsEmptyDirectoryRecords(last, 1); !ok || v != 3 {
		t.Fatalf("valid separate batch %d %v", v, ok)
	}
	for _, tc := range []struct {
		name  string
		raw   []byte
		prior uint8
	}{
		{"no record on reported success", make([]byte, 4096), 0},
		{"existing file", windowsDotFixture("a", 0), 0},
		{"existing folder", windowsDotFixture(".a", 0), 0},
		{"duplicate prior batch", windowsDotFixture(".", 0), 1},
		{"duplicate in batch", append(windowsDotFixture(".", 80), windowsDotFixture(".", 0)...), 0},
		{"trailing hidden record", append(windowsDotFixture(".", 0), windowsDotFixture("a", 0)...), 0},
		{"bad offset alignment", append(windowsDotFixture(".", 79), last...), 0},
		{"missing following record", windowsDotFixture(".", 80), 0},
		{"out-of-range offset", windowsDotFixture(".", ^uint32(0)), 0},
		{"truncated name", windowsDotFixture("..", 0)[:70], 0},
		{"unsupported aggregate state", last, 4},
		{"overlong buffer", make([]byte, 4097), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := windowsEmptyDirectoryRecords(tc.raw, tc.prior); ok {
				t.Fatal("ambiguous or nonempty accepted")
			}
		})
	}
	reparse := windowsDotFixture(".", 0)
	binary.LittleEndian.PutUint32(reparse[56:60], 0x410)
	if _, ok := windowsEmptyDirectoryRecords(reparse, 0); ok {
		t.Fatal("reparse accepted")
	}
	file := windowsDotFixture(".", 0)
	binary.LittleEndian.PutUint32(file[56:60], 0x20)
	if _, ok := windowsEmptyDirectoryRecords(file, 0); ok {
		t.Fatal("nondirectory dot accepted")
	}
	odd := windowsDotFixture("..", 0)
	binary.LittleEndian.PutUint32(odd[60:64], 3)
	if _, ok := windowsEmptyDirectoryRecords(odd, 0); ok {
		t.Fatal("odd byte length accepted")
	}
}
