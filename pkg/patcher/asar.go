package patcher

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	// asarConsoleTarget: Original console transport configuration in electron-log
	// "format: DEFAULT_FORMAT,\n    level: 'silly'," (39 bytes)
	asarConsoleTarget = []byte("format: DEFAULT_FORMAT,\n    level: 'silly',")
	// asarConsolePatched: Zero-Log configuration with exact same length (39 bytes)
	asarConsolePatched = []byte("format: DEFAULT_FORMAT,\n    level: false,  ")

	// asarWriteFnTarget: Original unshielded writeFn (147 bytes)
	asarWriteFnTarget = []byte("    writeFn({ message }) {\n" +
		"      const consoleLogFn = consoleMethods[message.level] || consoleMethods.info;\n" +
		"      consoleLogFn(...message.data);\n" +
		"    },")

	// asarWriteFnPatched: Zero-Log shielded writeFn wrapped in try/catch with exact same length (151 bytes)
	asarWriteFnPatched = []byte("    writeFn({ message }) {\n" +
		"      try { (consoleMethods[message.level] || consoleMethods.info)(...message.data); } catch (_) {}\n" +
		"                      " + "},")

	// asarUpdaterTarget: electron-updater initialization in dist/updater.js (127 bytes)
	asarUpdaterTarget = []byte("function initAutoUpdater(isHeadless, settingsService) {\n    // In dev mode (npm start), electron-updater skips checks because the app")
	// asarUpdaterPatched: Anti-Update shield neutralizing silent background updates with exact same length (127 bytes)
	asarUpdaterPatched = []byte("function initAutoUpdater(isHeadless, settingsService) {\n    return; // In dev mode (npm start), electron-updater skips checks because")

	// asarUpdaterV239Target: electron-updater initialization in dist/updater.js for Antigravity v2.39.0+ (107 bytes)
	asarUpdaterV239Target = []byte("function initAutoUpdater(isHeadless, settingsService) {\n    installingUpdate = false;\n    // In dev mode")
	// asarUpdaterV239Patched: Anti-Update shield for v2.39.0+ with exact same length (107 bytes)
	asarUpdaterV239Patched = []byte("function initAutoUpdater(isHeadless, settingsService) {\n    return;                  \n    // In dev mode")

	updaterVariants = []struct {
		target  []byte
		patched []byte
	}{
		{asarUpdaterTarget, asarUpdaterPatched},
		{asarUpdaterV239Target, asarUpdaterV239Patched},
	}
)

// FindAntigravityAsar searches for app.asar in standard Antigravity installation paths
func FindAntigravityAsar() string {
	home, _ := os.UserHomeDir()

	candidates := []string{
		filepath.Join(home, "Applications", "Antigravity", "resources", "app.asar"),
		filepath.Join(home, "Applications", "antigravity", "resources", "app.asar"),
		filepath.Join(home, "Applications", "Antigravity-x64", "resources", "app.asar"),
		filepath.Join(home, "antigravity", "resources", "app.asar"),
		"/usr/share/antigravity-ide/resources/app.asar",
		"/usr/share/antigravity/resources/app.asar",
		"/opt/antigravity/resources/app.asar",
		"/opt/Antigravity/resources/app.asar",
		"/opt/antigravity-ide/resources/app.asar",
		"/opt/Antigravity IDE/resources/app.asar",
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Antigravity", "resources", "app.asar"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Antigravity IDE", "resources", "app.asar"),
		"/Applications/Antigravity.app/Contents/Resources/app.asar",
		"/Applications/Antigravity IDE.app/Contents/Resources/app.asar",
	}

	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

