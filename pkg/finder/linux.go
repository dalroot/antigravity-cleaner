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

// LinuxFinder implements 100% dynamic, zero-hardcode discovery on Linux using native OS queries
type LinuxFinder struct{}

func (f *LinuxFinder) DiscoverAll() []FoundTarget {
	return f.DiscoverWithLog(nil)
}

func (f *LinuxFinder) DiscoverWithLog(logger LogFunc) []FoundTarget {
	var targets []FoundTarget
	log := func(format string, args ...interface{}) {
		if logger != nil {
			logger(format, args...)
		}
	}

	log("🔍 [Layer 1] Live Process Inspection via /proc...")
	l1 := f.scanLiveProcesses()
	log("   ↳ Found %d live process components", len(l1))
	targets = append(targets, l1...)

	log("🔍 [Layer 2] Dynamic User PATH & Shell Lookup...")
	l2 := f.scanShellEnvironment()
	log("   ↳ Found %d components in PATH/whereis", len(l2))
	targets = append(targets, l2...)

	log("🔍 [Layer 3] Freedesktop XDG Desktop Entries...")
	l3 := ScanXDGDesktopEntries()
	log("   ↳ Found %d components in XDG applications", len(l3))
	targets = append(targets, l3...)

	log("🔍 [Layer 4] Native Package Managers (dpkg/rpm/snap/flatpak)...")
	l4 := f.scanPackageManagers()
	log("   ↳ Found %d components via package managers", len(l4))
	targets = append(targets, l4...)

	log("🔍 [Layer 5] Dynamic Storage Roots & Mountpoints...")
	l5 := f.scanStorageRoots()
	log("   ↳ Found %d components in storage roots", len(l5))
	targets = append(targets, l5...)

	log("🔍 [Layer 6] VS Code Extension Directories...")
	l6 := ScanExtensions()
	log("   ↳ Found %d extension components", len(l6))
	targets = append(targets, l6...)

	log("🔍 [Layer 7] Dynamic Subcomponent Hierarchy Resolution...")
	l7 := f.resolveSubcomponents(targets)
	log("   ↳ Resolved %d nested subcomponents", len(l7))
	targets = append(targets, l7...)

	unique := DeduplicateTargets(targets)
	log("✨ [Summary] Discovery complete: %d unique components identified", len(unique))
	return unique
}

// scanLiveProcesses queries /proc to find currently active Antigravity components
func (f *LinuxFinder) scanLiveProcesses() []FoundTarget {
	var results []FoundTarget
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		exeLink := fmt.Sprintf("/proc/%d/exe", pid)
		targetPath, err := os.Readlink(exeLink)
		if err != nil {
			continue
		}

		if IsExcludedFile(targetPath) {
			continue
		}

		base := strings.ToLower(filepath.Base(targetPath))
		if strings.Contains(base, "language_server") {
			if realPath, size, ok := ResolveRegularFile(targetPath); ok && ValidateNativeBinary(realPath) {
				results = append(results, FoundTarget{
					Category: CategoryLanguageServer,
					Path:     realPath,
					Method:   fmt.Sprintf("Live Process (/proc/%d/exe)", pid),
					Size:     size,
					IsActive: true,
					Extra:    fmt.Sprintf("PID: %d", pid),
				})
			}
		} else if strings.Contains(base, "antigravity") {
			if realPath, size, ok := ResolveRegularFile(targetPath); ok && ValidateNativeBinary(realPath) {
				cmdlineBytes, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
				cmdline := strings.ReplaceAll(string(cmdlineBytes), "\x00", " ")
				cat := ClassifyProcess(pid, realPath, cmdline)
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   fmt.Sprintf("Live Process (/proc/%d/exe)", pid),
					Size:     size,
					IsActive: true,
					Extra:    fmt.Sprintf("PID: %d", pid),
				})
			}
		} else if base == "agy" {
			if realPath, size, ok := ResolveRegularFile(targetPath); ok && ValidateNativeBinary(realPath) {
				results = append(results, FoundTarget{
					Category: CategoryCLI,
					Path:     realPath,
					Method:   fmt.Sprintf("Live Process (/proc/%d/exe)", pid),
					Size:     size,
					IsActive: true,
					Extra:    fmt.Sprintf("PID: %d", pid),
				})
			}
		}
	}
	return results
}

