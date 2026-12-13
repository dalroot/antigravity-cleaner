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

// DarwinFinder implements 100% dynamic, zero-hardcode discovery on macOS
type DarwinFinder struct{}

func (f *DarwinFinder) DiscoverAll() []FoundTarget {
	return f.DiscoverWithLog(nil)
}

func (f *DarwinFinder) DiscoverWithLog(logger LogFunc) []FoundTarget {
	var targets []FoundTarget
	log := func(format string, args ...interface{}) {
		if logger != nil {
			logger(format, args...)
		}
	}

	log("🔍 [Layer 1] Live Process Inspection via ps...")
	l1 := f.scanLiveProcesses()
	log("   ↳ Found %d live process components", len(l1))
	targets = append(targets, l1...)

	log("🔍 [Layer 2] Apple Spotlight / Metadata Engine (mdfind)...")
	l2 := f.scanSpotlightMetadata()
	log("   ↳ Found %d components via Spotlight", len(l2))
	targets = append(targets, l2...)

	log("🔍 [Layer 3] Dynamic User PATH & Shell Lookup...")
	l3 := f.scanShellEnvironment()
	log("   ↳ Found %d components in PATH/which", len(l3))
	targets = append(targets, l3...)

	log("🔍 [Layer 4] Package Manager (Homebrew)...")
	l4 := f.scanHomebrew()
	log("   ↳ Found %d components via Homebrew", len(l4))
	targets = append(targets, l4...)

	log("🔍 [Layer 5] Dynamic Volumes Inspection (/Volumes)...")
	l5 := f.scanDynamicVolumes()
	log("   ↳ Found %d components in mounted volumes", len(l5))
	targets = append(targets, l5...)

	log("🔍 [Layer 6] VS Code Extension Directories...")
	l6 := ScanExtensions()
	log("   ↳ Found %d extension components", len(l6))
	targets = append(targets, l6...)

	log("🔍 [Layer 7] macOS Bundle Structure & Subcomponents...")
	l7 := f.resolveBundleSubcomponents(targets)
	log("   ↳ Resolved %d nested bundle subcomponents", len(l7))
	targets = append(targets, l7...)

	unique := DeduplicateTargets(targets)
	log("✨ [Summary] Discovery complete: %d unique components identified", len(unique))
	return unique
}

// scanLiveProcesses queries macOS ps to inspect running processes and executable paths
func (f *DarwinFinder) scanLiveProcesses() []FoundTarget {
	var results []FoundTarget

	cmd := exec.Command("ps", "-eo", "pid,comm,args")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		pid, _ := strconv.Atoi(fields[0])
		comm := fields[1]
		args := ""
		if len(fields) > 2 {
			args = strings.Join(fields[2:], " ")
		}

		fullText := strings.ToLower(comm + " " + args)
		if strings.Contains(fullText, "antigravity-cleaner") || strings.Contains(fullText, "dynamic-finder") {
			continue
		}

		if strings.Contains(fullText, "language_server") {
			// Extract possible binary path from comm or args
			candidate := comm
			if !strings.Contains(strings.ToLower(candidate), "language_server") && len(fields) > 2 {
				candidate = fields[2]
			}
			if realPath, size, ok := ResolveRegularFile(candidate); ok && ValidateBinary(realPath) {
				results = append(results, FoundTarget{
					Category: CategoryLanguageServer,
					Path:     realPath,
					Method:   "macOS Process (ps)",
					Size:     size,
					IsActive: true,
					Extra:    fmt.Sprintf("PID: %d", pid),
				})
			}
		} else if strings.Contains(fullText, "antigravity") {
			candidate := comm
			if realPath, size, ok := ResolveRegularFile(candidate); ok && ValidateBinary(realPath) {
				cat := ClassifyProcess(pid, realPath, args)
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   "macOS Process (ps)",
					Size:     size,
					IsActive: true,
					Extra:    fmt.Sprintf("PID: %d", pid),
				})
			}
		} else if strings.Contains(fullText, "agy") {
			candidate := comm
			if realPath, size, ok := ResolveRegularFile(candidate); ok && ValidateBinary(realPath) {
				results = append(results, FoundTarget{
					Category: CategoryCLI,
					Path:     realPath,
					Method:   "macOS Process (ps)",
					Size:     size,
					IsActive: true,
					Extra:    fmt.Sprintf("PID: %d", pid),
				})
			}
		}
	}

	return results
}

