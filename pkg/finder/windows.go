package finder

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// WindowsFinder implements 100% dynamic, zero-hardcode discovery on Windows using Registry, WMI, and Package Managers
type WindowsFinder struct{}

func (f *WindowsFinder) DiscoverAll() []FoundTarget {
	return f.DiscoverWithLog(nil)
}

func (f *WindowsFinder) DiscoverWithLog(logger LogFunc) []FoundTarget {
	var targets []FoundTarget
	log := func(format string, args ...interface{}) {
		if logger != nil {
			logger(format, args...)
		}
	}

	// Layer 1: Live Process Inspection (fastest, most authoritative)
	log("🔍 [Layer 1] Live Process Inspection via PowerShell / CIM...")
	l1 := f.scanLiveProcesses()
	log("   ↳ Found %d live process components", len(l1))
	targets = append(targets, l1...)

	// Layer 2: Windows Registry (instantaneous metadata lookup)
	log("🔍 [Layer 2] Windows Registry (App Paths & Uninstall Keys)...")
	l2 := f.scanWindowsRegistry()
	log("   ↳ Found %d components via Registry", len(l2))
	targets = append(targets, l2...)

	// Layer 3: Dynamic User %PATH% & where.exe
	log("🔍 [Layer 3] Dynamic User %%PATH%% & where.exe...")
	l3 := f.scanShellEnvironment()
	log("   ↳ Found %d components in PATH/where.exe", len(l3))
	targets = append(targets, l3...)

	// Layer 4: Native Windows Package Managers
	log("🔍 [Layer 4] Native Package Managers (winget/Scoop/Chocolatey)...")
	l4 := f.scanWindowsPackageManagers()
	log("   ↳ Found %d components via package managers", len(l4))
	targets = append(targets, l4...)

	// Layer 5: VS Code Extensions
	log("🔍 [Layer 5] VS Code Extension Directories...")
	l5 := ScanExtensions()
	log("   ↳ Found %d extension components", len(l5))
	targets = append(targets, l5...)

	// Layer 6: Targeted Storage Directories (bounded, fast, non-recursive)
	log("🔍 [Layer 6] Targeted Application Folders (AppData/ProgramFiles)...")
	l6 := f.scanTargetedFolders()
	log("   ↳ Found %d components in targeted application folders", len(l6))
	targets = append(targets, l6...)

	// Layer 7: Subcomponent Hierarchy Resolution
	log("🔍 [Layer 7] Subcomponent Hierarchy Resolution...")
	l7 := f.resolveSubcomponents(targets)
	log("   ↳ Resolved %d nested subcomponents", len(l7))
	targets = append(targets, l7...)

	unique := DeduplicateTargets(targets)
	log("✨ [Summary] Discovery complete: %d unique components identified", len(unique))
	return unique
}

// scanLiveProcesses queries active Windows processes using CIM/WMI
func (f *WindowsFinder) scanLiveProcesses() []FoundTarget {
	var results []FoundTarget

	// Query ProcessId, ExecutablePath, and CommandLine for precision classification
	psScript := `Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'antigravity|language_server|agy' } | ForEach-Object { "$($_.ProcessId)|||$($_.ExecutablePath)|||$($_.CommandLine)" }`
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
	out, err := cmd.Output()
	if err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(out))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			parts := strings.Split(line, "|||")
			if len(parts) < 2 {
				continue
			}

			pid, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
			exePath := strings.Trim(strings.TrimSpace(parts[1]), "\"")
			cmdline := ""
			if len(parts) > 2 {
				cmdline = parts[2]
			}

			if exePath == "" || IsExcludedFile(exePath) {
				continue
			}

			if realPath, size, ok := ResolveRegularFile(exePath); ok && ValidateBinary(realPath) {
				cat := ClassifyProcess(pid, realPath, cmdline)
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   "Windows Live Process (CIM)",
					Size:     size,
					IsActive: true,
					Extra:    fmt.Sprintf("PID: %d", pid),
				})
			}
		}
	}

	return results
}

