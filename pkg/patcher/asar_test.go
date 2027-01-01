package patcher

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestAsarZeroLogByteLengths(t *testing.T) {
	if len(asarConsoleTarget) != len(asarConsolePatched) {
		t.Fatalf("length mismatch: console target is %d bytes, patched is %d bytes",
			len(asarConsoleTarget), len(asarConsolePatched))
	}

	if len(asarWriteFnTarget) != len(asarWriteFnPatched) {
		t.Fatalf("length mismatch: writeFn target is %d bytes, patched is %d bytes",
			len(asarWriteFnTarget), len(asarWriteFnPatched))
	}

	for i, v := range updaterVariants {
		if len(v.target) != len(v.patched) {
			t.Fatalf("length mismatch for updater variant %d: target is %d bytes, patched is %d bytes",
				i, len(v.target), len(v.patched))
		}
	}
}

func TestPatchAsarAntiUpdate(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")
	fakeYml := filepath.Join(tmpDir, "app-update.yml")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata\n"),
		asarUpdaterTarget,
		[]byte("\nend_of_file"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}
	if err := os.WriteFile(fakeYml, []byte("provider: generic\nurl: https://antigravity-hub-auto-updater.run.app/\n"), 0644); err != nil {
		t.Fatalf("failed to write fake yml: %v", err)
	}

	res, err := PatchAsarAntiUpdate(fakeAsar)
	if err != nil {
		t.Fatalf("PatchAsarAntiUpdate failed: %v", err)
	}
	if res == "" {
		t.Fatalf("expected non-empty success message")
	}

	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}
	if !bytes.Contains(patchedData, asarUpdaterPatched) {
		t.Errorf("patched asar missing updater patched bytes")
	}

	ymlData, err := os.ReadFile(fakeYml)
	if err != nil {
		t.Fatalf("failed to read yml: %v", err)
	}
	if !bytes.Contains(ymlData, []byte("127.0.0.1:0")) {
		t.Errorf("expected neutralized yml, got: %s", string(ymlData))
	}
}

func TestPatchAsarZeroLog(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata_test_data\n"),
		asarConsoleTarget,
		[]byte("\nsome_intermediate_code\n"),
		asarWriteFnTarget,
		[]byte("\nend_of_asar"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}

	// 1. First patch
	res, err := PatchAsarZeroLog(fakeAsar)
	if err != nil {
		t.Fatalf("PatchAsarZeroLog failed: %v", err)
	}
	if res == "" {
		t.Fatalf("expected non-empty success message")
	}

	// Verify content
	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}

	if len(patchedData) != len(fakeContent) {
		t.Fatalf("asar length changed! original=%d, patched=%d", len(fakeContent), len(patchedData))
	}

	if !bytes.Contains(patchedData, asarConsolePatched) {
		t.Errorf("patched asar missing console patched string")
	}

	if !bytes.Contains(patchedData, asarWriteFnPatched) {
		t.Errorf("patched asar missing writeFn patched string")
	}

	// 2. Second patch (idempotent)
	res2, err := PatchAsarZeroLog(fakeAsar)
	if err != nil {
		t.Fatalf("second patch call failed: %v", err)
	}
	if !bytes.Contains([]byte(res2), []byte("Already patched")) {
		t.Errorf("expected idempotent message, got: %s", res2)
	}
}

func TestPatchAsarAntiUpdateV239(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")
	fakeYml := filepath.Join(tmpDir, "app-update.yml")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata\n"),
		asarUpdaterV239Target,
		[]byte("\n    // isn't packaged.\nend_of_file"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}
	if err := os.WriteFile(fakeYml, []byte("provider: generic\nurl: https://antigravity-hub-auto-updater.run.app/\n"), 0644); err != nil {
		t.Fatalf("failed to write fake yml: %v", err)
	}

	res, err := PatchAsarAntiUpdate(fakeAsar)
	if err != nil {
		t.Fatalf("PatchAsarAntiUpdate failed: %v", err)
	}
	if res == "" {
		t.Fatalf("expected non-empty success message")
	}

	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}
	if len(patchedData) != len(fakeContent) {
		t.Fatalf("asar length changed! original=%d, patched=%d", len(fakeContent), len(patchedData))
	}
	if !bytes.Contains(patchedData, asarUpdaterV239Patched) {
		t.Errorf("patched asar missing v2.39.0 updater patched bytes")
	}

	// Idempotent second call
	res2, err := PatchAsarAntiUpdate(fakeAsar)
	if err != nil {
		t.Fatalf("second PatchAsarAntiUpdate call failed: %v", err)
	}
	if !bytes.Contains([]byte(res2), []byte("Already patched")) {
		t.Errorf("expected idempotent message, got: %s", res2)
	}
}

