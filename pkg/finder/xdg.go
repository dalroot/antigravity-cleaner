package finder

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// XDGDataDirs resolves all candidate data directories per the Freedesktop.org XDG Base Directory Specification
func XDGDataDirs() []string {
	var dirs []string
	home, _ := os.UserHomeDir()

	// 1. $XDG_DATA_HOME (defaults to $HOME/.local/share)
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	if dataHome != "" {
		dirs = append(dirs, dataHome)
	}

	// 2. $XDG_DATA_DIRS (defaults to /usr/local/share/:/usr/share/)
	dataDirsEnv := os.Getenv("XDG_DATA_DIRS")
	if dataDirsEnv == "" {
		dataDirsEnv = "/usr/local/share/:/usr/share/"
	}

	for _, dir := range filepath.SplitList(dataDirsEnv) {
		clean := filepath.Clean(strings.TrimSpace(dir))
		if clean != "" && clean != "." {
			dirs = append(dirs, clean)
		}
	}

	// Deduplicate directory list
	seen := make(map[string]bool)
	var unique []string
	for _, d := range dirs {
		if !seen[d] {
			seen[d] = true
			unique = append(unique, d)
		}
	}
	return unique
}

// XDGUserDirs dynamically queries the standard user directories (Downloads, Desktop, etc.) per Freedesktop spec
func XDGUserDirs() map[string]string {
	userDirs := make(map[string]string)
	home, _ := os.UserHomeDir()

	// Try reading ~/.config/user-dirs.dirs first
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" && home != "" {
		configHome = filepath.Join(home, ".config")
	}
	userDirsFile := filepath.Join(configHome, "user-dirs.dirs")

	if data, err := os.ReadFile(userDirsFile); err == nil {
		scanner := bufio.NewScanner(bytes.NewReader(data))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				val := strings.Trim(strings.TrimSpace(parts[1]), "\"")
				if strings.HasPrefix(val, "$HOME") && home != "" {
					val = filepath.Join(home, strings.TrimPrefix(val, "$HOME"))
				}
				if val != "" {
					userDirs[key] = filepath.Clean(val)
				}
			}
		}
	}

	// If xdg-user-dir tool is installed, verify/augment
	if _, err := exec.LookPath("xdg-user-dir"); err == nil {
		for _, name := range []string{"DOWNLOAD", "DESKTOP", "DOCUMENTS"} {
			key := "XDG_" + name + "_DIR"
			if userDirs[key] == "" {
				if out, err := exec.Command("xdg-user-dir", name).Output(); err == nil {
					p := strings.TrimSpace(string(out))
					if p != "" {
						userDirs[key] = filepath.Clean(p)
					}
				}
			}
		}
	}

	// Standard fallbacks if not configured in environment
	if home != "" {
		if userDirs["XDG_DOWNLOAD_DIR"] == "" {
			userDirs["XDG_DOWNLOAD_DIR"] = filepath.Join(home, "Downloads")
		}
		if userDirs["XDG_DESKTOP_DIR"] == "" {
			userDirs["XDG_DESKTOP_DIR"] = filepath.Join(home, "Desktop")
		}
	}

	return userDirs
}

// XDGDesktopEntry holds parsed metadata from a .desktop file
type XDGDesktopEntry struct {
	FilePath string
	Name     string
	Exec     string
	TryExec  string
}

// ScanXDGDesktopEntries dynamically discovers all Antigravity-related desktop entries across all XDG locations
func ScanXDGDesktopEntries() []FoundTarget {
	var results []FoundTarget
	dataDirs := XDGDataDirs()

	for _, baseDir := range dataDirs {
		appsDir := filepath.Join(baseDir, "applications")
		if _, err := os.Stat(appsDir); err != nil {
			continue
		}

		_ = filepath.Walk(appsDir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}

			if !strings.HasSuffix(info.Name(), ".desktop") {
				return nil
			}

			entry, isRelevant := parseDesktopFile(path)
			if !isRelevant {
				return nil
			}

			// Helper to add executable or unwrap script
			processExec := func(cmdLine string, methodTag string) {
				binPath := cleanXDGExecLine(cmdLine)
				if binPath == "" {
					return
				}

				if IsScript(binPath) {
					// Unwrap launcher script dynamically to find the real native binary
					for _, unwrapPath := range extractExecutablesFromScript(binPath) {
						if realPath, size, ok := ResolveRegularFile(unwrapPath); ok && ValidateNativeBinary(realPath) {
							cat := ClassifyBinary(realPath)
							results = append(results, FoundTarget{
								Category: cat,
								Path:     realPath,
								Method:   methodTag + " (Unwrapped)",
								Size:     size,
								Extra:    filepath.Base(path),
							})
						}
					}
				} else if realPath, size, ok := ResolveRegularFile(binPath); ok && ValidateNativeBinary(realPath) {
					cat := ClassifyBinary(realPath)
					results = append(results, FoundTarget{
						Category: cat,
						Path:     realPath,
						Method:   methodTag,
						Size:     size,
						Extra:    filepath.Base(path),
					})
				}
			}

			if entry.TryExec != "" {
				processExec(entry.TryExec, "XDG Desktop Entry (TryExec)")
			}
			if entry.Exec != "" {
				processExec(entry.Exec, "XDG Desktop Entry (Exec)")
			}

			return nil
		})
	}

	return results
}

