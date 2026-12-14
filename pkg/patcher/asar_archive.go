package patcher

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const asarIntegrityBlockSize = 4 * 1024 * 1024 // 4 MiB

// AsarArchive represents a parsed Electron ASAR archive in memory.
type AsarArchive struct {
	header      map[string]any
	origPayload []byte
	overrides   map[string][]byte
}

// ParseAsar parses raw ASAR bytes into an AsarArchive.
func ParseAsar(data []byte) (*AsarArchive, error) {
	if len(data) < 16 {
		return nil, fmt.Errorf("invalid asar: file too small (%d bytes)", len(data))
	}

	u0 := binary.LittleEndian.Uint32(data[0:4])
	headerSize := binary.LittleEndian.Uint32(data[4:8])
	// data[8:12] is headerPickleSize
	strLen := binary.LittleEndian.Uint32(data[12:16])

	if u0 != 4 {
		return nil, fmt.Errorf("invalid asar: unexpected first pickle word %d", u0)
	}
	payloadBase := uint64(8) + uint64(headerSize)
	if payloadBase > uint64(len(data)) || uint64(16)+uint64(strLen) > payloadBase {
		return nil, fmt.Errorf("invalid asar: corrupt header lengths (headerSize=%d, strLen=%d)", headerSize, strLen)
	}

	var header map[string]any
	if err := json.Unmarshal(data[16:16+strLen], &header); err != nil {
		return nil, fmt.Errorf("invalid asar: failed to parse JSON header: %w", err)
	}

	return &AsarArchive{
		header:      header,
		origPayload: data[payloadBase:],
		overrides:   make(map[string][]byte),
	}, nil
}

func (a *AsarArchive) findEntry(relPath string) (map[string]any, bool) {
	parts := strings.Split(strings.Trim(relPath, "/"), "/")
	cur := a.header
	for i, part := range parts {
		filesVal, ok := cur["files"]
		if !ok {
			return nil, false
		}
		filesMap, ok := filesVal.(map[string]any)
		if !ok {
			return nil, false
		}
		nextVal, ok := filesMap[part]
		if !ok {
			return nil, false
		}
		nextMap, ok := nextVal.(map[string]any)
		if !ok {
			return nil, false
		}
		if i == len(parts)-1 {
			return nextMap, true
		}
		cur = nextMap
	}
	return nil, false
}

// ReadFile returns the contents of a packed file inside the ASAR archive.
func (a *AsarArchive) ReadFile(relPath string) ([]byte, error) {
	clean := strings.Trim(relPath, "/")
	if ov, ok := a.overrides[clean]; ok {
		out := make([]byte, len(ov))
		copy(out, ov)
		return out, nil
	}

	entry, ok := a.findEntry(clean)
	if !ok {
		return nil, fmt.Errorf("file not found in asar: %s", clean)
	}
	if unpacked, _ := entry["unpacked"].(bool); unpacked {
		return nil, fmt.Errorf("cannot read unpacked asar entry: %s", clean)
	}

	sizeFloat, ok := entry["size"].(float64)
	if !ok {
		return nil, fmt.Errorf("invalid size for %s", clean)
	}
	offsetStr, ok := entry["offset"].(string)
	if !ok {
		return nil, fmt.Errorf("missing offset for %s", clean)
	}
	offset, err := strconv.ParseInt(offsetStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid offset %q for %s: %w", offsetStr, clean, err)
	}
	size := int64(sizeFloat)
	if offset < 0 || size < 0 || offset+size > int64(len(a.origPayload)) {
		return nil, fmt.Errorf("entry %s out of payload bounds", clean)
	}

	out := make([]byte, size)
	copy(out, a.origPayload[offset:offset+size])
	return out, nil
}

// WriteFile replaces the contents of an existing packed file in the ASAR archive.
func (a *AsarArchive) WriteFile(relPath string, content []byte) error {
	clean := strings.Trim(relPath, "/")
	entry, ok := a.findEntry(clean)
	if !ok {
		return fmt.Errorf("file not found in asar: %s", clean)
	}
	if unpacked, _ := entry["unpacked"].(bool); unpacked {
		return fmt.Errorf("cannot overwrite unpacked asar entry: %s", clean)
	}

	buf := make([]byte, len(content))
	copy(buf, content)
	a.overrides[clean] = buf

	entry["size"] = len(buf)
	if _, hasIntegrity := entry["integrity"]; hasIntegrity {
		entry["integrity"] = computeAsarIntegrity(buf)
	}
	return nil
}

