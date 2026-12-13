package finder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ScanExtensions discovers Antigravity VS Code extensions across all platforms.
// All extension parent directories are derived dynamically from OS environment variables.
func ScanExtensions() []FoundTarget {
	var results []FoundTarget
	seen := make(map[string]bool)

	for _, extParent := range discoverExtensionParentDirs() {
		entries, err := os.ReadDir(extParent)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			extDir := filepath.Clean(filepath.Join(extParent, entry.Name()))
			if seen[extDir] {
				continue
			}
			seen[extDir] = true

			if ok := isAntigravityExtension(extDir); ok {
				results = append(results, FoundTarget{
					Category: CategoryExtension,
					Path:     extDir,
					Method:   "Extension Directory (package.json validated)",
				})
			}
		}
	}

	return results
}

// ScanAppExtensions checks an IDE application folder for bundled Antigravity extensions
func ScanAppExtensions(appDir string) []FoundTarget {
	var results []FoundTarget
	candidates := []string{
		filepath.Join(appDir, "resources", "app", "extensions"),
		filepath.Join(appDir, "Contents", "Resources", "app", "extensions"),
	}

	for _, extDir := range candidates {
		entries, err := os.ReadDir(extDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			candidate := filepath.Join(extDir, entry.Name())
			if isAntigravityExtension(candidate) {
				results = append(results, FoundTarget{
					Category: CategoryExtension,
					Path:     candidate,
					Method:   fmt.Sprintf("Bundled IDE Extension (%s)", entry.Name()),
				})
			}
		}
	}

	return results
}

// discoverExtensionParentDirs returns all directories that may contain VS Code extensions.
// All paths are derived from OS environment — no hardcoded paths.
func discoverExtensionParentDirs() []string {
	home, _ := os.UserHomeDir()
	seen := make(map[string]bool)
	var dirs []string

	add := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			return
		}
		seen[clean] = true
		if fi, err := os.Stat(clean); err == nil && fi.IsDir() {
			dirs = append(dirs, clean)
		}
	}

	// 1. Collect config roots from OS environment
	var configRoots []string
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		configRoots = append(configRoots, xdg)
	}
	if home != "" {
		configRoots = append(configRoots,
			filepath.Join(home, ".config"),
			filepath.Join(home, ".vscode"),        // standard VSCode location
			filepath.Join(home, ".vscode-server"), // remote server
			filepath.Join(home, "Library", "Application Support"), // macOS
		)
		// Add .vscode/extensions directly (it's a well-known non-path name)
		add(filepath.Join(home, ".vscode", "extensions"))
		add(filepath.Join(home, ".vscode-server", "extensions"))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		configRoots = append(configRoots, appData)
	}

	// 2. Scan config roots dynamically for any app that has an extensions/ subdir
	for _, root := range configRoots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			// Check any directory that could be a VS Code-compatible app
			extDir := filepath.Join(root, entry.Name(), "extensions")
			add(extDir)
		}
	}

	return dirs
}

// isAntigravityExtension validates a directory as an Antigravity-related extension
// by reading its package.json. Returns true if publisher, name, or displayName
// indicate Google/Antigravity tooling.
func isAntigravityExtension(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}

	var pkg map[string]interface{}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return false
	}

	publisher, _ := pkg["publisher"].(string)
	name, _ := pkg["name"].(string)
	displayName, _ := pkg["displayName"].(string)
	description, _ := pkg["description"].(string)

	combined := strings.ToLower(publisher + " " + name + " " + displayName + " " + description)

	return strings.Contains(combined, "antigravity") ||
		strings.Contains(combined, "cloudcode") ||
		strings.Contains(combined, "google cloud code") ||
		(strings.Contains(combined, "google") && strings.Contains(combined, "gemini"))
}