// PatchAsarZeroLog applies the Zero-Log shield to app.asar, silencing console logging and broken-pipe EIO popups
func PatchAsarZeroLog(asarPath string) (string, error) {
	if asarPath == "" {
		asarPath = FindAntigravityAsar()
		if asarPath == "" {
			return "", fmt.Errorf("Antigravity app.asar not found")
		}
	}

	data, err := os.ReadFile(asarPath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", asarPath, err)
	}

	// Check if already patched
	if bytes.Contains(data, asarConsolePatched) {
		return fmt.Sprintf("Already patched: %s (Zero-Log active)", filepath.Base(asarPath)), nil
	}

	idxConsole := bytes.Index(data, asarConsoleTarget)
	if idxConsole == -1 {
		// If level is already false or modified
		if bytes.Contains(data, []byte("level: false")) {
			return fmt.Sprintf("Already patched: %s (Zero-Log active)", filepath.Base(asarPath)), nil
		}
		return "", fmt.Errorf("console transport target signature not found in %s", filepath.Base(asarPath))
	}

	// Create backup
	if _, err := BackupFile(asarPath); err != nil {
		return "", fmt.Errorf("backup failed: %w", err)
	}

	patched := make([]byte, len(data))
	copy(patched, data)

	// 1. Patch console level: 'silly' -> level: false
	copy(patched[idxConsole:idxConsole+len(asarConsolePatched)], asarConsolePatched)

	// 2. Patch writeFn if present
	idxWrite := bytes.Index(patched, asarWriteFnTarget)
	if idxWrite != -1 && len(asarWriteFnTarget) == len(asarWriteFnPatched) {
		copy(patched[idxWrite:idxWrite+len(asarWriteFnPatched)], asarWriteFnPatched)
	}

	// 3. Patch initAutoUpdater if present (Anti-Update Shield)
	for _, v := range updaterVariants {
		if idxUpdater := bytes.Index(patched, v.target); idxUpdater != -1 && len(v.target) == len(v.patched) {
			copy(patched[idxUpdater:idxUpdater+len(v.patched)], v.patched)
			break
		}
	}

	// 4. Optional, idempotent wcvBrowserRegistry audio-state-changed null-guard
	patchWcvAudioStateNullGuard(patched)

	if err := AtomicWrite(asarPath, patched); err != nil {
		return "", fmt.Errorf("failed to write patched app.asar: %w", err)
	}

	// Also neutralize app-update.yml alongside app.asar if present
	neutralizeAppUpdateYml(asarPath)

	ClearIdeCache()

	if err := SyncAsarIntegrity(asarPath); err != nil {
		return "", fmt.Errorf("patched %s, but failed to sync ASAR integrity: %w", filepath.Base(asarPath), err)
	}

	return fmt.Sprintf("Successfully applied Zero-Log Shield & Anti-Update Shield to %s", filepath.Base(asarPath)), nil
}

// NeutralizeAppUpdateYml neutralizes app-update.yml to prevent Google background updates
func neutralizeAppUpdateYml(asarPath string) {
	ymlPath := filepath.Join(filepath.Dir(asarPath), "app-update.yml")
	if fi, err := os.Stat(ymlPath); err == nil && !fi.IsDir() {
		data, err := os.ReadFile(ymlPath)
		if err == nil && !bytes.Contains(data, []byte("127.0.0.1:0")) {
			_, _ = BackupFile(ymlPath)
			neutralized := "provider: generic\nurl: http://127.0.0.1:0/\nupdaterCacheDirName: antigravity-updater\n"
			_ = AtomicWrite(ymlPath, []byte(neutralized))
		}
	}
}

// PatchAsarAntiUpdate explicitly freezes background updates by patching app.asar and app-update.yml
func PatchAsarAntiUpdate(asarPath string) (string, error) {
	if asarPath == "" {
		asarPath = FindAntigravityAsar()
		if asarPath == "" {
			return "", fmt.Errorf("Antigravity app.asar not found")
		}
	}

	data, err := os.ReadFile(asarPath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", asarPath, err)
	}

	idxUpdater := -1
	var matchedPatched []byte
	for _, v := range updaterVariants {
		if idx := bytes.Index(data, v.target); idx != -1 && len(v.target) == len(v.patched) {
			idxUpdater = idx
			matchedPatched = v.patched
			break
		}
	}
	if idxUpdater == -1 {
		for _, v := range updaterVariants {
			if bytes.Contains(data, v.patched) {
				neutralizeAppUpdateYml(asarPath)
				return fmt.Sprintf("Already patched: %s (Anti-Update Shield active)", filepath.Base(asarPath)), nil
			}
		}
		neutralizeAppUpdateYml(asarPath)
		return fmt.Sprintf("Note: initAutoUpdater target signature not found in %s, neutralized app-update.yml", filepath.Base(asarPath)), nil
	}

	if _, err := BackupFile(asarPath); err != nil {
		return "", fmt.Errorf("backup failed: %w", err)
	}

	patched := make([]byte, len(data))
	copy(patched, data)
	copy(patched[idxUpdater:idxUpdater+len(matchedPatched)], matchedPatched)

	if err := AtomicWrite(asarPath, patched); err != nil {
		return "", fmt.Errorf("failed to write patched app.asar: %w", err)
	}

	neutralizeAppUpdateYml(asarPath)
	ClearIdeCache()

	if err := SyncAsarIntegrity(asarPath); err != nil {
		return "", fmt.Errorf("patched %s, but failed to sync ASAR integrity: %w", filepath.Base(asarPath), err)
	}

	return fmt.Sprintf("Successfully applied Anti-Update Shield to %s (background updates permanently frozen)", filepath.Base(asarPath)), nil
}