func TestPatchAsarZeroLogV239(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata_test_data\n"),
		asarConsoleTarget,
		[]byte("\nsome_intermediate_code\n"),
		asarWriteFnTarget,
		[]byte("\nmore_code\n"),
		asarUpdaterV239Target,
		[]byte("\nend_of_asar"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}

	if _, err := PatchAsarZeroLog(fakeAsar); err != nil {
		t.Fatalf("PatchAsarZeroLog failed: %v", err)
	}

	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}
	if len(patchedData) != len(fakeContent) {
		t.Fatalf("asar length changed! original=%d, patched=%d", len(fakeContent), len(patchedData))
	}
	if !bytes.Contains(patchedData, asarConsolePatched) {
		t.Errorf("patched asar missing console patched string")
	}
	if !bytes.Contains(patchedData, asarUpdaterV239Patched) {
		t.Errorf("patched asar missing v2.39.0 updater patched string")
	}
}

func TestCheckAsarPatchStatus(t *testing.T) {
	tmpDir := t.TempDir()

	// Non-existent file
	if zl, au := CheckAsarPatchStatus(filepath.Join(tmpDir, "missing.asar")); zl || au {
		t.Errorf("expected (false, false) for missing file, got (%v, %v)", zl, au)
	}

	// Unpatched v2.39.0 asar
	unpatchedPath := filepath.Join(tmpDir, "unpatched.asar")
	unpatched := bytes.Join([][]byte{
		asarConsoleTarget,
		[]byte("\n"),
		asarUpdaterV239Target,
	}, nil)
	if err := os.WriteFile(unpatchedPath, unpatched, 0644); err != nil {
		t.Fatalf("write unpatched: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(unpatchedPath); zl || au {
		t.Errorf("expected (false, false) for unpatched asar, got (%v, %v)", zl, au)
	}

	// ZeroLog only
	zlOnlyPath := filepath.Join(tmpDir, "zl.asar")
	if err := os.WriteFile(zlOnlyPath, asarConsolePatched, 0644); err != nil {
		t.Fatalf("write zl: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(zlOnlyPath); !zl || au {
		t.Errorf("expected (true, false) for zeroLog-only asar, got (%v, %v)", zl, au)
	}

	// AntiUpdate only (v2.39.0)
	auOnlyPath := filepath.Join(tmpDir, "au.asar")
	if err := os.WriteFile(auOnlyPath, asarUpdaterV239Patched, 0644); err != nil {
		t.Fatalf("write au: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(auOnlyPath); zl || !au {
		t.Errorf("expected (false, true) for antiUpdate-only asar, got (%v, %v)", zl, au)
	}

	// Both patched (v2.39.0)
	if _, err := PatchAsarZeroLog(unpatchedPath); err != nil {
		t.Fatalf("PatchAsarZeroLog failed: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(unpatchedPath); !zl || !au {
		t.Errorf("expected (true, true) after patching, got (%v, %v)", zl, au)
	}
}

func buildTestAsar(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var payload bytes.Buffer
	distFiles := make(map[string]any)
	for name, content := range files {
		off := payload.Len()
		payload.Write(content)
		distFiles[name] = map[string]any{
			"size":      len(content),
			"offset":    strconvItoa(off),
			"integrity": computeAsarIntegrity(content),
		}
	}
	header := map[string]any{
		"files": map[string]any{
			"dist": map[string]any{
				"files": distFiles,
			},
		},
	}
	hdrJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal test asar header: %v", err)
	}
	strLen := len(hdrJSON)
	aligned := (strLen + 3) &^ 3
	pickleSize := 4 + aligned
	hdrSize := 4 + pickleSize

	var out bytes.Buffer
	var prefix [16]byte
	binary.LittleEndian.PutUint32(prefix[0:4], 4)
	binary.LittleEndian.PutUint32(prefix[4:8], uint32(hdrSize))
	binary.LittleEndian.PutUint32(prefix[8:12], uint32(pickleSize))
	binary.LittleEndian.PutUint32(prefix[12:16], uint32(strLen))
	out.Write(prefix[:])
	out.Write(hdrJSON)
	for i := 0; i < aligned-strLen; i++ {
		out.WriteByte(0)
	}
	out.Write(payload.Bytes())
	return out.Bytes()
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}

func TestPatchAsarMultiAccount(t *testing.T) {
	tmpDir := t.TempDir()
	asarPath := filepath.Join(tmpDir, "app.asar")

	origMain := []byte("console.log('main');\n")
	origPreload := []byte("installWcvThreeLayerHoleReporter()\n")
	raw := buildTestAsar(t, map[string][]byte{
		"main.js":    origMain,
		"preload.js": origPreload,
	})
	if err := os.WriteFile(asarPath, raw, 0644); err != nil {
		t.Fatalf("write test asar: %v", err)
	}

	msg, err := PatchAsarMultiAccount(asarPath)
	if err != nil {
		t.Fatalf("PatchAsarMultiAccount failed: %v", err)
	}
	if msg == "" {
		t.Fatalf("expected non-empty success message")
	}

	// Verify idempotent re-patch does not duplicate markers
	if _, err := PatchAsarMultiAccount(asarPath); err != nil {
		t.Fatalf("second PatchAsarMultiAccount failed: %v", err)
	}

	patchedRaw, err := os.ReadFile(asarPath)
	if err != nil {
		t.Fatalf("read patched asar: %v", err)
	}
	arch, err := ParseAsar(patchedRaw)
	if err != nil {
		t.Fatalf("ParseAsar on patched output failed: %v", err)
	}

	mainOut, err := arch.ReadFile("dist/main.js")
	if err != nil {
		t.Fatalf("ReadFile dist/main.js: %v", err)
	}
	if bytes.Count(mainOut, []byte(multiAccountMainStart)) != 1 {
		t.Errorf("expected exactly 1 main marker, got %d", bytes.Count(mainOut, []byte(multiAccountMainStart)))
	}
	if !bytes.Contains(mainOut, []byte("cleaner:switch-account")) {
		t.Errorf("expected cleaner:switch-account IPC in dist/main.js")
	}

	preloadOut, err := arch.ReadFile("dist/preload.js")
	if err != nil {
		t.Fatalf("ReadFile dist/preload.js: %v", err)
	}
	if bytes.Count(preloadOut, []byte(multiAccountPreloadStart)) != 1 {
		t.Errorf("expected exactly 1 preload marker, got %d", bytes.Count(preloadOut, []byte(multiAccountPreloadStart)))
	}
	if !bytes.Contains(preloadOut, []byte("ag-cleaner-acc-popover")) {
		t.Errorf("expected ag-cleaner-acc-popover UI in dist/preload.js")
	}
}


// buildTestPEWithIntegrityResource builds a minimal valid PE32+ image with a .rsrc section
// containing Type="INTEGRITY", Name="ELECTRONASAR", and the given payload bytes.
// If appendEOFCert is true, it appends a fake Authenticode certificate table at EOF.
func buildTestPEWithIntegrityResource(t *testing.T, payload []byte, forceIntegrity bool, appendEOFCert bool) []byte {
	t.Helper()

	const (
		peOff         = 0x80
		optSize       = 240 // standard PE32+ optional header size
		numSections   = 1
		secTableOff   = peOff + 24 + optSize
		rsrcRawPtr    = 0x400
		rsrcVirtAddr  = 0x1000
	)

	// Build .rsrc section:
	// 0x00: Level 1 dir (16 + 8 = 24 bytes) -> points to Level 2 dir at 0x18
	// 0x18: Level 2 dir (16 + 8 = 24 bytes) -> points to Level 3 dir at 0x30
	// 0x30: Level 3 dir (16 + 8 = 24 bytes) -> points to DataEntry at 0x48
	// 0x48: DataEntry (16 bytes) -> OffsetToData RVA = rsrcVirtAddr + 0x80, Size = len(payload)
	// 0x58: "INTEGRITY" UTF-16LE string (2 + 18 = 20 bytes) -> ends at 0x6c
	// 0x6c: "ELECTRONASAR" UTF-16LE string (2 + 24 = 26 bytes) -> ends at 0x86 (align data at 0x90)
	const (
		l1Off        = 0x00
		l2Off        = 0x18
		l3Off        = 0x30
		dataEntryOff = 0x48
		typeStrOff   = 0x58
		nameStrOff   = 0x6c
		dataOff      = 0x90
	)

	rsrcSize := dataOff + len(payload)
	// Align rsrcSize to 0x200
	rsrcRawSize := (rsrcSize + 0x1ff) &^ 0x1ff

	totalSize := rsrcRawPtr + rsrcRawSize
	certOff := totalSize
	certSize := 0
	if appendEOFCert {
		certSize = 128
		totalSize += certSize
	}

	buf := make([]byte, totalSize)
	buf[0], buf[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(buf[0x3c:0x40], peOff)
	copy(buf[peOff:peOff+4], []byte{'P', 'E', 0, 0})
	binary.LittleEndian.PutUint16(buf[peOff+4:peOff+6], 0x8664) // AMD64
	binary.LittleEndian.PutUint16(buf[peOff+6:peOff+8], numSections)
	binary.LittleEndian.PutUint16(buf[peOff+20:peOff+22], optSize)

	optOff := peOff + 24
	binary.LittleEndian.PutUint16(buf[optOff:optOff+2], 0x20b) // PE32+
	if forceIntegrity {
		binary.LittleEndian.PutUint16(buf[optOff+70:optOff+72], imageDllCharacteristicsForceIntegrity)
	}
	binary.LittleEndian.PutUint32(buf[optOff+108:optOff+112], 16) // NumberOfRvaAndSizes

	// DataDirectory[2] = Resource Table
	binary.LittleEndian.PutUint32(buf[optOff+128:optOff+132], rsrcVirtAddr)
	binary.LittleEndian.PutUint32(buf[optOff+132:optOff+136], uint32(rsrcSize))

	// DataDirectory[4] = Security Table (file offset + size)
	if appendEOFCert {
		binary.LittleEndian.PutUint32(buf[optOff+144:optOff+148], uint32(certOff))
		binary.LittleEndian.PutUint32(buf[optOff+148:optOff+152], uint32(certSize))
		copy(buf[certOff:], []byte("FAKE_AUTHENTICODE_CERT_DATA"))
	}

	// Section header ".rsrc"
	copy(buf[secTableOff:secTableOff+8], []byte(".rsrc\x00\x00\x00"))
	binary.LittleEndian.PutUint32(buf[secTableOff+8:secTableOff+12], uint32(rsrcSize))
	binary.LittleEndian.PutUint32(buf[secTableOff+12:secTableOff+16], rsrcVirtAddr)
	binary.LittleEndian.PutUint32(buf[secTableOff+16:secTableOff+20], uint32(rsrcRawSize))
	binary.LittleEndian.PutUint32(buf[secTableOff+20:secTableOff+24], rsrcRawPtr)

	writeDirStr := func(off int, s string) {
		u16 := utf16.Encode([]rune(s))
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(len(u16)))
		for i, ch := range u16 {
			binary.LittleEndian.PutUint16(buf[off+2+i*2:off+4+i*2], ch)
		}
	}
	writeDirStr(rsrcRawPtr+typeStrOff, "INTEGRITY")
	writeDirStr(rsrcRawPtr+nameStrOff, "ELECTRONASAR")

	// Level 1: 1 named entry -> Level 2
	binary.LittleEndian.PutUint16(buf[rsrcRawPtr+l1Off+12:rsrcRawPtr+l1Off+14], 1)
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+l1Off+16:rsrcRawPtr+l1Off+20], 0x80000000|typeStrOff)
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+l1Off+20:rsrcRawPtr+l1Off+24], 0x80000000|l2Off)

	// Level 2: 1 named entry -> Level 3
	binary.LittleEndian.PutUint16(buf[rsrcRawPtr+l2Off+12:rsrcRawPtr+l2Off+14], 1)
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+l2Off+16:rsrcRawPtr+l2Off+20], 0x80000000|nameStrOff)
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+l2Off+20:rsrcRawPtr+l2Off+24], 0x80000000|l3Off)

	// Level 3: 1 ID entry -> DataEntry
	binary.LittleEndian.PutUint16(buf[rsrcRawPtr+l3Off+14:rsrcRawPtr+l3Off+16], 1)
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+l3Off+16:rsrcRawPtr+l3Off+20], 1033)
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+l3Off+20:rsrcRawPtr+l3Off+24], dataEntryOff)

	// DataEntry
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+dataEntryOff:rsrcRawPtr+dataEntryOff+4], rsrcVirtAddr+dataOff)
	binary.LittleEndian.PutUint32(buf[rsrcRawPtr+dataEntryOff+4:rsrcRawPtr+dataEntryOff+8], uint32(len(payload)))

	copy(buf[rsrcRawPtr+dataOff:], payload)
	return buf
}