func computeAsarIntegrity(data []byte) map[string]any {
	fullHash := sha256.Sum256(data)
	var blocks []string
	if len(data) == 0 {
		emptyHash := sha256.Sum256(nil)
		blocks = append(blocks, hex.EncodeToString(emptyHash[:]))
	} else {
		for off := 0; off < len(data); off += asarIntegrityBlockSize {
			end := off + asarIntegrityBlockSize
			if end > len(data) {
				end = len(data)
			}
			bh := sha256.Sum256(data[off:end])
			blocks = append(blocks, hex.EncodeToString(bh[:]))
		}
	}
	return map[string]any{
		"algorithm": "SHA256",
		"hash":      hex.EncodeToString(fullHash[:]),
		"blockSize": asarIntegrityBlockSize,
		"blocks":    blocks,
	}
}

// Build serializes the ASAR archive back into raw bytes, preserving all unmodified files.
func (a *AsarArchive) Build() ([]byte, error) {
	var payloadBuf bytes.Buffer

	var walkAndPack func(node map[string]any, prefix string) error
	walkAndPack = func(node map[string]any, prefix string) error {
		filesVal, ok := node["files"]
		if !ok {
			return nil
		}
		filesMap, ok := filesVal.(map[string]any)
		if !ok {
			return fmt.Errorf("invalid files map at %q", prefix)
		}

		keys := make([]string, 0, len(filesMap))
		for k := range filesMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			child, ok := filesMap[k].(map[string]any)
			if !ok {
				continue
			}
			relPath := k
			if prefix != "" {
				relPath = prefix + "/" + k
			}
			if _, isDir := child["files"]; isDir {
				if err := walkAndPack(child, relPath); err != nil {
					return err
				}
				continue
			}
			if unpacked, _ := child["unpacked"].(bool); unpacked {
				continue
			}

			var fileBytes []byte
			if ov, hasOv := a.overrides[relPath]; hasOv {
				fileBytes = ov
			} else {
				sizeFloat, ok := child["size"].(float64)
				if !ok {
					return fmt.Errorf("invalid size for %s", relPath)
				}
				offsetStr, ok := child["offset"].(string)
				if !ok {
					return fmt.Errorf("missing offset for %s", relPath)
				}
				origOff, err := strconv.ParseInt(offsetStr, 10, 64)
				if err != nil {
					return fmt.Errorf("invalid offset for %s: %w", relPath, err)
				}
				origSize := int64(sizeFloat)
				if origOff < 0 || origSize < 0 || origOff+origSize > int64(len(a.origPayload)) {
					return fmt.Errorf("entry %s out of payload bounds", relPath)
				}
				fileBytes = a.origPayload[origOff : origOff+origSize]
			}

			newOffset := payloadBuf.Len()
			payloadBuf.Write(fileBytes)
			child["offset"] = strconv.Itoa(newOffset)
			child["size"] = len(fileBytes)
		}
		return nil
	}

	if err := walkAndPack(a.header, ""); err != nil {
		return nil, err
	}

	headerJSON, err := json.Marshal(a.header)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal asar header: %w", err)
	}

	strLen := len(headerJSON)
	alignedStrLen := (strLen + 3) &^ 3
	padding := alignedStrLen - strLen
	headerPickleSize := 4 + alignedStrLen
	headerSize := 4 + headerPickleSize

	var out bytes.Buffer
	out.Grow(16 + alignedStrLen + payloadBuf.Len())

	var hdrPrefix [16]byte
	binary.LittleEndian.PutUint32(hdrPrefix[0:4], 4)
	binary.LittleEndian.PutUint32(hdrPrefix[4:8], uint32(headerSize))
	binary.LittleEndian.PutUint32(hdrPrefix[8:12], uint32(headerPickleSize))
	binary.LittleEndian.PutUint32(hdrPrefix[12:16], uint32(strLen))

	out.Write(hdrPrefix[:])
	out.Write(headerJSON)
	for i := 0; i < padding; i++ {
		out.WriteByte(0)
	}
	out.Write(payloadBuf.Bytes())

	return out.Bytes(), nil
}
