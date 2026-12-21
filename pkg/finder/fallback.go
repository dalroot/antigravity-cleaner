package finder

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// FallbackFinder provides dynamic discovery on unsupported/generic operating systems
type FallbackFinder struct{}

func (f *FallbackFinder) DiscoverAll() []FoundTarget {
	return f.DiscoverWithLog(nil)
}

func (f *FallbackFinder) DiscoverWithLog(logger LogFunc) []FoundTarget {
	var results []FoundTarget
	if logger != nil {
		logger("🔍 [Fallback] Scanning PATH for binaries...")
	}

	for _, name := range []string{"antigravity-app", "antigravity", "antigravity-ide", "agy", "language_server"} {
		if path, err := exec.LookPath(name); err == nil {
			if realPath, size, ok := ResolveRegularFile(path); ok && ValidateBinary(realPath) {
				cat := CategoryIDE
				base := strings.ToLower(filepath.Base(realPath))
				if strings.Contains(base, "language_server") {
					cat = CategoryLanguageServer
				} else if base == "agy" {
					cat = CategoryCLI
				}
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   "Fallback PATH Lookup",
					Size:     size,
				})
			}
		}
	}

	return DeduplicateTargets(results)
}