// scanWindowsRegistry queries standard Windows Registry keys for registered installations
func (f *WindowsFinder) scanWindowsRegistry() []FoundTarget {
	var results []FoundTarget

	// 1. Query App Paths
	appPathsScript := `Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\App Paths\antigravity.exe', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\App Paths\antigravity.exe', 'HKCU:\Software\Microsoft\Windows\CurrentVersion\App Paths\agy.exe', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\App Paths\agy.exe' -ErrorAction SilentlyContinue | Select-Object -ExpandProperty '(default)'`
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", appPathsScript)
	out, err := cmd.Output()
	cancel()
	if err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(out))
		for scanner.Scan() {
			p := strings.Trim(strings.TrimSpace(scanner.Text()), "\"")
			if realPath, size, ok := ResolveRegularFile(p); ok && ValidateBinary(realPath) {
				cat := ClassifyBinary(realPath)
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   "Windows Registry (App Paths)",
					Size:     size,
				})
			}
		}
	}

	// 2. Query ALL uninstall keys and validate install dirs by content (product.json or app.asar)
	uninstallScript := `Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*', 'HKLM:\Software\Wow6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*' -ErrorAction SilentlyContinue | Where-Object { $_.DisplayName -match 'Antigravity' -or $_.InstallLocation -match 'Antigravity' } | Select-Object -ExpandProperty InstallLocation`
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	cmd2 := exec.CommandContext(ctx2, "powershell", "-NoProfile", "-NonInteractive", "-Command", uninstallScript)
	out2, err2 := cmd2.Output()
	cancel2()
	if err2 == nil {
		scanner := bufio.NewScanner(bytes.NewReader(out2))
		for scanner.Scan() {
			dir := strings.Trim(strings.TrimSpace(scanner.Text()), "\"")
			if dir == "" {
				continue
			}
			found := validateAndDiscoverAppDir(dir, "Windows Registry (Uninstall Key)")
			results = append(results, found...)
		}
	}

	return results
}

// scanShellEnvironment scans Windows %PATH% using where.exe and exec.LookPath
func (f *WindowsFinder) scanShellEnvironment() []FoundTarget {
	var results []FoundTarget
	candidates := []string{"antigravity.exe", "antigravity-ide.exe", "agy.exe", "language_server.exe"}

	for _, name := range candidates {
		if path, err := exec.LookPath(name); err == nil {
			if realPath, size, ok := ResolveRegularFile(path); ok && ValidateBinary(realPath) {
				cat := ClassifyBinary(realPath)
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   "Windows PATH Lookup (exec.LookPath)",
					Size:     size,
				})
			}
		}
	}

	// Query where.exe
	if _, err := exec.LookPath("where.exe"); err == nil {
		for _, name := range candidates {
			cmd := exec.Command("where.exe", name)
			out, err := cmd.Output()
			if err == nil {
				scanner := bufio.NewScanner(bytes.NewReader(out))
				for scanner.Scan() {
					p := strings.TrimSpace(scanner.Text())
					if realPath, size, ok := ResolveRegularFile(p); ok && ValidateBinary(realPath) {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   "Windows Utility (where.exe)",
							Size:     size,
						})
					}
				}
			}
		}
	}

	return results
}

// scanWindowsPackageManagers queries Scoop, Chocolatey, and winget for Antigravity installations
func (f *WindowsFinder) scanWindowsPackageManagers() []FoundTarget {
	var results []FoundTarget

	// ---- Scoop ----
	scoopRoot := ""
	if s := os.Getenv("SCOOP"); s != "" {
		scoopRoot = s
	} else if up := os.Getenv("USERPROFILE"); up != "" {
		candidate := filepath.Join(up, "scoop")
		if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
			scoopRoot = candidate
		}
	}
	if scoopRoot != "" {
		appsDir := filepath.Join(scoopRoot, "apps")
		entries, err := os.ReadDir(appsDir)
		if err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				nameLower := strings.ToLower(entry.Name())
				if strings.Contains(nameLower, "antigravity") || nameLower == "agy" {
					currentDir := filepath.Join(appsDir, entry.Name(), "current")
					found := validateAndDiscoverAppDir(currentDir, fmt.Sprintf("Package Manager (scoop: %s)", entry.Name()))
					results = append(results, found...)
				}
			}
		}
	}

	// ---- Chocolatey ----
	if chocoHome := os.Getenv("ChocolateyInstall"); chocoHome != "" {
		chocoLib := filepath.Join(chocoHome, "lib")
		entries, err := os.ReadDir(chocoLib)
		if err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				nameLower := strings.ToLower(entry.Name())
				if strings.Contains(nameLower, "antigravity") || nameLower == "agy" {
					found := validateAndDiscoverAppDir(filepath.Join(chocoLib, entry.Name()), fmt.Sprintf("Package Manager (choco: %s)", entry.Name()))
					results = append(results, found...)
				}
			}
		}
	}

	// ---- winget ----
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		wingetPkgs := filepath.Join(localAppData, "Microsoft", "WinGet", "Packages")
		entries, err := os.ReadDir(wingetPkgs)
		if err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				if strings.Contains(strings.ToLower(entry.Name()), "antigravity") {
					subEntries, err := os.ReadDir(filepath.Join(wingetPkgs, entry.Name()))
					if err == nil {
						for _, sub := range subEntries {
							if sub.IsDir() {
								appDir := filepath.Join(wingetPkgs, entry.Name(), sub.Name())
								found := validateAndDiscoverAppDir(appDir, fmt.Sprintf("Package Manager (winget: %s)", entry.Name()))
								results = append(results, found...)
							}
						}
					}
				}
			}
		}
	}

	return results
}

