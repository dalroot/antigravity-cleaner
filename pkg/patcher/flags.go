package patcher

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// defaultFlagsLogger provides structured logging with [FLAGS] tag
var defaultFlagsLogger LogFunc = func(format string, args ...interface{}) {
	log.Printf("[FLAGS] "+format, args...)
}

// EnterpriseFlagsOptions specifies options for tuning language_server runtime behavior
type EnterpriseFlagsOptions struct {
	// DisableTelemetry when true prevents tracking, git logs, and IP leakage
	DisableTelemetry bool
	// IsGoogleInternal when true unlocks enterprise tier, Mendel experiments, and URL denylist bypass
	IsGoogleInternal bool
	// JetboxReleaseChannel sets the release channel (e.g. "insiders", "autopush", "stable")
	JetboxReleaseChannel string
	// StubbyAuthMode sets the enterprise auth mode (e.g. "business_licensed_enterprise")
	StubbyAuthMode string
	// UseLocalChrome enables local Google Chrome integration
	UseLocalChrome bool
	// BrowserEvalEnv enables the browser evaluation environment
	BrowserEvalEnv bool
	// LocalChromeHeadless controls whether local Chrome is headless
	LocalChromeHeadless bool
	// AllowAllSidecars permits running any sidecar or MCP process without signature restrictions
	AllowAllSidecars bool
	// DisableUnleash when true halts remote Unleash feature-gating & region-locks
	DisableUnleash bool
	// UseSnapshotMendelfp when true prevents live Mendel experimentation polling
	UseSnapshotMendelfp bool
	// BypassSidecarUserConfig when true keeps all AI sidecars and companions permanently enabled
	BypassSidecarUserConfig bool
	// DisableLogToDisk prevents write EIO and massive local disk logs
	DisableLogToDisk bool
	// SuppressCppLoggerCheck suppresses C++ stderr flood
	SuppressCppLoggerCheck bool
}

// DefaultEnterpriseFlagsOptions returns the recommended production defaults based on REA findings
func DefaultEnterpriseFlagsOptions() EnterpriseFlagsOptions {
	return EnterpriseFlagsOptions{
		DisableTelemetry:        true,
		IsGoogleInternal:        false, // Disabled by default on v2.40+: skips external user migrations and triggers internal corp paths
		JetboxReleaseChannel:   "insiders",
		StubbyAuthMode:          "",    // Disabled by default on v2.40+: business_licensed_enterprise forces auth_method="gcp" on new logins, causing "No models available / IAM permissions" on personal Gmail & Google AI Pro accounts
		UseLocalChrome:          true,
		BrowserEvalEnv:          true,
		LocalChromeHeadless:     false,
		AllowAllSidecars:        true,
		DisableUnleash:          true,
		UseSnapshotMendelfp:     true,
		BypassSidecarUserConfig: true,
		DisableLogToDisk:        true,
		SuppressCppLoggerCheck:  false, // Issue #42: Removed in Antigravity 2.28.2+, causes fatal exit status 2 if passed
	}
}