// CheckAsarPatchStatus checks whether app.asar has the Zero-Log and Anti-Update patches applied.
func CheckAsarPatchStatus(asarPath string) (zeroLog bool, antiUpdate bool) {
	if asarPath == "" {
		asarPath = FindAntigravityAsar()
		if asarPath == "" {
			return false, false
		}
	}

	data, err := os.ReadFile(asarPath)
	if err != nil {
		return false, false
	}

	zeroLog = bytes.Contains(data, asarConsolePatched) || bytes.Contains(data, []byte("level: false"))
	for _, v := range updaterVariants {
		if bytes.Contains(data, v.patched) {
			antiUpdate = true
			break
		}
	}
	return zeroLog, antiUpdate
}


// SyncAsarIntegrity recomputes the ASAR header SHA-256 and updates platform integrity metadata
// (Antigravity.exe INTEGRITY/ELECTRONASAR on Windows, Contents/Info.plist ElectronAsarIntegrity
// on macOS; no-op on Linux).
func SyncAsarIntegrity(asarPath string) error {
	if asarPath == "" {
		asarPath = FindAntigravityAsar()
		if asarPath == "" {
			return nil
		}
	}

	switch runtime.GOOS {
	case "windows":
		exePath := filepath.Join(filepath.Dir(filepath.Dir(asarPath)), "Antigravity.exe")
		if fi, err := os.Stat(exePath); err != nil || fi.IsDir() {
			return nil
		}
		sha256Hex, err := computeAsarHeaderSha256(asarPath)
		if err != nil {
			return err
		}
		return SyncWindowsExeAsarIntegrity(exePath, sha256Hex)
	case "darwin":
		plistPath := filepath.Join(filepath.Dir(filepath.Dir(asarPath)), "Info.plist")
		if fi, err := os.Stat(plistPath); err != nil || fi.IsDir() {
			return nil
		}
		sha256Hex, err := computeAsarHeaderSha256(asarPath)
		if err != nil {
			return err
		}
		if err := syncMacOSInfoPlistAsarIntegrity(plistPath, sha256Hex); err != nil {
			return err
		}
		return ResignDarwinAppBundle(plistPath)
	default:
		return nil
	}
}

func computeAsarHeaderSha256(asarPath string) (string, error) {
	data, err := os.ReadFile(asarPath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s for ASAR integrity: %w", asarPath, err)
	}
	if len(data) < 16 {
		return "", fmt.Errorf("invalid asar: file too small (%d bytes)", len(data))
	}
	u0 := binary.LittleEndian.Uint32(data[0:4])
	headerSize := binary.LittleEndian.Uint32(data[4:8])
	strLen := binary.LittleEndian.Uint32(data[12:16])
	if u0 != 4 {
		return "", fmt.Errorf("invalid asar: unexpected first pickle word %d", u0)
	}
	payloadBase := uint64(8) + uint64(headerSize)
	if payloadBase > uint64(len(data)) || uint64(16)+uint64(strLen) > payloadBase {
		return "", fmt.Errorf("invalid asar: corrupt header lengths")
	}

	integrity := computeAsarIntegrity(data[16 : 16+strLen])
	hashHex, _ := integrity["hash"].(string)
	if !isValidSha256Hex(hashHex) {
		return "", fmt.Errorf("failed to compute valid ASAR header SHA-256")
	}
	return hashHex, nil
}

