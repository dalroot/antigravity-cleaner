package patcher

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// BinaryGate defines byte patterns for checking and patching binaries
type BinaryGate struct {
	Name        string
	Unpatched   *Pattern
	Patched     *Pattern
	Replacement []byte
	Offset      int
}

var (
	managerGateX64 = func() BinaryGate {
		u, _ := ParsePattern("80 78 08 00 74 ?? 48 8b ?? 24 ?? 48 89 ?? 60")
		p, _ := ParsePattern("c6 40 08 01 90 90 48 8b ?? 24 ?? 48 89 ?? 60")
		r, _ := hex.DecodeString("c64008019090")
		return BinaryGate{
			Name:        "language_server hasValidAuth=true (x64)",
			Unpatched:   u,
			Patched:     p,
			Replacement: r,
			Offset:      0,
		}
	}()

	// Antigravity 2.42+ enlarged the stack frame of authclient.(*PersonalAuthValidator).Validate,
	// switching `mov rdx, [rsp+disp8]` to `mov rdx, [rsp+disp32]`.
	managerGateX64Disp32 = func() BinaryGate {
		u, _ := ParsePattern("80 78 08 00 74 ?? 48 8b 94 24 ?? ?? ?? ?? 48 89 50 60")
		p, _ := ParsePattern("c6 40 08 01 90 90 48 8b 94 24 ?? ?? ?? ?? 48 89 50 60")
		r, _ := hex.DecodeString("c64008019090")
		return BinaryGate{
			Name:        "language_server hasValidAuth=true (x64, disp32)",
			Unpatched:   u,
			Patched:     p,
			Replacement: r,
			Offset:      0,
		}
	}()

	managerGateARM64 = func() BinaryGate {
		u, _ := ParsePattern("03 20 40 39 ?? ?? ?? 36 ?? ?? ?? ?? 03 10 06 a9")
		p, _ := ParsePattern("23 00 80 52 03 20 00 39 ?? ?? ?? ?? 03 10 06 a9")
		r, _ := hex.DecodeString("2300805203200039")
		return BinaryGate{
			Name:        "language_server hasValidAuth=true (arm64)",
			Unpatched:   u,
			Patched:     p,
			Replacement: r,
			Offset:      0,
		}
	}()
)

// FindLanguageServer searches for language_server binary using process inspection and standard locations
func FindLanguageServer() string {
	return FindLanguageServerModular(nil)
}

// PatchSingleLanguageServer patches a specific language_server binary to unlock auth and region checks
func PatchSingleLanguageServer(binPath string) (string, error) {
	lock, err := AcquireFileLock(binPath)
	if err != nil {
		return "", fmt.Errorf("failed to acquire lock for %s: %w", filepath.Base(binPath), err)
	}
	defer func() { _ = lock.Release() }()

	// Verify existing backups/manifests before patching, quarantining any corrupt artifacts
	// while preserving valid .agybak and .pre-multiaccount.bak backups untouched.
	if _, err := VerifyAndQuarantineBackup(binPath); err != nil {
		return "", fmt.Errorf("backup verification failed: %w", err)
	}

	HealPlatformBinaries(filepath.Dir(binPath), nil)

	data, err := os.ReadFile(binPath)
	if err != nil {
		return "", fmt.Errorf("failed to read binary %s: %w", binPath, err)
	}

	// If binPath is a legacy script wrapper, heal the directory and reload the real binary
	if len(data) < 4096 && (strings.HasPrefix(string(data), "#!") || strings.HasPrefix(string(data), "@echo")) {
		HealPlatformBinaries(filepath.Dir(binPath), nil)
		data, err = os.ReadFile(binPath)
		if err != nil {
			return "", fmt.Errorf("failed to read binary %s after healing: %w", binPath, err)
		}
	}

	gates := []BinaryGate{managerGateX64, managerGateX64Disp32, managerGateARM64}
	if runtime.GOARCH == "arm64" {
		gates = []BinaryGate{managerGateARM64, managerGateX64, managerGateX64Disp32}
	}

	patchedData := make([]byte, len(data))
	copy(patchedData, data)

	var applied []string
	var alreadyPatched []string
	authGateFound := false

	for _, g := range gates {
		if idx := g.Unpatched.Find(patchedData); idx != -1 {
			targetIdx := idx + g.Offset
			copy(patchedData[targetIdx:targetIdx+len(g.Replacement)], g.Replacement)
			applied = append(applied, fmt.Sprintf("%s @ 0x%x", g.Name, targetIdx))
			authGateFound = true
			break
		}
		if g.Patched.Find(patchedData) != -1 {
			alreadyPatched = append(alreadyPatched, g.Name)
			authGateFound = true
			break
		}
	}

	// Also apply adaptive Go .gopclntab free-tier region-check bypass (Antigravity 2.40+).
	if ftData, ftAnalyses, ftChanged, ftErr := PatchFreeTierBytes(patchedData); ftErr == nil {
		if ftChanged {
			patchedData = ftData
			for _, a := range ftAnalyses {
				if a.Status == "unpatched" {
					applied = append(applied, fmt.Sprintf("free-tier (%s/%s) @ 0x%x", a.Format, a.Arch, a.BranchOffset))
				}
			}
		} else {
			for _, a := range ftAnalyses {
				if a.Status == "patched" {
					alreadyPatched = append(alreadyPatched, fmt.Sprintf("free-tier (%s/%s)", a.Format, a.Arch))
				}
			}
		}
	}

	// Additive & fail-closed: allow loopback 127.0.0.1 (any port) in sandbox/proxy.safeDialControl
	// so embedded plugins work with local proxy clients (v2rayN, sing-box, Clash, Hiddify) without TUN.
	if ppPatched, ppAlready, ppOff, ppErr := PatchSafeDialLoopbackInBytes(patchedData); ppErr == nil {
		if ppPatched {
			applied = append(applied, fmt.Sprintf("plugin-proxy-loopback @ 0x%x", ppOff))
		} else if ppAlready {
			alreadyPatched = append(alreadyPatched, "plugin-proxy-loopback")
		}
	}

	if len(applied) == 0 {
		if len(alreadyPatched) > 0 {
			msg := fmt.Sprintf("Already patched: %s (%s)", filepath.Base(binPath), strings.Join(alreadyPatched, ", "))
			if !authGateFound {
				msg += " [WARN: hasValidAuth gate not found]"
			}
			return msg, nil
		}
		return "", fmt.Errorf("signature not found in %s (unsupported or already modified build)", filepath.Base(binPath))
	}

	// Create backup before modification
	if _, err := BackupFile(binPath); err != nil {
		return "", fmt.Errorf("backup failed: %w", err)
	}

	if err := AtomicWrite(binPath, patchedData); err != nil {
		return "", fmt.Errorf("atomic write failed: %w", err)
	}

	msg := fmt.Sprintf("Successfully patched %s [%s]", filepath.Base(binPath), strings.Join(applied, ", "))
	if !authGateFound {
		msg += " [WARN: hasValidAuth gate not found]"
	}
	return msg, nil
}