// scanShellEnvironment scans user PATH environment dynamically using standard LookPath and whereis
func (f *LinuxFinder) scanShellEnvironment() []FoundTarget {
	var results []FoundTarget
	candidateNames := []string{"antigravity", "antigravity-ide", "agy", "language_server"}

	// 1. LookPath across user's dynamic PATH
	for _, name := range candidateNames {
		if path, err := exec.LookPath(name); err == nil {
			if realPath, size, ok := ResolveRegularFile(path); ok && ValidateNativeBinary(realPath) {
				cat := ClassifyBinary(realPath)
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   "User PATH Lookup (exec.LookPath)",
					Size:     size,
				})
			}
		}
	}

	// 2. Query whereis if available
	if _, err := exec.LookPath("whereis"); err == nil {
		args := append([]string{"-b"}, candidateNames...)
		cmd := exec.Command("whereis", args...)
		out, err := cmd.Output()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			for scanner.Scan() {
				parts := strings.Fields(scanner.Text())
				if len(parts) > 1 {
					for _, p := range parts[1:] {
						if realPath, size, ok := ResolveRegularFile(p); ok && ValidateNativeBinary(realPath) {
							cat := ClassifyBinary(realPath)
							results = append(results, FoundTarget{
								Category: cat,
								Path:     realPath,
								Method:   "Shell Utility (whereis)",
								Size:     size,
							})
						}
					}
				}
			}
		}
	}

	return results
}

// scanPackageManagers queries native Linux package managers for Antigravity installations.
// All file paths are obtained directly from each package manager's output, never hardcoded.
func (f *LinuxFinder) scanPackageManagers() []FoundTarget {
	var results []FoundTarget

	// ---- dpkg ----
	if _, err := exec.LookPath("dpkg"); err == nil {
		out, err := exec.Command("dpkg", "-l").Output()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			var matchedPkgs []string
			for scanner.Scan() {
				line := scanner.Text()
				lower := strings.ToLower(line)
				if strings.HasPrefix(line, "ii") && (strings.Contains(lower, "antigravity") || strings.Contains(lower, " agy ")) {
					fields := strings.Fields(line)
					if len(fields) >= 2 {
						matchedPkgs = append(matchedPkgs, fields[1])
					}
				}
			}
			for _, pkg := range matchedPkgs {
				listOut, err := exec.Command("dpkg", "-L", pkg).Output()
				if err != nil {
					continue
				}
				listScanner := bufio.NewScanner(bytes.NewReader(listOut))
				for listScanner.Scan() {
					p := strings.TrimSpace(listScanner.Text())
					if realPath, size, ok := ResolveRegularFile(p); ok && ValidateNativeBinary(realPath) && !IsExcludedFile(realPath) {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   fmt.Sprintf("Package Manager (dpkg: %s)", pkg),
							Size:     size,
						})
					}
				}
			}
		}
	}

	// ---- rpm ----
	if _, err := exec.LookPath("rpm"); err == nil {
		out, err := exec.Command("rpm", "-qa", "--queryformat", "%{NAME}\n").Output()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			for scanner.Scan() {
				pkgName := strings.TrimSpace(scanner.Text())
				lower := strings.ToLower(pkgName)
				if !strings.Contains(lower, "antigravity") && lower != "agy" {
					continue
				}
				listOut, err := exec.Command("rpm", "-ql", pkgName).Output()
				if err != nil {
					continue
				}
				listScanner := bufio.NewScanner(bytes.NewReader(listOut))
				for listScanner.Scan() {
					p := strings.TrimSpace(listScanner.Text())
					if realPath, size, ok := ResolveRegularFile(p); ok && ValidateNativeBinary(realPath) && !IsExcludedFile(realPath) {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   fmt.Sprintf("Package Manager (rpm: %s)", pkgName),
							Size:     size,
						})
					}
				}
			}
		}
	}

	// ---- snap ----
	if _, err := exec.LookPath("snap"); err == nil {
		out, err := exec.Command("snap", "list").Output()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			scanner.Scan() // skip header
			for scanner.Scan() {
				fields := strings.Fields(scanner.Text())
				if len(fields) < 1 {
					continue
				}
				snapName := fields[0]
				if !strings.Contains(strings.ToLower(snapName), "antigravity") && snapName != "agy" {
					continue
				}
				snapMount := snapMountFromProc(snapName)
				if snapMount == "" {
					continue
				}
				_ = filepath.Walk(filepath.Join(snapMount, "usr", "bin"), func(p string, fi os.FileInfo, err error) error {
					if err != nil || fi == nil || fi.IsDir() {
						return nil
					}
					if realPath, size, ok := ResolveRegularFile(p); ok && ValidateNativeBinary(realPath) && !IsExcludedFile(realPath) {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   fmt.Sprintf("Package Manager (snap: %s)", snapName),
							Size:     size,
						})
					}
					return nil
				})
			}
		}
	}

	// ---- flatpak ----
	if _, err := exec.LookPath("flatpak"); err == nil {
		out, err := exec.Command("flatpak", "list", "--columns=application").Output()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			for scanner.Scan() {
				appID := strings.TrimSpace(scanner.Text())
				if !strings.Contains(strings.ToLower(appID), "antigravity") {
					continue
				}
				locOut, err := exec.Command("flatpak", "info", "--show-location", appID).Output()
				if err != nil {
					continue
				}
				installDir := strings.TrimSpace(string(locOut))
				binDir := filepath.Join(installDir, "files", "bin")
				entries, err := os.ReadDir(binDir)
				if err != nil {
					continue
				}
				for _, entry := range entries {
					p := filepath.Join(binDir, entry.Name())
					if realPath, size, ok := ResolveRegularFile(p); ok && ValidateNativeBinary(realPath) && !IsExcludedFile(realPath) {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   fmt.Sprintf("Package Manager (flatpak: %s)", appID),
							Size:     size,
						})
					}
				}
			}
		}
	}

	return results
}

