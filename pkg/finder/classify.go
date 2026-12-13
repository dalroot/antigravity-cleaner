package finder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ClassifyBinary determines the TargetCategory of a binary path,
// taking into account surrounding application structure (app.asar, product.json, etc.)
// to accurately distinguish between Antigravity IDE and Standalone Hub.
func ClassifyBinary(binPath string) TargetCategory {
	base := strings.ToLower(filepath.Base(binPath))
	base = strings.TrimSuffix(base, ".exe")

	if strings.Contains(base, "language_server") {
		return CategoryLanguageServer
	}
	if base == "agy" {
		return CategoryCLI
	}

	// If binary is explicitly named antigravity-ide
	if strings.Contains(base, "antigravity-ide") {
		return CategoryIDE
	}

	// For binaries named "antigravity" or similar, inspect parent installation tree
	appDir := findAppRootFromBinary(binPath)
	if appDir != "" {
		return ClassifyAppDir(appDir)
	}

	// Fallback if no surrounding structure found
	if strings.Contains(base, "antigravity") {
		return CategoryHub
	}

	return CategoryIDE
}

// ClassifyAppDir inspects the contents and metadata of an application root folder
// to definitively distinguish Antigravity IDE from Standalone Hub.
func ClassifyAppDir(appDir string) TargetCategory {
	// 1. Check for product.json (IDE metadata)
	productCandidates := []string{
		filepath.Join(appDir, "resources", "app", "product.json"),
		filepath.Join(appDir, "resources", "app", "out", "product.json"),
		filepath.Join(appDir, "Contents", "Resources", "app", "product.json"), // macOS
		filepath.Join(appDir, "product.json"),
	}

	for _, p := range productCandidates {
		if isIDEProductJSON(p) {
			return CategoryIDE
		}
	}

	// 2. Check for Standalone Hub signatures:
	// - resources/app.asar exists
	// - resources/bin/language_server exists
	// - app-update.yml exists with antigravity-updater
	asarCandidates := []string{
		filepath.Join(appDir, "resources", "app.asar"),
		filepath.Join(appDir, "Contents", "Resources", "app.asar"), // macOS
	}
	for _, asar := range asarCandidates {
		if fi, err := os.Stat(asar); err == nil && !fi.IsDir() {
			return CategoryHub
		}
	}

	// 3. Check folder name as secondary hint
	baseDir := strings.ToLower(filepath.Base(appDir))
	if strings.Contains(baseDir, "ide") {
		return CategoryIDE
	}

	return CategoryHub
}

// ClassifyProcess inspects a running process, its executable, and its command line
// to determine whether it is Hub, IDE, Language Server, or CLI.
func ClassifyProcess(pid int, exePath, cmdline string) TargetCategory {
	base := strings.ToLower(filepath.Base(exePath))
	base = strings.TrimSuffix(base, ".exe")

	if strings.Contains(base, "language_server") {
		return CategoryLanguageServer
	}
	if base == "agy" {
		return CategoryCLI
	}

	lowerCmd := strings.ToLower(cmdline)
	if strings.Contains(lowerCmd, "--subclient_type hub") || strings.Contains(lowerCmd, "app.asar") {
		return CategoryHub
	}
	if strings.Contains(lowerCmd, "antigravity-ide") || strings.Contains(lowerCmd, ".antigravity-ide") {
		return CategoryIDE
	}

	// Inspect the executable's installation directory
	return ClassifyBinary(exePath)
}

// findAppRootFromBinary navigates up the directory hierarchy looking for the Electron/VSCode app root
func findAppRootFromBinary(binPath string) string {
	dir := filepath.Dir(binPath)
	// Check up to 3 levels up
	curr := dir
	for i := 0; i < 4; i++ {
		// App root typically contains "resources" or "Contents" (macOS)
		if fi, err := os.Stat(filepath.Join(curr, "resources")); err == nil && fi.IsDir() {
			return curr
		}
		if fi, err := os.Stat(filepath.Join(curr, "Contents")); err == nil && fi.IsDir() {
			return curr
		}
		parent := filepath.Dir(curr)
		if parent == curr {
			break
		}
		curr = parent
	}
	return dir
}

// isIDEProductJSON checks if a product.json belongs specifically to Antigravity IDE
func isIDEProductJSON(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	var meta map[string]interface{}
	if err := json.Unmarshal(data, &meta); err != nil {
		return false
	}

	// Check applicationName
	if appName, ok := meta["applicationName"].(string); ok {
		if strings.Contains(strings.ToLower(appName), "ide") {
			return true
		}
	}

	// Check nameShort or nameLong
	for _, key := range []string{"nameShort", "nameLong"} {
		if val, ok := meta[key].(string); ok {
			if strings.Contains(strings.ToLower(val), "ide") {
				return true
			}
		}
	}

	// Check dataFolderName
	if dataFolder, ok := meta["dataFolderName"].(string); ok {
		if strings.Contains(strings.ToLower(dataFolder), "ide") {
			return true
		}
	}

	return false
}
