package patcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const (
	ssdMitigationManifestName = ".agy_ssd_mitigation.json"
	ssdMitigationBackupSuffix = ".agyssdbak"
	ssdMitigationVersion      = 1
)

// DefaultSSDMitigationSubdirs lists high-churn Antigravity/Electron cache and log
// directories that contribute to SSD write amplification.
var DefaultSSDMitigationSubdirs = []string{
	"logs",
	"GPUCache",
	"Code Cache",
	"CachedData",
}

// SSDMitigationOptions configures the optional, disabled-by-default SSD
// write-amplification mitigation helper.
type SSDMitigationOptions struct {
	// Enabled must be explicitly set to true; when false (default), EnableSSDMitigation
	// is a strict no-op.
	Enabled     bool
	ConfigDir   string
	VolatileDir string
	Subdirs     []string
}

// SSDMitigationEntry records a single redirected directory so it can be cleanly reverted.
type SSDMitigationEntry struct {
	Name         string `json:"name"`
	TargetPath   string `json:"target_path"`
	VolatilePath string `json:"volatile_path"`
	BackupPath   string `json:"backup_path,omitempty"`
	HadOriginal  bool   `json:"had_original"`
}

// SSDMitigationManifest persists the active mitigation state in ConfigDir.
type SSDMitigationManifest struct {
	Version     int                    `json:"version"`
	ConfigDir   string                 `json:"config_dir"`
	VolatileDir string                 `json:"volatile_dir"`
	Entries     []SSDMitigationEntry `json:"entries"`
}

// SSDMitigationResult summarizes the outcome of enabling or reverting mitigation.
type SSDMitigationResult struct {
	Applied    bool
	Reverted   bool
	Skipped    bool
	Reason     string
	Redirected []string
}

// SSDMitigationStatus describes whether SSD mitigation is currently active.
type SSDMitigationStatus struct {
	Enabled     bool
	ConfigDir   string
	VolatileDir string
	Redirected  []string
}

// DefaultSSDMitigationOptions returns the safe, disabled-by-default options.
func DefaultSSDMitigationOptions() SSDMitigationOptions {
	return SSDMitigationOptions{
		Enabled:   false,
		ConfigDir: defaultAntigravityConfigDir(),
		Subdirs:   append([]string(nil), DefaultSSDMitigationSubdirs...),
	}
}

func defaultAntigravityConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Antigravity")
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "Antigravity")
		}
		return filepath.Join(home, "AppData", "Roaming", "Antigravity")
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "Antigravity")
		}
		return filepath.Join(home, ".config", "Antigravity")
	}
}

func defaultVolatileDir() string {
	if runtime.GOOS == "linux" {
		if fi, err := os.Stat("/dev/shm"); err == nil && fi.IsDir() {
			return filepath.Join("/dev/shm", "agy-ssd-volatile")
		}
	}
	return filepath.Join(os.TempDir(), "agy-ssd-volatile")
}

// IsSSDMitigationEnabled reports whether SSD write-amplification mitigation is active
// for configDir (or the default Antigravity config directory when empty).
func IsSSDMitigationEnabled(configDir string) bool {
	st, err := GetSSDMitigationStatus(configDir)
	if err != nil {
		return false
	}
	return st.Enabled
}

// GetSSDMitigationStatus inspects the mitigation manifest in configDir.
func GetSSDMitigationStatus(configDir string) (SSDMitigationStatus, error) {
	if configDir == "" {
		configDir = defaultAntigravityConfigDir()
	}
	if configDir == "" {
		return SSDMitigationStatus{}, fmt.Errorf("cannot determine Antigravity config directory")
	}

	manifestPath := filepath.Join(configDir, ssdMitigationManifestName)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return SSDMitigationStatus{Enabled: false, ConfigDir: configDir}, nil
		}
		return SSDMitigationStatus{}, fmt.Errorf("failed to read mitigation manifest: %w", err)
	}

	var m SSDMitigationManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return SSDMitigationStatus{}, fmt.Errorf("corrupt mitigation manifest: %w", err)
	}

	var redirected []string
	for _, e := range m.Entries {
		redirected = append(redirected, e.Name)
	}
	return SSDMitigationStatus{
		Enabled:     len(m.Entries) > 0,
		ConfigDir:   m.ConfigDir,
		VolatileDir: m.VolatileDir,
		Redirected:  redirected,
	}, nil
}