// BuildServerFlags generates the slice of CLI arguments to pass to language_server
func BuildServerFlags(opts EnterpriseFlagsOptions, logger LogFunc) []string {
	if logger == nil {
		logger = defaultFlagsLogger
	}

	var flags []string

	if opts.DisableTelemetry {
		flags = append(flags, "--disable_telemetry=true")
		logger("Applied privacy flag: --disable_telemetry=true (Halts telemetry, Git logging and error traces)")
	}

	if opts.IsGoogleInternal {
		flags = append(flags, "--is_google_internal=true")
		logger("Applied enterprise flag: --is_google_internal=true (Unlocks internal payload metadata and experiments)")
	}

	if opts.JetboxReleaseChannel != "" {
		flags = append(flags, "--jetbox_release_channel="+opts.JetboxReleaseChannel)
		logger("Applied release channel: --jetbox_release_channel=" + opts.JetboxReleaseChannel)
	}

	if opts.StubbyAuthMode != "" {
		flags = append(flags, "--stubby_auth_mode="+opts.StubbyAuthMode)
		logger("Applied stubby auth mode: --stubby_auth_mode=" + opts.StubbyAuthMode)
	}

	if opts.UseLocalChrome {
		flags = append(flags, "--use_local_chrome=true")
		logger("Applied local Chrome flag: --use_local_chrome=true")
	}

	if opts.BrowserEvalEnv {
		flags = append(flags, "--browser_eval_env=true")
		logger("Applied browser eval flag: --browser_eval_env=true")
	}

	if !opts.LocalChromeHeadless {
		flags = append(flags, "--local_chrome_headless=false")
		logger("Applied visual browser flag: --local_chrome_headless=false")
	}

	if opts.AllowAllSidecars {
		flags = append(flags, "--allow_all_sidecars=true")
		logger("Applied sidecar policy flag: --allow_all_sidecars=true (Unlocks all local companion processes and MCPs)")
	}

	if opts.DisableUnleash {
		flags = append(flags, "--disable_unleash=true")
		logger("Applied region gate bypass flag: --disable_unleash=true (Halts remote Unleash geographic gating)")
	}

	if opts.UseSnapshotMendelfp {
		flags = append(flags, "--use_snapshot_mendelfp=true")
		logger("Applied experiment shield flag: --use_snapshot_mendelfp=true (Forces embedded snapshot, halts server polling)")
	}

	if opts.BypassSidecarUserConfig {
		flags = append(flags, "--bypass_sidecar_user_config=true")
		logger("Applied sidecar config bypass: --bypass_sidecar_user_config=true (Forces all sidecars enabled)")
	}

	if opts.DisableLogToDisk {
		flags = append(flags, "--disable_log_to_disk=true")
		logger("Applied disk shield flag: --disable_log_to_disk=true (Prevents massive local log dumps and write EIO)")
	}

	if opts.SuppressCppLoggerCheck {
		flags = append(flags, "--suppress_cpp_logger_module_check_and_dont_log_cpp_to_stderr=true")
		logger("Applied stderr shield: --suppress_cpp_logger_module_check_and_dont_log_cpp_to_stderr=true")
	}

	return flags
}

// DetectSupportedFlags inspects a language_server binary to determine which CLI flags it natively supports.
// It executes '<binPath> --help' with a short timeout and parses the usage declaration.
// This prevents fatal Go runtime exits (status 2: 'flags provided but not defined') across different core builds (Issue #48).
func DetectSupportedFlags(binPath string) (map[string]bool, error) {
	if binPath == "" {
		return nil, fmt.Errorf("empty binary path")
	}
	if fi, err := os.Stat(binPath); err != nil || fi.IsDir() {
		return nil, fmt.Errorf("invalid binary path %q: %w", binPath, err)
	}

	supported := make(map[string]bool)

	// 1. Proactive execution probe with --help
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binPath, "--help")
	output, _ := cmd.CombinedOutput()
	if len(output) > 0 {
		scanner := bufio.NewScanner(bytes.NewReader(output))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "-") {
				parts := strings.SplitN(line, ":", 2)
				flagPart := strings.TrimLeft(parts[0], "-")
				flagName := strings.TrimSpace(strings.SplitN(flagPart, "=", 2)[0])
				if flagName != "" {
					supported[flagName] = true
				}
			}
		}
	}

	if len(supported) > 0 {
		return supported, nil
	}

	// 2. Fallback: Scan binary content for known flag string markers if --help yielded nothing
	data, err := os.ReadFile(binPath)
	if err != nil {
		return nil, err
	}

	candidateMarkers := []string{
		"disable_telemetry",
		"is_google_internal",
		"jetbox_release_channel",
		"stubby_auth_mode",
		"use_stubby_auth",
		"use_local_chrome",
		"browser_eval_env",
		"local_chrome_headless",
	}

	for _, m := range candidateMarkers {
		if bytes.Contains(data, []byte(m)) {
			supported[m] = true
		}
	}

	return supported, nil
}

// FilterSupportedFlags validates candidate flags against the binary's actual registered flags.
// If supported flags cannot be probed (e.g. non-binary or mock test file), candidates are retained.
func FilterSupportedFlags(binPath string, candidateFlags []string, logger LogFunc) []string {
	if binPath == "" || len(candidateFlags) == 0 {
		return candidateFlags
	}

	supported, err := DetectSupportedFlags(binPath)
	if err != nil || len(supported) == 0 {
		return candidateFlags
	}

	binBase := filepath.Base(binPath)
	var filtered []string
	for _, flag := range candidateFlags {
		flagName := strings.TrimLeft(flag, "-")
		flagName = strings.TrimSpace(strings.SplitN(flagName, "=", 2)[0])
		if supported[flagName] {
			filtered = append(filtered, flag)
		} else {
			if logger != nil {
				logger("Probed %s: filtered unsupported runtime flag %s (preventing status 2 crash, closes #48)", binBase, flag)
			}
		}
	}

	return filtered
}

