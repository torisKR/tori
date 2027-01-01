package torifts

import (
	"encoding/binary"
	"testing"
)

// Test-only classification of a repeated, descriptor-bound native query.
// These are diagnostic observations, not authorization or ACL contents.
func darwinACLRecordDiagnostic(raw []byte, rc int32) string {
	if rc != 0 {
		return "getattr-failed"
	}
	if len(raw) < 24 || len(raw) > 4096 {
		return "buffer-shape"
	}
	n := int(binary.LittleEndian.Uint32(raw[:4]))
	if n < 24 || n > len(raw) {
		return "record-size-unavailable"
	}
	raw = raw[:n]
	common := binary.LittleEndian.Uint32(raw[4:8])
	if common&darwinCommonReturned == 0 {
		return "returned-bitmap-missing"
	}
	if common&darwinCommonSecurity == 0 {
		return "security-attribute-omitted-ambiguous"
	}
	if common != darwinCommonReturned|darwinCommonSecurity {
		return "unexpected-returned-bits"
	}
	for i := 8; i < 24; i += 4 {
		if binary.LittleEndian.Uint32(raw[i:i+4]) != 0 {
			return "unexpected-returned-group"
		}
	}
	if len(raw) < 32 {
		return "attrref-short"
	}
	off, size := int32(binary.LittleEndian.Uint32(raw[24:28])), binary.LittleEndian.Uint32(raw[28:32])
	if size == 0 {
		return "empty-security-record-ambiguous"
	}
	if off != 8 || size < 44 || uint64(size)+32 != uint64(len(raw)) {
		return "attrref-shape"
	}
	data := raw[32:]
	if binary.LittleEndian.Uint32(data[:4]) != darwinFileSecMagic {
		return "filesec-magic-mismatch"
	}
	count, flags := binary.LittleEndian.Uint32(data[36:40]), binary.LittleEndian.Uint32(data[40:44])
	if flags != 0 {
		return "filesec-flags-present"
	}
	if count == darwinFileSecNoACL && size == 44 {
		return "explicit-no-acl-sentinel"
	}
	if count == 0 && size == 44 {
		return "explicit-zero-entry-acl"
	}
	if count > 0 && count != darwinFileSecNoACL && uint64(size) == 44+24*uint64(count) {
		return "acl-entries-present"
	}
	return "filesec-shape-unavailable"
}

func TestDarwinFixtureACLDiagnosticReasons(t *testing.T) {
	for _, tc := range []struct {
		off    int
		value  uint32
		reason string
	}{
		{4, darwinCommonReturned, "security-attribute-omitted-ambiguous"},
		{4, darwinCommonSecurity, "returned-bitmap-missing"},
		{0, 4097, "record-size-unavailable"},
		{24, 12, "attrref-shape"},
		{28, 0, "empty-security-record-ambiguous"},
		{32, 0, "filesec-magic-mismatch"},
		{68, 0, "explicit-zero-entry-acl"},
		{68, 1, "filesec-shape-unavailable"},
		{72, 1, "filesec-flags-present"},
	} {
		b := syntheticDarwinACL()
		binary.LittleEndian.PutUint32(b[tc.off:tc.off+4], tc.value)
		if got := darwinACLRecordDiagnostic(b, 0); got != tc.reason {
			t.Fatalf("reason %s wanted %s", got, tc.reason)
		}
		if explicitDarwinNoACL(b) {
			t.Fatal("diagnostic changed strict refusal")
		}
	}
	populated := append(syntheticDarwinACL(), make([]byte, 24)...)
	binary.LittleEndian.PutUint32(populated[:4], 100)
	binary.LittleEndian.PutUint32(populated[28:32], 68)
	binary.LittleEndian.PutUint32(populated[68:72], 1)
	if darwinACLRecordDiagnostic(populated, 0) != "acl-entries-present" || explicitDarwinNoACL(populated) {
		t.Fatal("populated diagnostics changed denial")
	}
	if darwinACLRecordDiagnostic(syntheticDarwinACL(), -1) != "getattr-failed" || darwinACLRecordDiagnostic(syntheticDarwinACL(), 0) != "explicit-no-acl-sentinel" {
		t.Fatal("diagnostic status mismatch")
	}
}