func TestPEFinalizeStripsEOFCertAndForceIntegrity(t *testing.T) {
	oldDigest := strings.Repeat("a", 64)
	payload := []byte(`[{"file":"resources\\app.asar","alg":"SHA256","value":"` + oldDigest + `"}]`)
	pe := buildTestPEWithIntegrityResource(t, payload, true, true)
	origLen := len(pe)

	out := fixupPEChecksum(pe)
	if len(out) != origLen-128 {
		t.Fatalf("expected EOF cert table (128 bytes) stripped: orig=%d got=%d", origLen, len(out))
	}

	peOff := int(binary.LittleEndian.Uint32(out[0x3c:0x40]))
	optOff := peOff + 24
	dllChars := binary.LittleEndian.Uint16(out[optOff+70 : optOff+72])
	if dllChars&imageDllCharacteristicsForceIntegrity != 0 {
		t.Fatalf("expected FORCE_INTEGRITY cleared, got 0x%x", dllChars)
	}
	csum := binary.LittleEndian.Uint32(out[optOff+64 : optOff+68])
	if csum == 0 {
		t.Fatalf("expected non-zero PE CheckSum")
	}
}

func TestSyncWindowsExeAsarIntegrityKeyOrdersAndFailClosed(t *testing.T) {
	oldDigest := strings.Repeat("1", 64)
	newDigest := strings.Repeat("b", 64)

	cases := []struct {
		name    string
		payload string
	}{
		{
			name:    "file-alg-value",
			payload: `[{"file":"resources\\app.asar","alg":"SHA256","value":"` + oldDigest + `"}]`,
		},
		{
			name:    "alg-value-file",
			payload: `[{"alg":"SHA256","value":"` + oldDigest + `","file":"resources/app.asar"}]`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			exePath := filepath.Join(tmpDir, "Antigravity.exe")
			pe := buildTestPEWithIntegrityResource(t, []byte(tc.payload), true, true)
			if err := os.WriteFile(exePath, pe, 0755); err != nil {
				t.Fatalf("write test exe: %v", err)
			}

			if err := SyncWindowsExeAsarIntegrity(exePath, newDigest); err != nil {
				t.Fatalf("SyncWindowsExeAsarIntegrity failed: %v", err)
			}

			updated, err := os.ReadFile(exePath)
			if err != nil {
				t.Fatalf("read updated exe: %v", err)
			}
			if !bytes.Contains(updated, []byte(newDigest)) {
				t.Errorf("updated exe missing new digest")
			}
			if bytes.Contains(updated, []byte(oldDigest)) {
				t.Errorf("updated exe still contains old digest")
			}
			if len(updated) != len(pe)-128 {
				t.Errorf("expected EOF Authenticode cert stripped, got len=%d (orig=%d)", len(updated), len(pe))
			}

			peOff := int(binary.LittleEndian.Uint32(updated[0x3c:0x40]))
			optOff := peOff + 24
			if dllChars := binary.LittleEndian.Uint16(updated[optOff+70 : optOff+72]); dllChars&imageDllCharacteristicsForceIntegrity != 0 {
				t.Errorf("expected FORCE_INTEGRITY cleared, got 0x%x", dllChars)
			}
			if csum := binary.LittleEndian.Uint32(updated[optOff+64 : optOff+68]); csum == 0 {
				t.Errorf("expected non-zero PE CheckSum")
			}
		})
	}

	t.Run("fail-closed-unexpected-digest", func(t *testing.T) {
		tmpDir := t.TempDir()
		exePath := filepath.Join(tmpDir, "Antigravity.exe")
		badPayload := `[{"file":"resources\\app.asar","alg":"SHA256","value":"not-a-valid-sha256"}]`
		pe := buildTestPEWithIntegrityResource(t, []byte(badPayload), false, false)
		if err := os.WriteFile(exePath, pe, 0755); err != nil {
			t.Fatalf("write test exe: %v", err)
		}

		err := SyncWindowsExeAsarIntegrity(exePath, newDigest)
		if err == nil {
			t.Fatalf("expected error on unexpected digest, got nil")
		}
		after, _ := os.ReadFile(exePath)
		if !bytes.Equal(after, pe) {
			t.Errorf("fail-closed violated: exe was modified despite error")
		}
	})
}