// BuildServerFlagsForBinary generates safe, verified CLI arguments specifically tailored for the target binary.
func BuildServerFlagsForBinary(binPath string, opts EnterpriseFlagsOptions, logger LogFunc) []string {
	if logger == nil {
		logger = defaultFlagsLogger
	}
	if supported, err := DetectSupportedFlags(binPath); err == nil && supported["http_server_port"] {
		// Antigravity v2.40.0+ enforces Unified Session / Select plan (plans.go) and rejects
		// personal accounts with "You are not logged into Antigravity." or IAM errors when
		// internal/enterprise flags are forced.
		if opts.IsGoogleInternal || opts.StubbyAuthMode != "" || opts.JetboxReleaseChannel != "" {
			logger("Detected Antigravity 2.40.0+ (http_server_port): skipping --is_google_internal, --stubby_auth_mode, and --jetbox_release_channel to preserve Unified Session")
			opts.IsGoogleInternal = false
			opts.StubbyAuthMode = ""
			opts.JetboxReleaseChannel = ""
		}
	}
	candidateFlags := BuildServerFlags(opts, logger)
	return FilterSupportedFlags(binPath, candidateFlags, logger)
}


// MergeLaunchArguments merges recommended flags into an existing argument list without duplicates
func MergeLaunchArguments(existingArgs []string, opts EnterpriseFlagsOptions, logger LogFunc) []string {
	recommended := BuildServerFlags(opts, logger)
	result := make([]string, len(existingArgs))
	copy(result, existingArgs)

	existingSet := make(map[string]bool)
	for _, arg := range existingArgs {
		key := strings.SplitN(arg, "=", 2)[0]
		existingSet[key] = true
	}

	for _, rec := range recommended {
		key := strings.SplitN(rec, "=", 2)[0]
		if !existingSet[key] {
			result = append(result, rec)
		}
	}

	return result
}

const (
	// CustomFlagOverridesStorageKey is the key in Antigravity Hub's app_storage.json
	// that stores a JSON-encoded string map of Mendel flag overrides (flag -> bool).
	CustomFlagOverridesStorageKey = "jetski.developer.customFlagOverrides"
)

// DefaultHubFeatureFlags returns the verified Antigravity v2.39.0 Hub feature flags
// read from app_storage.json before server GetMendelFlags polling.
func DefaultHubFeatureFlags() []string {
	return []string{
		"enable-remote-control-hub-browser-stream",
		"enable-browser-chrome-cookie-import",
		"enable-custom-window-controls",
		"enable-wcv-three-layer-stack",
		"enable-agy-hub-cua-windows",
		"enable-agy-hub-cua-macos",
		"enable-agy-hub-cua-fg-stage-mode",
		"enable-agy-hub-cua-fg-screen-indicator",
		"enable-agy-hub-cua-bg-passthrough",
		"enable-agy-hub-cua-bg-permissive",
		"enable-agy-hub-cua-tray",
		"enable-agy-hub-cua-bg-input",
		"enable-agy-hub-cua-ax-diff",
	}
}

// HubFeaturesStatus describes the current state of Hub feature flag overrides in app_storage.json.
type HubFeaturesStatus struct {
	StoragePath  string
	Exists       bool
	HasBackup    bool
	TotalFlags   int
	EnabledFlags []string
	MissingFlags []string
	AllUnlocked  bool
}

func appStoragePathForOS(goos, home, xdgConfigHome, appData string) string {
	switch goos {
	case "linux":
		base := xdgConfigHome
		if base == "" && home != "" {
			base = filepath.Join(home, ".config")
		}
		if base == "" {
			return ""
		}
		return filepath.Join(base, "Antigravity", "app_storage.json")
	case "darwin":
		if home == "" {
			return ""
		}
		return filepath.Join(home, "Library", "Application Support", "Antigravity", "app_storage.json")
	case "windows":
		base := appData
		if base == "" && home != "" {
			base = filepath.Join(home, "AppData", "Roaming")
		}
		if base == "" {
			return ""
		}
		return filepath.Join(base, "Antigravity", "app_storage.json")
	default:
		if home == "" {
			return ""
		}
		return filepath.Join(home, ".config", "Antigravity", "app_storage.json")
	}
}