// scanTargetedFolders checks targeted application locations (AppData/ProgramFiles)
// ONLY for directories whose name matches 'antigravity' — zero blind scanning of entire drives.
func (f *WindowsFinder) scanTargetedFolders() []FoundTarget {
	var results []FoundTarget
	var candidateParents []string

	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		candidateParents = append(candidateParents, filepath.Join(localAppData, "Programs"))
	}
	if progFiles := os.Getenv("ProgramFiles"); progFiles != "" {
		candidateParents = append(candidateParents, progFiles)
	}
	if progFiles86 := os.Getenv("ProgramFiles(x86)"); progFiles86 != "" {
		candidateParents = append(candidateParents, progFiles86)
	}

	seenDirs := make(map[string]bool)
	for _, parent := range candidateParents {
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			lower := strings.ToLower(entry.Name())
			if strings.Contains(lower, "antigravity") {
				appDir := filepath.Join(parent, entry.Name())
				cleanDir := filepath.Clean(appDir)
				if seenDirs[cleanDir] {
					continue
				}
				seenDirs[cleanDir] = true
				found := validateAndDiscoverAppDir(cleanDir, fmt.Sprintf("Targeted Folder (%s)", filepath.Base(parent)))
				results = append(results, found...)
			}
		}
	}

	return results
}

// validateAndDiscoverAppDir verifies an application folder contains legitimate Antigravity binaries
// and discovers both the main executable and any bundled language_server
func validateAndDiscoverAppDir(appDir, method string) []FoundTarget {
	var results []FoundTarget

	entries, err := os.ReadDir(appDir)
	if err != nil {
		return nil
	}

	cat := ClassifyAppDir(appDir)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		binPath := filepath.Join(appDir, entry.Name())
		if realPath, size, ok := ResolveRegularFile(binPath); ok && ValidateBinary(realPath) && !IsExcludedFile(realPath) {
			bCat := ClassifyBinary(realPath)
			if bCat == CategoryIDE || bCat == CategoryHub {
				bCat = cat
			}
			results = append(results, FoundTarget{
				Category: bCat,
				Path:     realPath,
				Method:   method,
				Size:     size,
			})
		}
	}

	return results
}

// resolveSubcomponents resolves Windows specific language_server and product.json hierarchy
func (f *WindowsFinder) resolveSubcomponents(targets []FoundTarget) []FoundTarget {
	var results []FoundTarget
	seenRoots := make(map[string]bool)

	for _, target := range targets {
		if target.Category != CategoryIDE && target.Category != CategoryHub {
			continue
		}

		appDir := filepath.Dir(target.Path)
		cleanDir := filepath.Clean(appDir)
		if seenRoots[cleanDir] {
			continue
		}
		seenRoots[cleanDir] = true

		if target.Category == CategoryIDE {
			results = append(results, ScanAppExtensions(cleanDir)...)
		}

		// Probe: resources\bin\language_server.exe
		lsProbes := []string{
			filepath.Join(cleanDir, "resources", "bin", "language_server.exe"),
			filepath.Join(cleanDir, "resources", "bin", "language_server.bin.exe"),
			filepath.Join(cleanDir, "bin", "language_server.exe"),
			filepath.Join(cleanDir, "language_server.exe"),
		}
		for _, probe := range lsProbes {
			if realPath, size, ok := ResolveRegularFile(probe); ok && ValidateBinary(realPath) {
				results = append(results, FoundTarget{
					Category: CategoryLanguageServer,
					Path:     realPath,
					Method:   fmt.Sprintf("Resolved from App Root (%s)", filepath.Base(cleanDir)),
					Size:     size,
				})
			}
		}

		// Probe: resources\app\product.json
		productJSON := filepath.Join(cleanDir, "resources", "app", "product.json")
		if realPath, size, ok := ResolveRegularFile(productJSON); ok && ValidateProductJSON(realPath) {
			results = append(results, FoundTarget{
				Category: CategoryProductMeta,
				Path:     realPath,
				Method:   fmt.Sprintf("Resolved from App Root (%s)", filepath.Base(cleanDir)),
				Size:     size,
			})
		}
	}

	return results
}
