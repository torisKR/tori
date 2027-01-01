package torifts

import "encoding/binary"

// The fgetattrlist request uses ONLY ATTR_CMN_RETURNED_ATTRS and
// ATTR_CMN_EXTENDED_SECURITY, no invalid-attribute packing. The exact
// little-endian record below explicitly contains Apple's no-ACL sentinel;
// an omitted attribute, empty ACL, null/ENOENT or malformed attrreference
// is not evidence of absence. Kept portable for synthetic parser tests.
// See Apple XNU sys/attr.h, sys/kauth.h and getattrlist(2).
const darwinCommonReturned uint32 = 0x80000000
const darwinCommonSecurity uint32 = 0x00400000
const darwinFileSecMagic uint32 = 0x012cc16d
const darwinFileSecNoACL uint32 = 0xffffffff

func explicitDarwinNoACL(raw []byte) bool {
	const (
		fixed = 4 + 20 + 8 // total-size + attribute_set_t + attrreference_t
		sec   = 44         // magic, owner GUID, group GUID, ACL count and flags
	)
	if len(raw) < fixed || len(raw) > 4096 {
		return false
	}
	n := int(binary.LittleEndian.Uint32(raw[:4]))
	// Require exact used-buffer layout and explicitly returned security data;
	// no implicit interpretation of missing or unsupported evidence.
	if n != fixed+sec || n > len(raw) {
		return false
	}
	raw = raw[:n]
	common := binary.LittleEndian.Uint32(raw[4:8])
	if common != darwinCommonReturned|darwinCommonSecurity {
		return false
	}
	for i := 8; i < 24; i += 4 {
		if binary.LittleEndian.Uint32(raw[i:i+4]) != 0 {
			return false
		}
	}
	offset := int32(binary.LittleEndian.Uint32(raw[24:28]))
	length := binary.LittleEndian.Uint32(raw[28:32])
	if offset != 8 || length != sec {
		return false
	}
	a := raw[fixed:]
	return binary.LittleEndian.Uint32(a[:4]) == darwinFileSecMagic &&
		binary.LittleEndian.Uint32(a[36:40]) == darwinFileSecNoACL &&
		binary.LittleEndian.Uint32(a[40:44]) == 0
}