// FindAppStoragePath returns the standard OS path to Antigravity Hub's app_storage.json.
func FindAppStoragePath() string {
	home, _ := os.UserHomeDir()
	return appStoragePathForOS(runtime.GOOS, home, os.Getenv("XDG_CONFIG_HOME"), os.Getenv("APPDATA"))
}

func readAppStorageMap(storagePath string) (map[string]json.RawMessage, bool, error) {
	data, err := os.ReadFile(storagePath)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]json.RawMessage), false, nil
		}
		return nil, false, fmt.Errorf("failed to read %s: %w", storagePath, err)
	}

	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return make(map[string]json.RawMessage), true, nil
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &root); err != nil {
		return nil, true, fmt.Errorf("invalid JSON in %s: %w", storagePath, err)
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}
	return root, true, nil
}

func parseCustomFlagOverrides(root map[string]json.RawMessage) (map[string]any, error) {
	overrides := make(map[string]any)
	rawEntry, exists := root[CustomFlagOverridesStorageKey]
	if !exists || len(bytes.TrimSpace(rawEntry)) == 0 || string(bytes.TrimSpace(rawEntry)) == "null" {
		return overrides, nil
	}

	var encoded string
	if err := json.Unmarshal(rawEntry, &encoded); err != nil {
		return nil, fmt.Errorf("%s is not a JSON string: %w", CustomFlagOverridesStorageKey, err)
	}
	if strings.TrimSpace(encoded) == "" {
		return overrides, nil
	}
	if err := json.Unmarshal([]byte(encoded), &overrides); err != nil {
		return nil, fmt.Errorf("%s does not contain a valid JSON object: %w", CustomFlagOverridesStorageKey, err)
	}
	if overrides == nil {
		overrides = make(map[string]any)
	}
	return overrides, nil
}

func writeAppStorageMap(storagePath string, root map[string]json.RawMessage) error {
	if err := os.MkdirAll(filepath.Dir(storagePath), 0755); err != nil {
		return FormatAppManagementError("creating app_storage directory", filepath.Dir(storagePath), err)
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal app_storage.json: %w", err)
	}
	out = append(out, '\n')
	return AtomicWrite(storagePath, out)
}

// UnlockHubFeatures unlocks verified Antigravity v2.39.0 Hub feature flags in the default app_storage.json.
func UnlockHubFeatures(logger LogFunc) (string, error) {
	storagePath := FindAppStoragePath()
	if storagePath == "" {
		return "", fmt.Errorf("could not determine Antigravity userData app_storage.json path")
	}
	return UnlockHubFeaturesAt(storagePath, nil, logger)
}

// UnlockHubFeaturesAt safely merges feature flag overrides into app_storage.json at storagePath.
// When flags is nil or empty, DefaultHubFeatureFlags() are all enabled.
// All existing keys in app_storage.json and jetski.developer.customFlagOverrides are preserved.
func UnlockHubFeaturesAt(storagePath string, flags map[string]bool, logger LogFunc) (string, error) {
	if logger == nil {
		logger = defaultFlagsLogger
	}
	if storagePath == "" {
		return "", fmt.Errorf("empty app_storage.json path")
	}

	targetFlags := flags
	if len(targetFlags) == 0 {
		defaults := DefaultHubFeatureFlags()
		targetFlags = make(map[string]bool, len(defaults))
		for _, f := range defaults {
			targetFlags[f] = true
		}
	}

	root, existed, err := readAppStorageMap(storagePath)
	if err != nil {
		return "", err
	}
	if existed {
		if _, err := BackupFile(storagePath); err != nil {
			return "", fmt.Errorf("failed to backup app_storage.json: %w", err)
		}
	}

	overrides, err := parseCustomFlagOverrides(root)
	if err != nil {
		return "", err
	}

	for flag, enabled := range targetFlags {
		overrides[flag] = enabled
	}

	encodedOverrides, err := json.Marshal(overrides)
	if err != nil {
		return "", fmt.Errorf("failed to encode %s: %w", CustomFlagOverridesStorageKey, err)
	}
	rawStringValue, err := json.Marshal(string(encodedOverrides))
	if err != nil {
		return "", fmt.Errorf("failed to wrap %s: %w", CustomFlagOverridesStorageKey, err)
	}
	root[CustomFlagOverridesStorageKey] = rawStringValue

	if err := writeAppStorageMap(storagePath, root); err != nil {
		return "", err
	}

	logger("Unlocked %d Hub feature flags in %s", len(targetFlags), storagePath)
	return fmt.Sprintf("Unlocked %d Hub feature flags in %s", len(targetFlags), storagePath), nil
}

