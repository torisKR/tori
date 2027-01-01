package torifts

import (
	"encoding/binary"
	"testing"
)

func syntheticDarwinACL() []byte {
	b := make([]byte, 76)
	binary.LittleEndian.PutUint32(b[:4], 76)
	binary.LittleEndian.PutUint32(b[4:8], darwinCommonReturned|darwinCommonSecurity)
	binary.LittleEndian.PutUint32(b[24:28], 8)
	binary.LittleEndian.PutUint32(b[28:32], 44)
	binary.LittleEndian.PutUint32(b[32:36], darwinFileSecMagic)
	binary.LittleEndian.PutUint32(b[68:72], darwinFileSecNoACL)
	return b
}
func TestDarwinExplicitACLRecordPolicy(t *testing.T) {
	positive := syntheticDarwinACL()
	if !explicitDarwinNoACL(positive) || !explicitDarwinNoACL(append(positive, make([]byte, 100)...)) {
		t.Fatal("exact bounded explicit noACL record refused")
	}
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{
		{"missing returned attribute", 4, darwinCommonReturned}, {"missing returned-set bit", 4, darwinCommonSecurity},
		{"unknown returned bits", 4, darwinCommonReturned | darwinCommonSecurity | 1}, {"unrequested group", 8, 1},
		{"truncated total", 0, 32}, {"oversized total", 0, 4097}, {"negative offset", 24, 0xffffffff},
		{"noncanonical offset", 24, 12}, {"truncated length", 28, 40}, {"excess length", 28, 68},
		{"wrong magic", 32, 0}, {"empty ACL not noACL", 68, 0}, {"populated ACL", 68, 1}, {"unreviewed ACL flags", 72, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := syntheticDarwinACL()
			binary.LittleEndian.PutUint32(b[tc.offset:tc.offset+4], tc.value)
			if explicitDarwinNoACL(b) {
				t.Fatal("ambiguous ACL proof accepted")
			}
		})
	}
	for _, n := range []int{0, 3, 24, 31, 75} {
		if explicitDarwinNoACL(positive[:n]) {
			t.Fatal("truncated ACL accepted")
		}
	}
	if explicitDarwinNoACL(make([]byte, 4097)) {
		t.Fatal("oversized allocation accepted")
	}
}
