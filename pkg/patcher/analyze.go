package patcher

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AnalyzeBinaryFile performs a read-only inspection of a Go binary (language_server or agy)
// and returns a human-readable report of both legacy gates and adaptive .gopclntab free-tier gates.
func AnalyzeBinaryFile(binPath string) (string, error) {
	if binPath == "" {
		binPath = FindLanguageServer()
		if binPath == "" {
			return "", fmt.Errorf("no binary path provided and language_server not found")
		}
	}

	data, err := os.ReadFile(binPath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", binPath, err)
	}

	var lines []string
	lines = append(lines, fmt.Sprintf("Target: %s (%d bytes)", binPath, len(data)))

	// 1. Legacy byte-pattern gates
	for _, g := range []BinaryGate{managerGateX64, managerGateX64Disp32, managerGateARM64, cliGateX64, cliGateARM64} {
		if idx := g.Patched.Find(data); idx != -1 {
			lines = append(lines, fmt.Sprintf("  [patched]   %s @ 0x%x", g.Name, idx))
		} else if idx := g.Unpatched.Find(data); idx != -1 {
			lines = append(lines, fmt.Sprintf("  [unpatched] %s @ 0x%x", g.Name, idx))
		}
	}

	// 2. Adaptive .gopclntab free-tier gate
	analyses, err := AnalyzeFreeTierBinary(data)
	if err != nil {
		lines = append(lines, fmt.Sprintf("  [error]     free-tier (.gopclntab): %v", err))
	} else {
		for _, a := range analyses {
			diff := ""
			if len(a.BeforeBytes) > 0 && len(a.AfterBytes) > 0 {
				diff = fmt.Sprintf(" (%s -> %s)", hex.EncodeToString(a.BeforeBytes), hex.EncodeToString(a.AfterBytes))
			}
			lines = append(lines, fmt.Sprintf("  [%-9s] free-tier %s/%s (%s) @ 0x%x%s",
				a.Status, a.Format, a.Arch, filepath.Base(a.FnName), a.BranchOffset, diff))
		}
	}

	// 3. Embedded plugin credential proxy probe (read-only; additive for v2.42+)
	if slices, sErr := inspectBinarySlices(data, []string{
		"sandbox/proxy.New",
		"sandbox/proxy.safeDialControl",
		"sandbox/proxy.isBlockedIP",
		"net/http.ProxyFromEnvironment",
	}); sErr == nil {
		for _, s := range slices {
			pNew, okNew := s.Funcs["sandbox/proxy.New"]
			sDial, okDial := s.Funcs["sandbox/proxy.safeDialControl"]
			_, okPFE := s.Funcs["net/http.ProxyFromEnvironment"]
			if okNew || okDial {
				lines = append(lines, fmt.Sprintf("  [detected ] plugin-proxy %s/%s: proxy.New=%v(0x%x..0x%x) safeDialControl=%v(0x%x..0x%x) ProxyFromEnv=%v",
					s.Format, s.Arch, okNew, pNew.Start, pNew.End, okDial, sDial.Start, sDial.End, okPFE))
			}
		}
	}

	return strings.Join(lines, "\n"), nil
}
