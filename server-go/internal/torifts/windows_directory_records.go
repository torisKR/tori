package torifts

import "encoding/binary"

// FILE_FULL_DIR_INFO is an eight-byte-aligned chain with a 68-byte
// fixed prefix. Only the literal "." and ".." directory entries can
// belong to an empty directory observation. No arbitrary filename is
// opened, decoded, logged, or retained. An independent native end of
// enumeration is required even after the final record in a batch.
func windowsEmptyDirectoryRecords(raw []byte, prior uint8) (uint8, bool) {
	if len(raw) < 70 || len(raw) > 4096 || prior > 3 {
		return 0, false
	}
	seen := prior
	for count := 0; count < 2; count++ {
		if len(raw) < 70 {
			return 0, false
		}
		next := binary.LittleEndian.Uint32(raw[:4])
		attrs := binary.LittleEndian.Uint32(raw[56:60])
		length := binary.LittleEndian.Uint32(raw[60:64])
		if attrs&0x10 == 0 || attrs&0x400 != 0 || length != 2 && length != 4 {
			return 0, false
		}
		end := 68 + int(length)
		if end > len(raw) || raw[68] != '.' || raw[69] != 0 {
			return 0, false
		}
		bit := uint8(1)
		if length == 4 {
			if raw[70] != '.' || raw[71] != 0 {
				return 0, false
			}
			bit = 2
		}
		if seen&bit != 0 {
			return 0, false
		}
		seen |= bit
		if next == 0 {
			// Buffer freshly zeroed before every call. Refuse a hidden
			// trailing record/payload rather than accept ambiguous metadata.
			for _, b := range raw[end:] {
				if b != 0 {
					return 0, false
				}
			}
			return seen, true
		}
		if next%8 != 0 || next < uint32(end) || next > uint32(len(raw))-70 {
			return 0, false
		}
		for _, b := range raw[end:int(next)] {
			if b != 0 {
				return 0, false
			}
		}
		raw = raw[int(next):]
	}
	return 0, false
}