// RestoreHubFeatures restores app_storage.json from backup or removes injected Hub feature flags.
func RestoreHubFeatures(logger LogFunc) (string, error) {
	storagePath := FindAppStoragePath()
	if storagePath == "" {
		return "", fmt.Errorf("could not determine Antigravity userData app_storage.json path")
	}
	return RestoreHubFeaturesAt(storagePath, logger)
}

// RestoreHubFeaturesAt restores app_storage.json at storagePath from its .agybak snapshot if present,
// or otherwise removes the default unlocked feature flags while preserving all other keys.
func RestoreHubFeaturesAt(storagePath string, logger LogFunc) (string, error) {
	if logger == nil {
		logger = defaultFlagsLogger
	}
	if storagePath == "" {
		return "", fmt.Errorf("empty app_storage.json path")
	}

	bakPath := storagePath + ".agybak"
	if _, err := os.Stat(bakPath); err == nil {
		if err := RestoreFile(storagePath); err != nil {
			return "", err
		}
		logger("Restored %s from backup %s", storagePath, bakPath)
		return fmt.Sprintf("Restored %s from backup", storagePath), nil
	}

	root, existed, err := readAppStorageMap(storagePath)
	if err != nil {
		return "", err
	}
	if !existed {
		return "", fmt.Errorf("no app_storage.json or backup found at %s", storagePath)
	}

	overrides, err := parseCustomFlagOverrides(root)
	if err != nil {
		return "", err
	}

	for _, f := range DefaultHubFeatureFlags() {
		delete(overrides, f)
	}

	if len(overrides) == 0 {
		delete(root, CustomFlagOverridesStorageKey)
	} else {
		encodedOverrides, err := json.Marshal(overrides)
		if err != nil {
			return "", fmt.Errorf("failed to encode %s: %w", CustomFlagOverridesStorageKey, err)
		}
		rawStringValue, err := json.Marshal(string(encodedOverrides))
		if err != nil {
			return "", fmt.Errorf("failed to wrap %s: %w", CustomFlagOverridesStorageKey, err)
		}
		root[CustomFlagOverridesStorageKey] = rawStringValue
	}

	if err := writeAppStorageMap(storagePath, root); err != nil {
		return "", err
	}

	logger("Removed unlocked Hub feature flags from %s", storagePath)
	return fmt.Sprintf("Removed unlocked Hub feature flags from %s", storagePath), nil
}

// CheckHubFeaturesStatus inspects the default app_storage.json and reports which Hub feature flags are enabled.
func CheckHubFeaturesStatus() HubFeaturesStatus {
	return CheckHubFeaturesStatusAt(FindAppStoragePath())
}

// CheckHubFeaturesStatusAt inspects app_storage.json at storagePath and reports which Hub feature flags are enabled.
func CheckHubFeaturesStatusAt(storagePath string) HubFeaturesStatus {
	defaults := DefaultHubFeatureFlags()
	status := HubFeaturesStatus{
		StoragePath: storagePath,
		TotalFlags:  len(defaults),
	}
	if storagePath == "" {
		status.MissingFlags = append([]string(nil), defaults...)
		return status
	}

	if _, err := os.Stat(storagePath + ".agybak"); err == nil {
		status.HasBackup = true
	}

	root, existed, err := readAppStorageMap(storagePath)
	status.Exists = existed
	if err != nil || !existed {
		status.MissingFlags = append([]string(nil), defaults...)
		return status
	}

	overrides, err := parseCustomFlagOverrides(root)
	if err != nil {
		status.MissingFlags = append([]string(nil), defaults...)
		return status
	}

	for _, f := range defaults {
		if val, ok := overrides[f].(bool); ok && val {
			status.EnabledFlags = append(status.EnabledFlags, f)
		} else {
			status.MissingFlags = append(status.MissingFlags, f)
		}
	}
	sort.Strings(status.EnabledFlags)
	sort.Strings(status.MissingFlags)
	status.AllUnlocked = len(status.MissingFlags) == 0 && status.TotalFlags > 0
	return status
}
