package patcher

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	channelChangedRe         = regexp.MustCompile(`const\s+isChannelChanged\s*=\s*manifestFetched\s*&&\s*lastInstalledUrl\s*!==\s*releaseBaseUrl;`)
	channelChangedMinifiedRe = regexp.MustCompile(`let\s+([a-zA-Z0-9_$]+)\s*=\s*[^;]+;(\s*[a-zA-Z0-9_$]+\s*&&.{0,400}?\[INSTALL\]\s*Release channel change detected)`)
	channelPatched           = `const isChannelChanged = false; /*patched:channel_lock*/`

	downloadGuardTarget = regexp.MustCompile(`([a-zA-Z0-9_$]+\.appendLine\(\s*['"]\[INSTALL\]\s*Checking Antigravity releases\.\.\.['"]\s*\);)`)
	downloadGuardCode   = `{const __primary=options.targetPathOverride||getInstalledTargetPath(); const __candidates=[__primary, (0,path_1.join)((0,path_1.dirname)(__primary),'antigravity'+((0,path_1.extname)(__primary)||''))]; for(const __p of __candidates){if(__p&&await pathExists(__p)){ outputChannel.appendLine('[INSTALL] Existing binary found at '+__p+'. Skipping version check and re-download.');return __p;}}}`
)

// FindAllVsCodeExtensions finds all extension.js files of google.google-antigravity or related forks (Cursor, Windsurf, VSCodium, Remote SSH)
func FindAllVsCodeExtensions() []string {
	home, _ := os.UserHomeDir()
	candidateDirs := []string{
		filepath.Join(home, ".vscode", "extensions"),
		filepath.Join(home, ".vscode-insiders", "extensions"),
		filepath.Join(home, ".vscode-oss", "extensions"),
		filepath.Join(home, ".vscode-server", "extensions"),
		filepath.Join(home, ".cursor", "extensions"),
		filepath.Join(home, ".cursor-server", "extensions"),
		filepath.Join(home, ".windsurf", "extensions"),
		filepath.Join(home, ".windsurf-server", "extensions"),
		filepath.Join(home, ".vscodium", "extensions"),
		filepath.Join(home, ".antigravity-ide", "extensions"),
		filepath.Join(home, ".antigravity", "extensions"),
	}

	if runtime.GOOS == "windows" {
		localApp := os.Getenv("LOCALAPPDATA")
		candidateDirs = append(candidateDirs,
			filepath.Join(localApp, "Programs", "Antigravity IDE", "resources", "app", "extensions"),
			filepath.Join(localApp, "Programs", "Antigravity", "resources", "app", "extensions"),
			filepath.Join(localApp, "Programs", "antigravity", "resources", "app", "extensions"),
			filepath.Join(localApp, "Programs", "cursor", "resources", "app", "extensions"),
			filepath.Join(localApp, "Programs", "Cursor", "resources", "app", "extensions"),
		)
	} else if runtime.GOOS == "linux" {
		candidateDirs = append(candidateDirs,
			"/usr/share/antigravity/resources/app/extensions",
			"/usr/share/antigravity-ide/resources/app/extensions",
			"/opt/antigravity/resources/app/extensions",
			"/opt/Antigravity IDE/resources/app/extensions",
			"/opt/Cursor/resources/app/extensions",
		)
	}

	seen := make(map[string]bool)
	var results []string
	add := func(p string) {
		clean := filepath.Clean(p)
		if !seen[clean] {
			seen[clean] = true
			results = append(results, clean)
		}
	}

	for _, dir := range candidateDirs {
		// 1. Direct subfolder check for 'agy' extension in bundled builds
		directAgy := filepath.Join(dir, "agy")
		if fi, err := os.Stat(directAgy); err == nil && fi.IsDir() {
			for _, sub := range []string{filepath.Join("vscode", "extension.js"), filepath.Join("dist", "extension.js"), "extension.js"} {
				target := filepath.Join(directAgy, sub)
				if fiTarget, errTarget := os.Stat(target); errTarget == nil && !fiTarget.IsDir() {
					add(target)
				}
			}
		}

		// 2. Scan directory entries for google.google-antigravity-* or agy-*
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && (strings.HasPrefix(e.Name(), "google.google-antigravity-") || strings.HasPrefix(e.Name(), "google.antigravity-") || strings.HasPrefix(e.Name(), "antigravity-") || strings.EqualFold(e.Name(), "agy") || strings.HasPrefix(e.Name(), "agy-")) {
				for _, sub := range []string{filepath.Join("vscode", "extension.js"), filepath.Join("dist", "extension.js"), "extension.js"} {
					extJs := filepath.Join(dir, e.Name(), sub)
					if fi, err := os.Stat(extJs); err == nil && !fi.IsDir() {
						add(extJs)
					}
				}
			}
		}
	}
	return results
}