func TestSyncMacOSInfoPlistAsarIntegrity(t *testing.T) {
	oldDigest := strings.Repeat("2", 64)
	newDigest := strings.Repeat("c", 64)

	t.Run("updates-hash-preserving-plist", func(t *testing.T) {
		tmpDir := t.TempDir()
		plistPath := filepath.Join(tmpDir, "Info.plist")
		plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>Antigravity</string>
	<key>ElectronAsarIntegrity</key>
	<dict>
		<key>Resources/app.asar</key>
		<dict>
			<key>algorithm</key>
			<string>SHA256</string>
			<key>hash</key>
			<string>` + oldDigest + `</string>
		</dict>
	</dict>
</dict>
</plist>
`
		if err := os.WriteFile(plistPath, []byte(plist), 0644); err != nil {
			t.Fatalf("write plist: %v", err)
		}

		if err := syncMacOSInfoPlistAsarIntegrity(plistPath, newDigest); err != nil {
			t.Fatalf("syncMacOSInfoPlistAsarIntegrity failed: %v", err)
		}
		updated, err := os.ReadFile(plistPath)
		if err != nil {
			t.Fatalf("read plist: %v", err)
		}
		if !strings.Contains(string(updated), "<string>"+newDigest+"</string>") {
			t.Errorf("plist missing updated digest:\n%s", string(updated))
		}
		if strings.Contains(string(updated), oldDigest) {
			t.Errorf("plist still contains old digest")
		}

		// Idempotent second call
		if err := syncMacOSInfoPlistAsarIntegrity(plistPath, newDigest); err != nil {
			t.Fatalf("second syncMacOSInfoPlistAsarIntegrity failed: %v", err)
		}
	})

	t.Run("fail-closed-unexpected-digest", func(t *testing.T) {
		tmpDir := t.TempDir()
		plistPath := filepath.Join(tmpDir, "Info.plist")
		plist := `<plist><dict><key>ElectronAsarIntegrity</key><dict><key>Resources/app.asar</key><dict><key>hash</key><string>bad</string></dict></dict></dict></plist>`
		if err := os.WriteFile(plistPath, []byte(plist), 0644); err != nil {
			t.Fatalf("write plist: %v", err)
		}
		if err := syncMacOSInfoPlistAsarIntegrity(plistPath, newDigest); err == nil {
			t.Fatalf("expected error on unexpected plist digest, got nil")
		}
	})
}

func TestPatchAsarZeroLogWcvAudioStateNullGuard(t *testing.T) {
	t.Run("present-direct-and-var-idempotent", func(t *testing.T) {
		tmpDir := t.TempDir()
		fakeAsar := filepath.Join(tmpDir, "app.asar")
		wcvCode := []byte("wc.on('audio-state-changed', () => { const win = wcvBrowserRegistry.get(id); win.setAudioMuted(false); });\n")
		fakeContent := bytes.Join([][]byte{
			asarConsoleTarget,
			[]byte("\n"),
			wcvCode,
		}, nil)

		if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
			t.Fatalf("write fake asar: %v", err)
		}

		if _, err := PatchAsarZeroLog(fakeAsar); err != nil {
			t.Fatalf("PatchAsarZeroLog failed: %v", err)
		}

		patched, err := os.ReadFile(fakeAsar)
		if err != nil {
			t.Fatalf("read patched asar: %v", err)
		}
		if len(patched) != len(fakeContent) {
			t.Fatalf("expected exact length preserved: orig=%d got=%d", len(fakeContent), len(patched))
		}
		if !bytes.Contains(patched, []byte("win?.setAudioMuted")) {
			t.Errorf("expected null-guard optional chaining in patched output, got:\n%s", string(patched))
		}

		// Idempotent direct call to helper
		if patchWcvAudioStateNullGuard(patched) {
			t.Errorf("expected patchWcvAudioStateNullGuard to be idempotent on already-guarded code")
		}
	})

	t.Run("absent-skips-cleanly", func(t *testing.T) {
		tmpDir := t.TempDir()
		fakeAsar := filepath.Join(tmpDir, "app.asar")
		fakeContent := bytes.Join([][]byte{
			asarConsoleTarget,
			[]byte("\nconsole.log('no wcvBrowserRegistry here');\n"),
		}, nil)

		if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
			t.Fatalf("write fake asar: %v", err)
		}
		if _, err := PatchAsarZeroLog(fakeAsar); err != nil {
			t.Fatalf("PatchAsarZeroLog failed when wcvBrowserRegistry absent: %v", err)
		}
		patched, _ := os.ReadFile(fakeAsar)
		if !bytes.Contains(patched, []byte("console.log('no wcvBrowserRegistry here');")) {
			t.Errorf("unexpected modification when wcvBrowserRegistry absent")
		}
	})
}

func TestPatchAsarMultiAccountOptOutOptions(t *testing.T) {
	dir := t.TempDir()
	asarPath := filepath.Join(dir, "app.asar")
	raw := buildRemoteSSHTestAsar(t, map[string][]byte{
		"dist/main.js":    []byte("console.log('main');\n"),
		"dist/preload.js": []byte("console.log('preload');\n"),
	})
	if err := os.WriteFile(asarPath, raw, 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Default: both panel and popover enabled, plus remark-gfm hook.
	res, err := PatchAsarMultiAccountWithOptions(asarPath, MultiAccountUIOptions{})
	if err != nil {
		t.Fatalf("default PatchAsarMultiAccountWithOptions failed: %v", err)
	}
	if !strings.Contains(res, "Successfully injected") {
		t.Fatalf("unexpected msg: %s", res)
	}

	// 2. Disable only panel.
	resPanelOff, err := PatchAsarMultiAccountWithOptions(asarPath, MultiAccountUIOptions{DisablePanel: true})
	if err != nil {
		t.Fatalf("DisablePanel failed: %v", err)
	}
	if !strings.Contains(resPanelOff, "panel disabled") {
		t.Fatalf("expected panel disabled msg, got %q", resPanelOff)
	}
	b, _ := os.ReadFile(asarPath)
	arch, _ := ParseAsar(b)
	preload, _ := arch.ReadFile("dist/preload.js")
	if !bytes.Contains(preload, []byte("const ENABLE_PANEL = false;")) || !bytes.Contains(preload, []byte("const ENABLE_ACC_POPOVER = true;")) {
		t.Fatalf("expected ENABLE_PANEL=false and ENABLE_ACC_POPOVER=true in preload")
	}
	if !bytes.Contains(preload, []byte(remarkGfmPreloadStart)) {
		t.Fatalf("expected remark-gfm hook present")
	}

	// 3. Disable all UI: strips multi-account UI completely while keeping remark-gfm intact.
	resNoUI, err := PatchAsarMultiAccountWithOptions(asarPath, MultiAccountUIOptions{DisableAll: true})
	if err != nil {
		t.Fatalf("DisableAll failed: %v", err)
	}
	if !strings.Contains(resNoUI, "opt-out active") {
		t.Fatalf("expected opt-out active msg, got %q", resNoUI)
	}
	b2, _ := os.ReadFile(asarPath)
	arch2, _ := ParseAsar(b2)
	main2, _ := arch2.ReadFile("dist/main.js")
	preload2, _ := arch2.ReadFile("dist/preload.js")
	if bytes.Contains(main2, []byte(multiAccountMainStart)) || bytes.Contains(preload2, []byte(multiAccountPreloadStart)) {
		t.Fatalf("expected multi-account UI markers stripped when DisableAll=true")
	}
	if !bytes.Contains(preload2, []byte(remarkGfmPreloadStart)) {
		t.Fatalf("expected remark-gfm hook preserved when DisableAll=true")
	}
}

func TestMultiAccountScriptsIncludeSmartProxyToggle(t *testing.T) {
	mainScript := buildMultiAccountMainScript("")
	for _, want := range []string{"readSmartProxyEnabled", "writeSmartProxyEnabled", "cleaner:toggle-smart-proxy", "Disabled (Direct)"} {
		if !strings.Contains(mainScript, want) {
			t.Errorf("multi-account main script missing %q", want)
		}
	}

	preloadScript := buildMultiAccountPreloadScript(MultiAccountUIOptions{})
	for _, want := range []string{"cleaner:toggle-smart-proxy", "toggleProxyBtn", "Disabled (Direct)"} {
		if !strings.Contains(preloadScript, want) {
			t.Errorf("multi-account preload script missing %q", want)
		}
	}
}
