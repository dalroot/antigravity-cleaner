package patcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FindRemoteServerLanguageServers discovers language_server binaries inside Remote SSH / WSL2
// server directories (~/.antigravity-server, ~/.vscode-server, ~/.cursor-server, ~/.windsurf-server).
func FindRemoteServerLanguageServers() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}

	roots := []string{
		filepath.Join(home, ".antigravity-server"),
		filepath.Join(home, ".vscode-server"),
		filepath.Join(home, ".cursor-server"),
		filepath.Join(home, ".windsurf-server"),
		filepath.Join(home, ".vscode-remote"),
	}

	seen := make(map[string]bool)
	var results []string

	for _, root := range roots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d == nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if name == "node_modules" || name == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			base := d.Name()
			if base == "language_server" || strings.HasPrefix(base, "language_server_") {
				if strings.HasSuffix(base, ".agybak") || strings.HasSuffix(base, ".bak") || strings.HasSuffix(base, ".old") {
					return nil
				}
				clean := filepath.Clean(p)
				if !seen[clean] {
					seen[clean] = true
					results = append(results, clean)
				}
			}
			return nil
		})
	}
	return results
}

// PatchRemoteServerLanguageServers patches all discovered Remote SSH / WSL2 language_server binaries.
func PatchRemoteServerLanguageServers() (string, error) {
	targets := FindRemoteServerLanguageServers()
	if len(targets) == 0 {
		return "No Remote SSH / WSL2 server binaries found", nil
	}

	var patched int
	var errs []string
	for _, t := range targets {
		if _, err := PatchSingleLanguageServer(t); err == nil {
			patched++
		} else {
			errs = append(errs, fmt.Sprintf("%s: %v", t, err))
		}
	}

	if patched == 0 && len(errs) > 0 {
		return "", fmt.Errorf("failed to patch remote server binaries: %s", strings.Join(errs, "; "))
	}
	return fmt.Sprintf("Remote SSH / WSL2 servers: %d/%d binaries unlocked", patched, len(targets)), nil
}