// FindVsCodeExtension finds the primary extension.js of google.google-antigravity or related forks
func FindVsCodeExtension() string {
	all := FindAllVsCodeExtensions()
	if len(all) > 0 {
		return all[0]
	}
	return ""
}

// PatchVsCodeExtension patches all detected extension.js files (or a specific one) to disable re-download and lock channel
func PatchVsCodeExtension(extPath string) (string, error) {
	if extPath != "" {
		return patchSingleVsCodeExtension(extPath)
	}

	targets := FindAllVsCodeExtensions()
	if len(targets) == 0 {
		return "", fmt.Errorf("VS Code extension google.google-antigravity not found")
	}

	var results []string
	var errs []string
	for _, target := range targets {
		res, err := patchSingleVsCodeExtension(target)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", filepath.Base(filepath.Dir(target)), err))
		} else {
			results = append(results, res)
		}
	}

	if len(errs) > 0 {
		return "", fmt.Errorf("extension patch failed (%s)", strings.Join(errs, "; "))
	}
	if len(results) == 1 {
		return results[0], nil
	}
	return fmt.Sprintf("Patched %d VS Code / IDE extensions (%s)", len(results), strings.Join(results, ", ")), nil
}

func patchSingleVsCodeExtension(extPath string) (string, error) {

	data, err := os.ReadFile(extPath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", extPath, err)
	}

	content := string(data)
	alreadyPatched := (strings.Contains(content, channelPatched) && strings.Contains(content, "Skipping version check and re-download")) ||
		strings.Contains(content, "/*patched:channel_lock*/")
	if alreadyPatched {
		return fmt.Sprintf("Already patched: %s", filepath.Base(filepath.Dir(extPath))), nil
	}

	// Apply Part 1: Channel lock (Classic unminified and v1.10.0+ minified)
	patched := content
	channelApplied := false

	if channelChangedRe.MatchString(patched) {
		patched = channelChangedRe.ReplaceAllString(patched, channelPatched)
		channelApplied = true
	} else if channelChangedMinifiedRe.MatchString(patched) {
		patched = channelChangedMinifiedRe.ReplaceAllString(patched, "let $1 = false; /*patched:channel_lock*/$2")
		channelApplied = true
	} else if strings.Contains(content, channelPatched) || strings.Contains(content, "/*patched:channel_lock*/") {
		channelApplied = true
	}

	// Apply Part 2: Re-download guard injection (if unminified AST present)
	guardApplied := strings.Contains(patched, "Skipping version check and re-download")
	if !guardApplied && downloadGuardTarget.MatchString(patched) && strings.Contains(patched, "options.targetPathOverride") {
		patched = downloadGuardTarget.ReplaceAllString(patched, "$1\n"+downloadGuardCode)
		guardApplied = true
	}

	if !channelApplied && !guardApplied {
		return "", fmt.Errorf("patch signatures not found in %s (unsupported or already modified build) — extension was NOT patched", filepath.Base(filepath.Dir(extPath)))
	}

	if _, err := BackupFile(extPath); err != nil {
		return "", fmt.Errorf("backup failed: %w", err)
	}

	if err := AtomicWrite(extPath, []byte(patched)); err != nil {
		return "", fmt.Errorf("failed to write patched extension.js: %w", err)
	}

	// Also patch ~/.gemini/bin/agy and agy.exe if it exists
	home, _ := os.UserHomeDir()
	for _, binName := range []string{"agy", "agy.exe"} {
		downloadedBin := filepath.Join(home, ".gemini", "bin", binName)
		if fi, err := os.Stat(downloadedBin); err == nil && !fi.IsDir() {
			_, _ = PatchAgy(downloadedBin)
		}
	}

	return fmt.Sprintf("Successfully patched VS Code extension %s (re-download guard + channel lock)", filepath.Base(filepath.Dir(extPath))), nil
}
