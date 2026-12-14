package patcher

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
)

const imageDllCharacteristicsForceIntegrity uint16 = 0x0080

// fixupPEChecksum clears any stale Authenticode Certificate Table entry (DataDirectory[4]),
// strips the invalidated Authenticode certificate table when located at EOF after all sections,
// clears IMAGE_DLLCHARACTERISTICS_FORCE_INTEGRITY (0x0080) if set, and recalculates the
// standard PE32/PE32+ CheckSum in the Optional Header.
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

	numSections := int(binary.LittleEndian.Uint16(buf[peOff+6 : peOff+8]))
	sizeOfOptionalHeader := int(binary.LittleEndian.Uint16(buf[peOff+20 : peOff+22]))

	optOff := peOff + 24
	if optOff+72 > len(buf) {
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

	// Clear IMAGE_DLLCHARACTERISTICS_FORCE_INTEGRITY (0x0080) if set.
	dllCharsOff := optOff + 70
	dllChars := binary.LittleEndian.Uint16(buf[dllCharsOff : dllCharsOff+2])
	if dllChars&imageDllCharacteristicsForceIntegrity != 0 {
		binary.LittleEndian.PutUint16(buf[dllCharsOff:dllCharsOff+2], dllChars&^imageDllCharacteristicsForceIntegrity)
	}

	if secDirOff+8 <= len(buf) {
		certOff := uint64(binary.LittleEndian.Uint32(buf[secDirOff : secDirOff+4]))
		certSize := uint64(binary.LittleEndian.Uint32(buf[secDirOff+4 : secDirOff+8]))

		for i := 0; i < 8; i++ {
			buf[secDirOff+i] = 0
		}

		// Strip invalidated Authenticode certificate table only when located at EOF after all sections.
		if certOff > 0 && certSize > 0 && certOff+certSize == uint64(len(buf)) {
			maxSectionEnd := uint64(optOff + sizeOfOptionalHeader)
			if sizeOfOptionalHeader > 0 && numSections > 0 {
				secTableOff := optOff + sizeOfOptionalHeader
				if end := uint64(secTableOff) + uint64(numSections)*40; end > maxSectionEnd {
					maxSectionEnd = end
				}
				for i := 0; i < numSections; i++ {
					shOff := secTableOff + i*40
					if shOff+40 > len(buf) {
						break
					}
					rawSize := uint64(binary.LittleEndian.Uint32(buf[shOff+16 : shOff+20]))
					rawPtr := uint64(binary.LittleEndian.Uint32(buf[shOff+20 : shOff+24]))
					if rawSize > 0 && rawPtr+rawSize > maxSectionEnd {
						maxSectionEnd = rawPtr + rawSize
					}
				}
			}
			if certOff >= maxSectionEnd {
				buf = buf[:certOff]
			}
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

func isValidSha256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLowerHex := c >= 'a' && c <= 'f'
		isUpperHex := c >= 'A' && c <= 'F'
		if !isDigit && !isLowerHex && !isUpperHex {
			return false
		}
	}
	return true
}

// SyncWindowsExeAsarIntegrity updates the embedded INTEGRITY/ELECTRONASAR JSON resource
// in a Windows PE executable (e.g., Antigravity.exe) with newAsarHeaderSha256, strips any
// invalidated EOF Authenticode certificate table, clears FORCE_INTEGRITY, and updates PE CheckSum.
func SyncWindowsExeAsarIntegrity(exePath, newAsarHeaderSha256 string) error {
	if !isValidSha256Hex(newAsarHeaderSha256) {
		return fmt.Errorf("invalid SHA-256 hex digest: %q", newAsarHeaderSha256)
	}
	newDigest := strings.ToLower(newAsarHeaderSha256)

	buf, err := os.ReadFile(exePath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", exePath, err)
	}

	resOff, resSize, found, err := findPEResourceData(buf, "INTEGRITY", "ELECTRONASAR")
	if err != nil {
		return err
	}
	if !found {
		return nil
	}

	resBytes := buf[resOff : resOff+resSize]
	oldDigest, err := extractAppAsarDigestFromIntegrityJSON(resBytes)
	if err != nil {
		return err
	}

	if strings.EqualFold(oldDigest, newDigest) {
		return nil
	}

	if err := replaceDigestInIntegrityJSON(resBytes, oldDigest, newDigest); err != nil {
		return err
	}

	if _, err := BackupFile(exePath); err != nil {
		return fmt.Errorf("failed to backup %s: %w", exePath, err)
	}

	out := fixupPEChecksum(buf)
	if err := AtomicWrite(exePath, out); err != nil {
		return fmt.Errorf("failed to write updated %s: %w", exePath, err)
	}
	return nil
}

func findPEResourceData(buf []byte, typeName, resName string) (off int, size int, found bool, err error) {
	if len(buf) < 0x40 || buf[0] != 'M' || buf[1] != 'Z' {
		return 0, 0, false, fmt.Errorf("invalid PE file: missing MZ header")
	}
	peOff := int(binary.LittleEndian.Uint32(buf[0x3c:0x40]))
	if peOff <= 0 || peOff+24 > len(buf) || string(buf[peOff:peOff+4]) != "PE\x00\x00" {
		return 0, 0, false, fmt.Errorf("invalid PE file: missing PE signature")
	}

	optOff := peOff + 24
	if optOff+2 > len(buf) {
		return 0, 0, false, fmt.Errorf("invalid PE file: truncated optional header")
	}
	magic := binary.LittleEndian.Uint16(buf[optOff : optOff+2])
	var resDirEntryOff int
	switch magic {
	case 0x10b: // PE32
		resDirEntryOff = optOff + 112
	case 0x20b: // PE32+
		resDirEntryOff = optOff + 128
	default:
		return 0, 0, false, fmt.Errorf("unsupported PE magic 0x%x", magic)
	}

	if resDirEntryOff+8 > len(buf) {
		return 0, 0, false, nil
	}
	rsrcRVA := binary.LittleEndian.Uint32(buf[resDirEntryOff : resDirEntryOff+4])
	rsrcSize := binary.LittleEndian.Uint32(buf[resDirEntryOff+4 : resDirEntryOff+8])
	if rsrcRVA == 0 || rsrcSize == 0 {
		return 0, 0, false, nil
	}

	rsrcBase, ok := rvaToFileOffset(buf, peOff, rsrcRVA)
	if !ok {
		return 0, 0, false, fmt.Errorf("failed to resolve .rsrc RVA 0x%x", rsrcRVA)
	}

	typeSubdirOff, ok := findResourceDirNamedEntry(buf, rsrcBase, rsrcBase, typeName)
	if !ok {
		return 0, 0, false, nil
	}
	nameSubdirOff, ok := findResourceDirNamedEntry(buf, rsrcBase, typeSubdirOff, resName)
	if !ok {
		return 0, 0, false, nil
	}
	dataEntryOff, ok := findFirstResourceDataEntry(buf, rsrcBase, nameSubdirOff)
	if !ok || dataEntryOff+16 > len(buf) {
		return 0, 0, false, fmt.Errorf("corrupt %s/%s resource language directory", typeName, resName)
	}

	dataRVA := binary.LittleEndian.Uint32(buf[dataEntryOff : dataEntryOff+4])
	dataSize := int(binary.LittleEndian.Uint32(buf[dataEntryOff+4 : dataEntryOff+8]))
	dataOff, ok := rvaToFileOffset(buf, peOff, dataRVA)
	if !ok || dataSize <= 0 || uint64(dataOff)+uint64(dataSize) > uint64(len(buf)) {
		return 0, 0, false, fmt.Errorf("invalid %s/%s resource data bounds", typeName, resName)
	}
	return dataOff, dataSize, true, nil
}

func rvaToFileOffset(buf []byte, peOff int, rva uint32) (int, bool) {
	numSections := int(binary.LittleEndian.Uint16(buf[peOff+6 : peOff+8]))
	sizeOfOpt := int(binary.LittleEndian.Uint16(buf[peOff+20 : peOff+22]))
	secTableOff := peOff + 24 + sizeOfOpt

	for i := 0; i < numSections; i++ {
		shOff := secTableOff + i*40
		if shOff+40 > len(buf) {
			break
		}
		virtSize := binary.LittleEndian.Uint32(buf[shOff+8 : shOff+12])
		virtAddr := binary.LittleEndian.Uint32(buf[shOff+12 : shOff+16])
		rawSize := binary.LittleEndian.Uint32(buf[shOff+16 : shOff+20])
		rawPtr := binary.LittleEndian.Uint32(buf[shOff+20 : shOff+24])

		span := virtSize
		if rawSize > span {
			span = rawSize
		}
		if rva >= virtAddr && rva < virtAddr+span {
			delta := rva - virtAddr
			if delta < rawSize && int(rawPtr+delta) < len(buf) {
				return int(rawPtr + delta), true
			}
		}
	}
	return 0, false
}

func findResourceDirNamedEntry(buf []byte, rsrcBase, dirOff int, targetName string) (int, bool) {
	if dirOff+16 > len(buf) {
		return 0, false
	}
	numNamed := int(binary.LittleEndian.Uint16(buf[dirOff+12 : dirOff+14]))
	entriesOff := dirOff + 16
	for i := 0; i < numNamed; i++ {
		entOff := entriesOff + i*8
		if entOff+8 > len(buf) {
			break
		}
		nameOrID := binary.LittleEndian.Uint32(buf[entOff : entOff+4])
		if nameOrID&0x80000000 == 0 {
			continue
		}
		strOff := rsrcBase + int(nameOrID&0x7fffffff)
		name, ok := readResourceDirStringU(buf, strOff)
		if !ok || !strings.EqualFold(name, targetName) {
			continue
		}
		offsetToData := binary.LittleEndian.Uint32(buf[entOff+4 : entOff+8])
		if offsetToData&0x80000000 == 0 {
			return 0, false
		}
		return rsrcBase + int(offsetToData&0x7fffffff), true
	}
	return 0, false
}

func findFirstResourceDataEntry(buf []byte, rsrcBase, dirOff int) (int, bool) {
	if dirOff+16 > len(buf) {
		return 0, false
	}
	numNamed := int(binary.LittleEndian.Uint16(buf[dirOff+12 : dirOff+14]))
	numID := int(binary.LittleEndian.Uint16(buf[dirOff+14 : dirOff+16]))
	if numNamed+numID == 0 || dirOff+24 > len(buf) {
		return 0, false
	}
	offsetToData := binary.LittleEndian.Uint32(buf[dirOff+20 : dirOff+24])
	if offsetToData&0x80000000 != 0 {
		return 0, false
	}
	return rsrcBase + int(offsetToData), true
}

func readResourceDirStringU(buf []byte, off int) (string, bool) {
	if off < 0 || off+2 > len(buf) {
		return "", false
	}
	charCount := int(binary.LittleEndian.Uint16(buf[off : off+2]))
	if off+2+charCount*2 > len(buf) {
		return "", false
	}
	u16 := make([]uint16, charCount)
	for i := 0; i < charCount; i++ {
		u16[i] = binary.LittleEndian.Uint16(buf[off+2+i*2 : off+4+i*2])
	}
	return string(utf16.Decode(u16)), true
}

func extractAppAsarDigestFromIntegrityJSON(resBytes []byte) (string, error) {
	trimmed := bytes.TrimRight(resBytes, "\x00 \t\r\n")
	var parsed any
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return "", fmt.Errorf("failed to parse ELECTRONASAR integrity JSON: %w", err)
	}

	var entries []map[string]any
	switch v := parsed.(type) {
	case []any:
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				entries = append(entries, m)
			}
		}
	case map[string]any:
		entries = append(entries, v)
	default:
		return "", fmt.Errorf("unexpected ELECTRONASAR integrity JSON root type")
	}

	for _, entry := range entries {
		fileVal, _ := entry["file"].(string)
		normFile := strings.ReplaceAll(fileVal, "\\", "/")
		if normFile != "app.asar" && !strings.HasSuffix(normFile, "/app.asar") {
			continue
		}
		alg, _ := entry["alg"].(string)
		if !strings.EqualFold(alg, "SHA256") {
			return "", fmt.Errorf("unexpected ASAR integrity algorithm %q for %q", alg, fileVal)
		}
		digest, _ := entry["value"].(string)
		if !isValidSha256Hex(digest) {
			return "", fmt.Errorf("unexpected ASAR integrity digest %q for %q", digest, fileVal)
		}
		return digest, nil
	}

	return "", fmt.Errorf("no app.asar entry found in ELECTRONASAR integrity JSON")
}