// scanSpotlightMetadata queries macOS Spotlight (mdfind) for zero-latency indexing
func (f *DarwinFinder) scanSpotlightMetadata() []FoundTarget {
	var results []FoundTarget

	if _, err := exec.LookPath("mdfind"); err != nil {
		return nil
	}

	spotlightQueries := []struct {
		query    string
		category TargetCategory
	}{
		{`kMDItemCFBundleIdentifier == 'com.google.antigravity*'`, CategoryIDE},
		{`kMDItemFSName == 'Antigravity.app'`, CategoryHub},
		{`kMDItemFSName == 'Antigravity IDE.app'`, CategoryIDE},
		{`kMDItemFSName == 'language_server'`, CategoryLanguageServer},
		{`kMDItemFSName == 'agy'`, CategoryCLI},
	}

	for _, sq := range spotlightQueries {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, "mdfind", sq.query)
		out, err := cmd.Output()
		cancel()
		if err == nil {
			scanner := bufio.NewScanner(bytes.NewReader(out))
			for scanner.Scan() {
				p := strings.TrimSpace(scanner.Text())
				if p == "" || IsExcludedFile(p) {
					continue
				}

				if strings.HasSuffix(p, ".app") {
					// Discovered an app bundle
					if realPath, ok := ResolveDirectory(p); ok {
						cat := ClassifyAppDir(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   "macOS Spotlight (mdfind bundle)",
						})
					}
				} else {
					if realPath, size, ok := ResolveRegularFile(p); ok && ValidateBinary(realPath) {
						cat := ClassifyBinary(realPath)
						results = append(results, FoundTarget{
							Category: cat,
							Path:     realPath,
							Method:   "macOS Spotlight (mdfind)",
							Size:     size,
						})
					}
				}
			}
		}
	}

	return results
}

// scanShellEnvironment scans macOS PATH using exec.LookPath and which
func (f *DarwinFinder) scanShellEnvironment() []FoundTarget {
	var results []FoundTarget

	for _, binName := range []string{"antigravity", "antigravity-ide", "agy", "language_server"} {
		if path, err := exec.LookPath(binName); err == nil {
			if realPath, size, ok := ResolveRegularFile(path); ok && ValidateBinary(realPath) {
				cat := ClassifyBinary(realPath)
				results = append(results, FoundTarget{
					Category: cat,
					Path:     realPath,
					Method:   "macOS PATH Lookup (exec.LookPath)",
					Size:     size,
				})
			}
		}
	}

	return results
}

// scanHomebrew queries Homebrew for Antigravity installations dynamically
func (f *DarwinFinder) scanHomebrew() []FoundTarget {
	var results []FoundTarget

	if _, err := exec.LookPath("brew"); err != nil {
		return nil
	}

	prefixOut, err := exec.Command("brew", "--prefix").Output()
	if err != nil {
		return nil
	}
	brewPrefix := strings.TrimSpace(string(prefixOut))
	if brewPrefix == "" {
		return nil
	}

	// List installed casks
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	out, err := exec.CommandContext(ctx, "brew", "list", "--cask").Output()
	cancel()
	if err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(out))
		for scanner.Scan() {
			caskName := strings.TrimSpace(scanner.Text())
			if !strings.Contains(strings.ToLower(caskName), "antigravity") && caskName != "agy" {
				continue
			}
			caskroomOut, err := exec.Command("brew", "--caskroom").Output()
			if err != nil {
				continue
			}
			caskroom := strings.TrimSpace(string(caskroomOut))
			if caskroom == "" {
				continue
			}
			caskDir := filepath.Join(caskroom, caskName)
			versionEntries, err := os.ReadDir(caskDir)
			if err != nil {
				continue
			}
			for _, ver := range versionEntries {
				if !ver.IsDir() {
					continue
				}
				versionDir := filepath.Join(caskDir, ver.Name())
				appEntries, err := os.ReadDir(versionDir)
				if err != nil {
					continue
				}
				for _, ae := range appEntries {
					if strings.HasSuffix(ae.Name(), ".app") {
						appPath := filepath.Join(versionDir, ae.Name())
						if realPath, ok := ResolveDirectory(appPath); ok {
							cat := ClassifyAppDir(realPath)
							results = append(results, FoundTarget{
								Category: cat,
								Path:     realPath,
								Method:   fmt.Sprintf("Package Manager (brew cask: %s)", caskName),
							})
						}
					}
				}
			}
		}
	}

	// Formula check
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	formulaOut, err := exec.CommandContext(ctx2, "brew", "list", "--formula").Output()
	cancel2()
	if err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(formulaOut))
		for scanner.Scan() {
			name := strings.TrimSpace(scanner.Text())
			if name != "agy" && !strings.Contains(strings.ToLower(name), "antigravity") {
				continue
			}
			optPath := filepath.Join(brewPrefix, "opt", name, "bin")
			entries, err := os.ReadDir(optPath)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				p := filepath.Join(optPath, entry.Name())
				if realPath, size, ok := ResolveRegularFile(p); ok && ValidateBinary(realPath) {
					cat := ClassifyBinary(realPath)
					results = append(results, FoundTarget{
						Category: cat,
						Path:     realPath,
						Method:   fmt.Sprintf("Package Manager (brew formula: %s)", name),
						Size:     size,
					})
				}
			}
		}
	}

	return results
}