// EnableSSDMitigation redirects high-churn cache/log directories to a volatile
// location when opts.Enabled is true. When opts.Enabled is false (default), it
// performs no filesystem changes and returns Skipped=true.
func EnableSSDMitigation(opts SSDMitigationOptions) (SSDMitigationResult, error) {
	if !opts.Enabled {
		return SSDMitigationResult{
			Skipped: true,
			Reason:  "SSD mitigation is disabled by default",
		}, nil
	}

	configDir := opts.ConfigDir
	if configDir == "" {
		configDir = defaultAntigravityConfigDir()
	}
	if configDir == "" {
		return SSDMitigationResult{}, fmt.Errorf("cannot determine Antigravity config directory")
	}
	fi, err := os.Stat(configDir)
	if err != nil || !fi.IsDir() {
		return SSDMitigationResult{}, fmt.Errorf("config directory does not exist: %s", configDir)
	}

	volatileDir := opts.VolatileDir
	if volatileDir == "" {
		volatileDir = defaultVolatileDir()
	}
	subdirs := opts.Subdirs
	if len(subdirs) == 0 {
		subdirs = DefaultSSDMitigationSubdirs
	}

	manifestPath := filepath.Join(configDir, ssdMitigationManifestName)
	if _, err := os.Stat(manifestPath); err == nil {
		st, stErr := GetSSDMitigationStatus(configDir)
		if stErr == nil && st.Enabled {
			return SSDMitigationResult{
				Skipped:    true,
				Reason:     "SSD mitigation already enabled",
				Redirected: st.Redirected,
			}, nil
		}
	}

	if err := os.MkdirAll(volatileDir, 0700); err != nil {
		return SSDMitigationResult{}, fmt.Errorf("failed to create volatile dir %s: %w", volatileDir, err)
	}

	manifest := SSDMitigationManifest{
		Version:     ssdMitigationVersion,
		ConfigDir:   configDir,
		VolatileDir: volatileDir,
	}

	var redirected []string
	for _, name := range subdirs {
		target := filepath.Join(configDir, name)
		volTarget := filepath.Join(volatileDir, name)
		backup := target + ssdMitigationBackupSuffix

		entry := SSDMitigationEntry{
			Name:         name,
			TargetPath:   target,
			VolatilePath: volTarget,
		}

		if lfi, lerr := os.Lstat(target); lerr == nil {
			if lfi.Mode()&os.ModeSymlink != 0 {
				if dest, rerr := os.Readlink(target); rerr == nil && dest == volTarget {
					manifest.Entries = append(manifest.Entries, entry)
					redirected = append(redirected, name)
					continue
				}
				return SSDMitigationResult{}, fmt.Errorf("target %s is already a symlink", target)
			}
			if _, berr := os.Lstat(backup); berr == nil {
				return SSDMitigationResult{}, fmt.Errorf("backup already exists at %s", backup)
			}
			if rerr := os.Rename(target, backup); rerr != nil {
				return SSDMitigationResult{}, fmt.Errorf("failed to back up %s: %w", target, rerr)
			}
			entry.HadOriginal = true
			entry.BackupPath = backup
		} else if !os.IsNotExist(lerr) {
			return SSDMitigationResult{}, fmt.Errorf("failed to stat %s: %w", target, lerr)
		}

		if err := os.MkdirAll(volTarget, 0700); err != nil {
			if entry.HadOriginal {
				_ = os.Rename(backup, target)
			}
			return SSDMitigationResult{}, fmt.Errorf("failed to create volatile subdir %s: %w", volTarget, err)
		}

		if err := os.Symlink(volTarget, target); err != nil {
			if entry.HadOriginal {
				_ = os.Rename(backup, target)
			}
			return SSDMitigationResult{}, fmt.Errorf("failed to symlink %s -> %s: %w", target, volTarget, err)
		}

		manifest.Entries = append(manifest.Entries, entry)
		redirected = append(redirected, name)
	}

	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return SSDMitigationResult{}, fmt.Errorf("failed to marshal mitigation manifest: %w", err)
	}
	if err := os.WriteFile(manifestPath, raw, 0600); err != nil {
		return SSDMitigationResult{}, fmt.Errorf("failed to write mitigation manifest: %w", err)
	}

	return SSDMitigationResult{
		Applied:    true,
		Redirected: redirected,
	}, nil
}

// RevertSSDMitigation cleanly restores any directories redirected by EnableSSDMitigation.
// It is idempotent and returns Skipped=true if mitigation is not currently active.
func RevertSSDMitigation(configDir string) (SSDMitigationResult, error) {
	if configDir == "" {
		configDir = defaultAntigravityConfigDir()
	}
	if configDir == "" {
		return SSDMitigationResult{}, fmt.Errorf("cannot determine Antigravity config directory")
	}

	manifestPath := filepath.Join(configDir, ssdMitigationManifestName)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return SSDMitigationResult{
				Skipped: true,
				Reason:  "SSD mitigation is not active",
			}, nil
		}
		return SSDMitigationResult{}, fmt.Errorf("failed to read mitigation manifest: %w", err)
	}

	var manifest SSDMitigationManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return SSDMitigationResult{}, fmt.Errorf("corrupt mitigation manifest: %w", err)
	}

	var reverted []string
	for _, entry := range manifest.Entries {
		if lfi, lerr := os.Lstat(entry.TargetPath); lerr == nil && lfi.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(entry.TargetPath); err != nil {
				return SSDMitigationResult{}, fmt.Errorf("failed to remove symlink %s: %w", entry.TargetPath, err)
			}
		}
		if entry.HadOriginal && entry.BackupPath != "" {
			if _, berr := os.Lstat(entry.BackupPath); berr == nil {
				if _, terr := os.Lstat(entry.TargetPath); os.IsNotExist(terr) {
					if err := os.Rename(entry.BackupPath, entry.TargetPath); err != nil {
						return SSDMitigationResult{}, fmt.Errorf("failed to restore %s from %s: %w", entry.TargetPath, entry.BackupPath, err)
					}
				}
			}
		}
		if entry.VolatilePath != "" {
			_ = os.RemoveAll(entry.VolatilePath)
		}
		reverted = append(reverted, entry.Name)
	}

	if err := os.Remove(manifestPath); err != nil && !os.IsNotExist(err) {
		return SSDMitigationResult{}, fmt.Errorf("failed to remove mitigation manifest: %w", err)
	}

	return SSDMitigationResult{
		Reverted:   true,
		Redirected: reverted,
	}, nil
}