// PatchLanguageServer patches all detected language_server binaries to unlock auth and region checks
func PatchLanguageServer(binPath string) (string, error) {
	if binPath != "" {
		return PatchSingleLanguageServer(binPath)
	}

	rawTargets := FindAllLanguageServers(nil)
	if len(rawTargets) == 0 {
		return "", fmt.Errorf("language_server binary not found in standard paths")
	}

	// Skip compiled enterprise wrapper binaries when their real sibling .bin target is present.
	targetSet := make(map[string]bool, len(rawTargets))
	for _, t := range rawTargets {
		targetSet[filepath.Clean(t)] = true
	}
	var targets []string
	for _, t := range rawTargets {
		clean := filepath.Clean(t)
		if !strings.HasSuffix(clean, ".bin") && !strings.HasSuffix(clean, ".bin.exe") {
			if targetSet[clean+".bin"] || (strings.HasSuffix(clean, ".exe") && targetSet[strings.TrimSuffix(clean, ".exe")+".bin.exe"]) {
				continue
			}
		}
		targets = append(targets, t)
	}
	if len(targets) == 0 {
		targets = rawTargets
	}

	if len(targets) == 1 {
		return PatchSingleLanguageServer(targets[0])
	}

	var patchedCount int
	var details []string
	var failedDetails []string
	var lastErr error

	for _, target := range targets {
		_, err := PatchSingleLanguageServer(target)
		if err == nil {
			patchedCount++
			details = append(details, filepath.Base(filepath.Dir(target))+"/"+filepath.Base(target))
		} else {
			lastErr = err
			failedDetails = append(failedDetails, fmt.Sprintf("%s (%v)", target, err))
		}
	}

	if patchedCount == 0 && lastErr != nil {
		return "", lastErr
	}

	if len(failedDetails) > 0 {
		return fmt.Sprintf("Unlocked %d/%d core binaries (%s); skipped/failed: %s", patchedCount, len(targets), strings.Join(details, ", "), strings.Join(failedDetails, "; ")), nil
	}
	if patchedCount > 1 {
		return fmt.Sprintf("Successfully unlocked %d core binaries across installations", patchedCount), nil
	}
	if len(details) > 0 {
		return fmt.Sprintf("Successfully unlocked: %s", details[0]), nil
	}
	return "Core binary unlocked", nil
}

// CheckLanguageServerStatus checks whether the binary is patched, unpatched, or unknown
func CheckLanguageServerStatus(binPath string) string {
	if binPath == "" {
		binPath = FindLanguageServer()
		if binPath == "" {
			return "Not Installed"
		}
	}

	HealPlatformBinaries(filepath.Dir(binPath), nil)

	data, err := os.ReadFile(binPath)
	if err != nil {
		return "Unreadable"
	}
	if len(data) < 10*1024*1024 {
		if binData, bErr := os.ReadFile(binPath + ".bin"); bErr == nil && len(binData) > len(data) {
			data = binData
		}
	}

	var authStatus string
	for _, g := range []BinaryGate{managerGateX64, managerGateX64Disp32, managerGateARM64} {
		if g.Patched.Find(data) != -1 {
			authStatus = "Patched (" + g.Name + ")"
			break
		}
		if g.Unpatched.Find(data) != -1 {
			authStatus = "Unpatched (Official)"
			break
		}
	}

	if analyses, err := AnalyzeFreeTierBinary(data); err == nil && len(analyses) > 0 {
		for _, a := range analyses {
			if a.Status == "unpatched" {
				return "Unpatched (free-tier)"
			}
		}
		for _, a := range analyses {
			if a.Status == "patched" {
				if authStatus != "" && strings.HasPrefix(authStatus, "Patched") {
					return "Patched (auth + free-tier)"
				}
				return "Patched (free-tier only; hasValidAuth missing)"
			}
		}
	}

	if authStatus != "" {
		return authStatus
	}

	return "Unknown Build"
}