// parseDesktopFile reads and evaluates a .desktop entry according to Freedesktop standards
func parseDesktopFile(path string) (*XDGDesktopEntry, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}

	entry := &XDGDesktopEntry{FilePath: path}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	inDesktopEntry := false
	isRelevant := false

	lowerFileName := strings.ToLower(filepath.Base(path))
	if strings.Contains(lowerFileName, "antigravity") || strings.Contains(lowerFileName, "agy") {
		isRelevant = true
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inDesktopEntry = (line == "[Desktop Entry]")
			continue
		}
		if !inDesktopEntry {
			continue
		}

		if strings.HasPrefix(line, "Name=") && entry.Name == "" {
			entry.Name = strings.TrimPrefix(line, "Name=")
			if strings.Contains(strings.ToLower(entry.Name), "antigravity") {
				isRelevant = true
			}
		} else if strings.HasPrefix(line, "Exec=") && entry.Exec == "" {
			entry.Exec = strings.TrimPrefix(line, "Exec=")
			if strings.Contains(strings.ToLower(entry.Exec), "antigravity") || strings.Contains(strings.ToLower(entry.Exec), "agy") {
				isRelevant = true
			}
		} else if strings.HasPrefix(line, "TryExec=") && entry.TryExec == "" {
			entry.TryExec = strings.TrimPrefix(line, "TryExec=")
			if strings.Contains(strings.ToLower(entry.TryExec), "antigravity") || strings.Contains(strings.ToLower(entry.TryExec), "agy") {
				isRelevant = true
			}
		}
	}

	return entry, isRelevant
}

// cleanXDGExecLine strips XDG field codes (%f, %F, %u, %U, etc.) and quotes
func cleanXDGExecLine(execLine string) string {
	parts := strings.Fields(execLine)
	if len(parts) == 0 {
		return ""
	}

	first := parts[0]
	if strings.HasPrefix(execLine, "\"") {
		endQuote := strings.Index(execLine[1:], "\"")
		if endQuote != -1 {
			first = execLine[1 : endQuote+1]
		}
	} else if strings.HasPrefix(execLine, "'") {
		endQuote := strings.Index(execLine[1:], "'")
		if endQuote != -1 {
			first = execLine[1 : endQuote+1]
		}
	}

	first = strings.Trim(first, "\"'")
	if (first == "env" || first == "sh" || first == "bash") && len(parts) > 1 {
		for _, arg := range parts[1:] {
			if !strings.Contains(arg, "=") && !strings.HasPrefix(arg, "-") {
				first = strings.Trim(arg, "\"'")
				break
			}
		}
	}

	return first
}

// extractExecutablesFromScript dynamically parses a wrapper script looking for target binary paths
func extractExecutablesFromScript(scriptPath string) []string {
	data, err := os.ReadFile(scriptPath)
	if err != nil {
		return nil
	}

	var candidates []string
	// Match variable assignments: APP_PATH="/path/to/antigravity" or BINARY="/path/to/antigravity"
	assignRegex := regexp.MustCompile(`(?m)(?:APP_PATH|BINARY|EXE|PATH_TO_APP|TARGET)=["']?([^"'\n\r]+antigravity[^"'\n\r]*)["']?`)
	matches := assignRegex.FindAllStringSubmatch(string(data), -1)
	for _, m := range matches {
		if len(m) > 1 {
			candidates = append(candidates, strings.TrimSpace(m[1]))
		}
	}

	// Match direct invocations or exec commands: exec "/path/to/antigravity" "$@"
	execRegex := regexp.MustCompile(`(?m)(?:exec\s+)?["']?(/[^"'\s\n\r]+(?:antigravity|language_server)[^"'\s\n\r]*)["']?`)
	execMatches := execRegex.FindAllStringSubmatch(string(data), -1)
	for _, m := range execMatches {
		if len(m) > 1 {
			candidates = append(candidates, strings.TrimSpace(m[1]))
		}
	}

	return candidates
}