func syncMacOSInfoPlistAsarIntegrity(plistPath, newAsarHeaderSha256 string) error {
	if !isValidSha256Hex(newAsarHeaderSha256) {
		return fmt.Errorf("invalid SHA-256 hex digest: %q", newAsarHeaderSha256)
	}
	newDigest := strings.ToLower(newAsarHeaderSha256)

	data, err := os.ReadFile(plistPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", plistPath, err)
	}

	text := string(data)
	keyIdx := strings.Index(text, "<key>ElectronAsarIntegrity</key>")
	if keyIdx == -1 {
		return nil
	}

	outerStart, outerEnd, ok := findNextPlistDict(text, keyIdx)
	if !ok {
		return fmt.Errorf("malformed ElectronAsarIntegrity dict in %s", plistPath)
	}

	outerDict := text[outerStart:outerEnd]
	asarKeyIdx := findPlistAppAsarKey(outerDict)
	if asarKeyIdx == -1 {
		return nil
	}

	entryRelStart, entryRelEnd, ok := findNextPlistDict(outerDict, asarKeyIdx)
	if !ok {
		return fmt.Errorf("malformed app.asar dict in ElectronAsarIntegrity in %s", plistPath)
	}

	entryDict := outerDict[entryRelStart:entryRelEnd]
	if algVal, hasAlg := readPlistStringForKey(entryDict, "algorithm"); hasAlg && !strings.EqualFold(algVal, "SHA256") {
		return fmt.Errorf("unexpected ASAR integrity algorithm %q in %s", algVal, plistPath)
	}

	oldDigest, strValStart, strValEnd, ok := findPlistStringSpanForKey(entryDict, "hash")
	if !ok {
		return fmt.Errorf("missing hash key in ElectronAsarIntegrity in %s", plistPath)
	}
	if !isValidSha256Hex(oldDigest) {
		return fmt.Errorf("unexpected ASAR integrity digest %q in %s", oldDigest, plistPath)
	}
	if strings.EqualFold(oldDigest, newDigest) {
		return nil
	}

	absStart := outerStart + entryRelStart + strValStart
	absEnd := outerStart + entryRelStart + strValEnd
	updated := make([]byte, 0, len(data)-len(oldDigest)+len(newDigest))
	updated = append(updated, data[:absStart]...)
	updated = append(updated, newDigest...)
	updated = append(updated, data[absEnd:]...)

	if _, err := BackupFile(plistPath); err != nil {
		return fmt.Errorf("failed to backup %s: %w", plistPath, err)
	}
	if err := AtomicWrite(plistPath, updated); err != nil {
		return fmt.Errorf("failed to write updated %s: %w", plistPath, err)
	}
	return nil
}

func findNextPlistDict(s string, from int) (int, int, bool) {
	rel := strings.Index(s[from:], "<dict>")
	if rel == -1 {
		return 0, 0, false
	}
	start := from + rel
	depth := 0
	pos := start
	for pos < len(s) {
		nextOpen := strings.Index(s[pos:], "<dict>")
		nextClose := strings.Index(s[pos:], "</dict>")
		if nextClose == -1 {
			return 0, 0, false
		}
		if nextOpen != -1 && nextOpen < nextClose {
			depth++
			pos += nextOpen + len("<dict>")
		} else {
			depth--
			end := pos + nextClose + len("</dict>")
			if depth == 0 {
				return start, end, true
			}
			pos = end
		}
	}
	return 0, 0, false
}

func findPlistAppAsarKey(dictStr string) int {
	pos := 0
	for pos < len(dictStr) {
		kStartRel := strings.Index(dictStr[pos:], "<key>")
		if kStartRel == -1 {
			return -1
		}
		kStart := pos + kStartRel
		kEndRel := strings.Index(dictStr[kStart:], "</key>")
		if kEndRel == -1 {
			return -1
		}
		keyName := strings.TrimSpace(dictStr[kStart+len("<key>") : kStart+kEndRel])
		norm := strings.ReplaceAll(keyName, "\\", "/")
		if norm == "app.asar" || strings.HasSuffix(norm, "/app.asar") {
			return kStart
		}
		pos = kStart + kEndRel + len("</key>")
	}
	return -1
}

func findPlistStringSpanForKey(dictStr, key string) (val string, start int, end int, ok bool) {
	tag := "<key>" + key + "</key>"
	kIdx := strings.Index(dictStr, tag)
	if kIdx == -1 {
		return "", 0, 0, false
	}
	afterKey := kIdx + len(tag)
	sRel := strings.Index(dictStr[afterKey:], "<string>")
	if sRel == -1 {
		return "", 0, 0, false
	}
	valStart := afterKey + sRel + len("<string>")
	eRel := strings.Index(dictStr[valStart:], "</string>")
	if eRel == -1 {
		return "", 0, 0, false
	}
	valEnd := valStart + eRel
	return strings.TrimSpace(dictStr[valStart:valEnd]), valStart, valEnd, true
}

