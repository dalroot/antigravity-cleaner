package patcher

import (
	"encoding/binary"
)

// fixupPEChecksum clears any stale Authenticode Certificate Table entry (DataDirectory[4])
// and recalculates the standard PE32/PE32+ CheckSum in the Optional Header.
// Returns the updated buffer (or unchanged if not a valid PE image).
func fixupPEChecksum(buf []byte) []byte {
	if len(buf) < 0x40 || buf[0] != 'M' || buf[1] != 'Z' {
		return buf
	}
	peOff := int(binary.LittleEndian.Uint32(buf[0x3c:0x40]))
	if peOff <= 0 || peOff+24 > len(buf) {
		return buf
	}
	if buf[peOff] != 'P' || buf[peOff+1] != 'E' || buf[peOff+2] != 0 || buf[peOff+3] != 0 {
		return buf
	}

	optOff := peOff + 24
	if optOff+68 > len(buf) {
		return buf
	}
	magic := binary.LittleEndian.Uint16(buf[optOff : optOff+2])

	// Zero stale Authenticode Security Directory (DataDirectory[4]) if present.
	// PE32: DataDirectory starts at optOff + 96 -> entry 4 at optOff + 128
	// PE32+: DataDirectory starts at optOff + 112 -> entry 4 at optOff + 144
	var secDirOff int
	switch magic {
	case 0x10b: // PE32
		secDirOff = optOff + 128
	case 0x20b: // PE32+
		secDirOff = optOff + 144
	default:
		return buf
	}
	if secDirOff+8 <= len(buf) {
		for i := 0; i < 8; i++ {
			buf[secDirOff+i] = 0
		}
	}

	// Zero CheckSum field (optOff + 64) before computing PE checksum.
	csumOff := optOff + 64
	binary.LittleEndian.PutUint32(buf[csumOff:csumOff+4], 0)

	csum := computePEChecksum(buf)
	binary.LittleEndian.PutUint32(buf[csumOff:csumOff+4], csum)
	return buf
}

// computePEChecksum implements the standard Windows MapFileAndCheckSum algorithm:
// 16-bit one's complement sum with carry folding, plus file length.
func computePEChecksum(buf []byte) uint32 {
	var sum uint64
	n := len(buf)
	for i := 0; i+1 < n; i += 2 {
		sum += uint64(binary.LittleEndian.Uint16(buf[i : i+2]))
		sum = (sum & 0xffff) + (sum >> 16)
	}
	if n%2 != 0 {
		sum += uint64(buf[n-1])
		sum = (sum & 0xffff) + (sum >> 16)
	}
	sum = (sum & 0xffff) + (sum >> 16)
	return uint32(sum) + uint32(n)
}