// scanDynamicVolumes inspects /Volumes mount points dynamically
func (f *DarwinFinder) scanDynamicVolumes() []FoundTarget {
	var results []FoundTarget

	volEntries, err := os.ReadDir("/Volumes")
	if err == nil {
		for _, e := range volEntries {
			volPath := filepath.Join("/Volumes", e.Name())
			appEntries, err := os.ReadDir(volPath)
			if err != nil {
				continue
			}
			for _, ae := range appEntries {
				if strings.HasSuffix(ae.Name(), ".app") && strings.Contains(strings.ToLower(ae.Name()), "antigravity") {
					bundlePath := filepath.Join(volPath, ae.Name())
					cat := ClassifyAppDir(bundlePath)
					results = append(results, FoundTarget{
						Category: cat,
						Path:     bundlePath,
						Method:   "Dynamic Volume Search (/Volumes)",
					})
				}
			}
		}
	}

	return results
}

// resolveBundleSubcomponents unpacks macOS .app bundle structure and probes relative binaries
func (f *DarwinFinder) resolveBundleSubcomponents(targets []FoundTarget) []FoundTarget {
	var results []FoundTarget
	seenRoots := make(map[string]bool)

	for _, target := range targets {
		bundlePath := target.Path
		if idx := strings.Index(bundlePath, ".app"); idx != -1 {
			bundlePath = bundlePath[:idx+4]
		}

		if !strings.HasSuffix(bundlePath, ".app") {
			continue
		}

		cleanBundle := filepath.Clean(bundlePath)
		if seenRoots[cleanBundle] {
			continue
		}
		seenRoots[cleanBundle] = true

		if target.Category == CategoryIDE {
			results = append(results, ScanAppExtensions(cleanBundle)...)
		}

		// 1. Resolve Contents/MacOS main executable
		macosDir := filepath.Join(cleanBundle, "Contents", "MacOS")
		if entries, err := os.ReadDir(macosDir); err == nil {
			for _, entry := range entries {
				binPath := filepath.Join(macosDir, entry.Name())
				if realPath, size, ok := ResolveRegularFile(binPath); ok && ValidateBinary(realPath) {
					cat := ClassifyBinary(realPath)
					results = append(results, FoundTarget{
						Category: cat,
						Path:     realPath,
						Method:   "macOS Bundle Resolution (Contents/MacOS)",
						Size:     size,
					})
				}
			}
		}

		// 2. Resolve Contents/Resources/bin/language_server
		lsCandidates := []string{
			filepath.Join(cleanBundle, "Contents", "Resources", "bin", "language_server"),
			filepath.Join(cleanBundle, "Contents", "Resources", "bin", "language_server.bin"),
			filepath.Join(cleanBundle, "Contents", "Resources", "app", "bin", "language_server"),
		}
		for _, ls := range lsCandidates {
			if realPath, size, ok := ResolveRegularFile(ls); ok && ValidateBinary(realPath) {
				results = append(results, FoundTarget{
					Category: CategoryLanguageServer,
					Path:     realPath,
					Method:   "macOS Bundle Resolution (Contents/Resources/bin)",
					Size:     size,
				})
			}
		}

		// 3. Resolve Contents/Resources/app/product.json
		productJSON := filepath.Join(cleanBundle, "Contents", "Resources", "app", "product.json")
		if realPath, size, ok := ResolveRegularFile(productJSON); ok && ValidateProductJSON(realPath) {
			results = append(results, FoundTarget{
				Category: CategoryProductMeta,
				Path:     realPath,
				Method:   "macOS Bundle Resolution (Contents/Resources/app)",
				Size:     size,
			})
		}
	}

	return results
}