// snapMountFromProc returns the active mount point of a snap by reading /proc/mounts.
func snapMountFromProc(snapName string) string {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return ""
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		mp := fields[1]
		if strings.Contains(mp, "/"+snapName+"/") {
			if strings.HasSuffix(mp, "/current") {
				return mp
			}
		}
	}
	return ""
}

// scanStorageRoots inspects dynamic application roots and storage mountpoints
func (f *LinuxFinder) scanStorageRoots() []FoundTarget {
	var results []FoundTarget

	// 1. Query OS file indexer if available (fast indexed lookup)
	for _, indexer := range []string{"plocate", "locate"} {
		if _, err := exec.LookPath(indexer); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			cmd := exec.CommandContext(ctx, indexer, "-i", "antigravity")
			out, err := cmd.Output()
			cancel()
			if err == nil {
				scanner := bufio.NewScanner(bytes.NewReader(out))
				for scanner.Scan() {
					p := strings.TrimSpace(scanner.Text())
					if !ValidateNativeBinary(p) {
						continue
					}
					if realPath, size, ok := ResolveRegularFile(p); ok {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   fmt.Sprintf("OS File Index (%s)", indexer),
							Size:     size,
						})
					}
				}
				if len(results) > 0 {
					return results
				}
			}
		}
	}

	// 2. Discover candidate base directories dynamically using XDG user-dirs and user home
	var candidateBases []string
	home, _ := os.UserHomeDir()
	if home != "" {
		candidateBases = append(candidateBases,
			filepath.Join(home, "Applications"),
			filepath.Join(home, ".local", "bin"),
		)
	}

	// XDG user directories (fully dynamic, no hardcoded paths)
	userDirs := XDGUserDirs()
	for _, key := range []string{"XDG_DOWNLOAD_DIR", "XDG_DESKTOP_DIR", "XDG_DOCUMENTS_DIR"} {
		if dir := userDirs[key]; dir != "" {
			candidateBases = append(candidateBases, dir)
		}
	}

	// Dynamic physical mountpoints from /proc/mounts
	if data, err := os.ReadFile("/proc/mounts"); err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(data))
		pseudoFS := map[string]bool{
			"proc": true, "sysfs": true, "devtmpfs": true, "devpts": true,
			"tmpfs": true, "cgroup": true, "cgroup2": true, "pstore": true,
			"bpf": true, "autofs": true, "securityfs": true, "tracefs": true,
			"hugetlbfs": true, "mqueue": true, "debugfs": true, "configfs": true,
			"ramfs": true, "nsfs": true, "rpc_pipefs": true,
		}

		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) >= 3 {
				device, mountPoint, fsType := fields[0], fields[1], fields[2]
				if pseudoFS[fsType] {
					continue
				}
				if strings.HasPrefix(mountPoint, "/boot") ||
					strings.HasPrefix(mountPoint, "/dev") ||
					strings.HasPrefix(mountPoint, "/proc") ||
					strings.HasPrefix(mountPoint, "/sys") ||
					strings.HasPrefix(mountPoint, "/run") {
					continue
				}

				if strings.HasPrefix(device, "/dev/") || fsType == "fuseblk" || fsType == "overlay" {
					if mountPoint != "/" && mountPoint != home {
						candidateBases = append(candidateBases, mountPoint)
					}
				}
			}
		}
	}

	// Inspect candidate base directories (up to 2 levels deep: base -> appFolder -> binary)
	seenDirs := make(map[string]bool)
	for _, base := range candidateBases {
		cleanBase := filepath.Clean(base)
		if seenDirs[cleanBase] {
			continue
		}
		seenDirs[cleanBase] = true

		subEntries, err := os.ReadDir(cleanBase)
		if err != nil {
			continue
		}

		for _, sub := range subEntries {
			if !sub.IsDir() {
				continue
			}
			subPath := filepath.Join(cleanBase, sub.Name())
			lowerSubName := strings.ToLower(sub.Name())

			// Check if subfolder itself is an Antigravity bundle or contains Antigravity
			if strings.Contains(lowerSubName, "antigravity") {
				// Direct binary inside app directory
				for _, binName := range []string{"antigravity", "antigravity-ide", "agy"} {
					directBin := filepath.Join(subPath, binName)
					if realPath, size, ok := ResolveRegularFile(directBin); ok && ValidateNativeBinary(realPath) {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   fmt.Sprintf("Dynamic Storage Directory (%s)", filepath.Base(cleanBase)),
							Size:     size,
						})
					}
				}
			}

			// Also probe one more level inside (e.g. ~/Downloads/Antigravity/Antigravity-x64/antigravity)
			nestedEntries, err := os.ReadDir(subPath)
			if err != nil {
				continue
			}
			for _, nest := range nestedEntries {
				if nest.IsDir() && strings.Contains(strings.ToLower(nest.Name()), "antigravity") {
					nestPath := filepath.Join(subPath, nest.Name())
					for _, binName := range []string{"antigravity", "antigravity-ide", "agy"} {
						directBin := filepath.Join(nestPath, binName)
						if realPath, size, ok := ResolveRegularFile(directBin); ok && ValidateNativeBinary(realPath) {
							cat := ClassifyBinary(realPath)
							results = append(results, FoundTarget{
								Category: cat,
								Path:     realPath,
								Method:   fmt.Sprintf("Dynamic Storage Directory (%s)", filepath.Base(cleanBase)),
								Size:     size,
							})
						}
					}
				}
			}
		}
	}

	return results
}