func readPlistStringForKey(dictStr, key string) (string, bool) {
	val, _, _, ok := findPlistStringSpanForKey(dictStr, key)
	return val, ok
}

// patchWcvAudioStateNullGuard applies an optional, idempotent, exact-length null-guard
// to wcvBrowserRegistry lookups inside 'audio-state-changed' handlers.
// Returns true if a patch was applied, false if absent or already guarded.
func patchWcvAudioStateNullGuard(data []byte) bool {
	eventTokens := [][]byte{
		[]byte("'audio-state-changed'"),
		[]byte(`"audio-state-changed"`),
	}

	applied := false
	for _, tok := range eventTokens {
		offset := 0
		for offset < len(data) {
			rel := bytes.Index(data[offset:], tok)
			if rel == -1 {
				break
			}
			evtIdx := offset + rel
			offset = evtIdx + len(tok)

			winEnd := evtIdx + 1024
			if winEnd > len(data) {
				winEnd = len(data)
			}
			win := data[evtIdx:winEnd]

			regRel := bytes.Index(win, []byte("wcvBrowserRegistry"))
			if regRel == -1 {
				continue
			}

			// Idempotency check: skip if already guarded in this handler window.
			if bytes.Contains(win, []byte("wcvBrowserRegistry?.")) ||
				bytes.Contains(win, []byte("?.")) {
				continue
			}

			if guardWcvRegistryWindow(win, regRel) {
				applied = true
			}
		}
	}
	return applied
}

func guardWcvRegistryWindow(win []byte, regRel int) bool {
	getMarker := []byte("wcvBrowserRegistry.get(")
	if !bytes.HasPrefix(win[regRel:], getMarker) {
		return false
	}

	// Find matching ')' for wcvBrowserRegistry.get(...)
	depth := 0
	closeIdx := -1
	for i := regRel + len(getMarker) - 1; i < len(win); i++ {
		switch win[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				closeIdx = i
			}
		}
		if closeIdx != -1 {
			break
		}
	}
	if closeIdx == -1 {
		return false
	}

	// Case 1: Direct property chain `wcvBrowserRegistry.get(...).prop`
	if closeIdx+1 < len(win) && win[closeIdx+1] == '.' {
		if spaceIdx := findRemovableSpaceBefore(win, regRel); spaceIdx != -1 {
			return insertOptionalChainingInPlace(win, spaceIdx, closeIdx+1)
		}
		return false
	}

	// Case 2: Variable assignment `const x = wcvBrowserRegistry.get(...); ... x.prop`
	lineStart := bytes.LastIndexByte(win[:regRel], '\n')
	if lineStart == -1 {
		lineStart = 0
	} else {
		lineStart++
	}
	assignPrefix := win[lineStart:regRel]
	eqRel := bytes.LastIndex(assignPrefix, []byte("= "))
	if eqRel == -1 {
		return false
	}
	spaceIdx := lineStart + eqRel + 1

	lhs := bytes.TrimSpace(assignPrefix[:eqRel])
	fields := bytes.Fields(lhs)
	if len(fields) == 0 {
		return false
	}
	varName := fields[len(fields)-1]
	if len(varName) == 0 {
		return false
	}

	// Find `varName.` after closeIdx
	target := append(append([]byte(nil), varName...), '.')
	useRel := bytes.Index(win[closeIdx+1:], target)
	if useRel == -1 {
		return false
	}
	dotIdx := closeIdx + 1 + useRel + len(varName)
	return insertOptionalChainingInPlace(win, spaceIdx, dotIdx)
}

func findRemovableSpaceBefore(win []byte, beforeIdx int) int {
	start := 0
	if beforeIdx > 128 {
		start = beforeIdx - 128
	}
	segment := win[start:beforeIdx]
	for _, pat := range [][]byte{[]byte("= "), []byte("=> "), []byte(", "), []byte("; ")} {
		if idx := bytes.LastIndex(segment, pat); idx != -1 {
			return start + idx + len(pat) - 1
		}
	}
	return -1
}

func insertOptionalChainingInPlace(win []byte, spaceIdx, dotIdx int) bool {
	if spaceIdx < 0 || dotIdx <= spaceIdx || dotIdx >= len(win) || win[spaceIdx] != ' ' || win[dotIdx] != '.' {
		return false
	}
	copy(win[spaceIdx:dotIdx-1], win[spaceIdx+1:dotIdx])
	win[dotIdx-1] = '?'
	return true
}