func replaceDigestInIntegrityJSON(resBytes []byte, oldDigest, newDigest string) error {
	if len(oldDigest) != len(newDigest) {
		return fmt.Errorf("digest length mismatch: old=%d new=%d", len(oldDigest), len(newDigest))
	}
	oldB := []byte(oldDigest)
	if bytes.Count(resBytes, oldB) == 1 {
		idx := bytes.Index(resBytes, oldB)
		copy(resBytes[idx:idx+len(newDigest)], newDigest)
		return nil
	}

	// Fallback if multiple entries share the same digest: locate the object containing app.asar.
	asarIdx := bytes.Index(resBytes, []byte("app.asar"))
	if asarIdx == -1 {
		return fmt.Errorf("app.asar marker not found in ELECTRONASAR resource")
	}
	objStart := bytes.LastIndexByte(resBytes[:asarIdx], '{')
	objEndRel := bytes.IndexByte(resBytes[asarIdx:], '}')
	if objStart == -1 || objEndRel == -1 {
		return fmt.Errorf("failed to locate app.asar JSON object bounds")
	}
	objSlice := resBytes[objStart : asarIdx+objEndRel+1]
	idx := bytes.Index(objSlice, oldB)
	if idx == -1 {
		return fmt.Errorf("existing digest not found within app.asar JSON object")
	}
	copy(objSlice[idx:idx+len(newDigest)], newDigest)
	return nil
}