// resolveSubcomponents probes relative hierarchy from discovered targets without any hardcoded roots
func (f *LinuxFinder) resolveSubcomponents(targets []FoundTarget) []FoundTarget {
	var results []FoundTarget
	uniqueRoots := make(map[string]bool)

	for _, target := range targets {
		var candidateDirs []string

		switch target.Category {
		case CategoryIDE, CategoryHub:
			appDir := filepath.Dir(target.Path)
			candidateDirs = append(candidateDirs, appDir)
			if filepath.Base(appDir) == "bin" {
				candidateDirs = append(candidateDirs, filepath.Dir(appDir))
			}
			if target.Category == CategoryIDE {
				results = append(results, ScanAppExtensions(appDir)...)
			}
		case CategoryLanguageServer:
			lsDir := filepath.Dir(target.Path)
			candidateDirs = append(candidateDirs, lsDir, filepath.Dir(lsDir), filepath.Dir(filepath.Dir(lsDir)))
		}

		for _, dir := range candidateDirs {
			cleanDir := filepath.Clean(dir)
			if uniqueRoots[cleanDir] {
				continue
			}
			uniqueRoots[cleanDir] = true

			// Relative probes for language_server
			relativeLS := []string{
				"resources/bin/language_server",
				"resources/bin/language_server.bin",
				"bin/language_server",
				"bin/language_server.bin",
				"language_server",
				"language_server.bin",
			}
			for _, rel := range relativeLS {
				probe := filepath.Join(cleanDir, rel)
				if realPath, size, ok := ResolveRegularFile(probe); ok && ValidateNativeBinary(realPath) {
					results = append(results, FoundTarget{
						Category: CategoryLanguageServer,
						Path:     realPath,
						Method:   fmt.Sprintf("Relative Hierarchy (%s)", filepath.Base(cleanDir)),
						Size:     size,
					})
				}
			}

			// Relative probes for product.json
			relativeMeta := []string{
				"resources/app/product.json",
				"product.json",
			}
			for _, rel := range relativeMeta {
				probe := filepath.Join(cleanDir, rel)
				if realPath, size, ok := ResolveRegularFile(probe); ok && ValidateProductJSON(realPath) {
					results = append(results, FoundTarget{
						Category: CategoryProductMeta,
						Path:     realPath,
						Method:   fmt.Sprintf("Relative Hierarchy (%s)", filepath.Base(cleanDir)),
						Size:     size,
					})
				}
			}

			// Relative probes for IDE or Hub binary
			relativeApp := []string{
				"antigravity",
				"antigravity-ide",
				"bin/antigravity",
			}
			for _, rel := range relativeApp {
				probe := filepath.Join(cleanDir, rel)
				if realPath, size, ok := ResolveRegularFile(probe); ok && ValidateNativeBinary(realPath) {
					cat := ClassifyBinary(realPath)
					results = append(results, FoundTarget{
						Category: cat,
						Path:     realPath,
						Method:   fmt.Sprintf("Relative Parent Resolution (%s)", filepath.Base(cleanDir)),
						Size:     size,
					})
				}
			}
		}
	}

	return results
}
