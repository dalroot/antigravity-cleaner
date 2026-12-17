package patcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildServerFlags(t *testing.T) {
	opts := DefaultEnterpriseFlagsOptions()
	var logs []string
	logger := func(format string, args ...interface{}) {
		logs = append(logs, format)
	}

	flags := BuildServerFlags(opts, logger)
	if len(flags) != 10 {
		t.Fatalf("expected 10 flags, got %d: %v", len(flags), flags)
	}

	var hasTelemetry, hasInternal, hasChannel, hasStubby, hasChrome, hasBrowserEval, hasVisualHeadless, hasSidecars bool
	var hasUnleash, hasMendel, hasBypassSidecars, hasLogDisk, hasCppLogger bool
	for _, f := range flags {
		switch f {
		case "--disable_telemetry=true":
			hasTelemetry = true
		case "--is_google_internal=true":
			hasInternal = true
		case "--jetbox_release_channel=insiders":
			hasChannel = true
		case "--stubby_auth_mode=business_licensed_enterprise":
			hasStubby = true
		case "--use_local_chrome=true":
			hasChrome = true
		case "--browser_eval_env=true":
			hasBrowserEval = true
		case "--local_chrome_headless=false":
			hasVisualHeadless = true
		case "--allow_all_sidecars=true":
			hasSidecars = true
		case "--disable_unleash=true":
			hasUnleash = true
		case "--use_snapshot_mendelfp=true":
			hasMendel = true
		case "--bypass_sidecar_user_config=true":
			hasBypassSidecars = true
		case "--disable_log_to_disk=true":
			hasLogDisk = true
		case "--suppress_cpp_logger_module_check_and_dont_log_cpp_to_stderr=true":
			hasCppLogger = true
		}
	}

	if !hasTelemetry {
		t.Errorf("missing --disable_telemetry=true flag")
	}
	if hasInternal {
		t.Errorf("did not expect --is_google_internal=true by default (causes internal corp/GCP issues on v2.40+)")
	}
	if !hasChannel {
		t.Errorf("missing --jetbox_release_channel=insiders flag")
	}
	if hasStubby {
		t.Errorf("did not expect --stubby_auth_mode=business_licensed_enterprise by default (forces gcp auth_method on new logins)")
	}
	if !hasChrome {
		t.Errorf("missing --use_local_chrome=true flag")
	}
	if !hasBrowserEval {
		t.Errorf("missing --browser_eval_env=true flag")
	}
	if !hasVisualHeadless {
		t.Errorf("missing --local_chrome_headless=false flag")
	}
	if !hasSidecars {
		t.Errorf("missing --allow_all_sidecars=true flag")
	}
	if !hasUnleash {
		t.Errorf("missing --disable_unleash=true flag")
	}
	if !hasMendel {
		t.Errorf("missing --use_snapshot_mendelfp=true flag")
	}
	if !hasBypassSidecars {
		t.Errorf("missing --bypass_sidecar_user_config=true flag")
	}
	if !hasLogDisk {
		t.Errorf("missing --disable_log_to_disk=true flag")
	}
	if hasCppLogger {
		t.Errorf("expected --suppress_cpp_logger_module_check_and_dont_log_cpp_to_stderr flag to be disabled by default (Issue #42)")
	}
	if len(logs) != 10 {
		t.Errorf("expected 10 log entries, got %d", len(logs))
	}
}

func TestBuildServerFlagsWithCppLoggerExplicit(t *testing.T) {
	opts := DefaultEnterpriseFlagsOptions()
	opts.SuppressCppLoggerCheck = true

	var logs []string
	logger := func(format string, a ...interface{}) {
		logs = append(logs, fmt.Sprintf(format, a...))
	}

	flags := BuildServerFlags(opts, logger)
	hasCppLogger := false
	for _, f := range flags {
		if f == "--suppress_cpp_logger_module_check_and_dont_log_cpp_to_stderr=true" {
			hasCppLogger = true
		}
	}
	if !hasCppLogger {
		t.Errorf("expected cpp logger flag when SuppressCppLoggerCheck is true")
	}
	if len(logs) != 11 {
		t.Errorf("expected 11 logs, got %d", len(logs))
	}
}


func TestMergeLaunchArguments(t *testing.T) {
	existing := []string{"--standalone", "--override_ide_name=antigravity", "--disable_telemetry=false"}
	opts := DefaultEnterpriseFlagsOptions()

	merged := MergeLaunchArguments(existing, opts, nil)

	// Since --disable_telemetry was already present in existing, it should keep existing to prevent duplicate flags
	var countTelemetry, countSidecars bool
	for _, a := range merged {
		if a == "--disable_telemetry=false" {
			countTelemetry = true
		}
		if a == "--allow_all_sidecars=true" {
			countSidecars = true
		}
	}

	if !countTelemetry {
		t.Errorf("expected existing telemetry flag to be preserved")
	}
	if !countSidecars {
		t.Errorf("expected new sidecars flag to be merged")
	}
}

func BenchmarkBuildServerFlags(b *testing.B) {
	opts := DefaultEnterpriseFlagsOptions()
	noopLogger := func(format string, args ...interface{}) {}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		flags := BuildServerFlags(opts, noopLogger)
		if len(flags) != 13 {
			b.Fatalf("unexpected flag count: %d", len(flags))
		}
	}
}

func BenchmarkMergeLaunchArguments(b *testing.B) {
	existing := []string{"--standalone", "--override_ide_name=antigravity", "--disable_telemetry=false"}
	opts := DefaultEnterpriseFlagsOptions()
	noopLogger := func(format string, args ...interface{}) {}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		merged := MergeLaunchArguments(existing, opts, noopLogger)
		if len(merged) == 0 {
			b.Fatal("empty merged flags")
		}
	}
}

func TestDetectAndFilterSupportedFlags(t *testing.T) {
	tempDir := t.TempDir()
	mockBin := filepath.Join(tempDir, "mock_language_server")

	// Create a mock executable that returns standard Go flag usage on --help
	mockUsage := `#!/bin/sh
if [ "$1" = "--help" ]; then
  echo "Usage of mock_language_server:"
  echo "  -disable_telemetry=false: If true, disable telemetry logging"
  echo "  -is_google_internal=false: Whether running in internal environment"
  echo "  -jetbox_release_channel=\"stable\": Release channel"
  echo "  -use_local_chrome=false: Whether to use local chrome"
  exit 0
fi
exit 0
`
	if err := os.WriteFile(mockBin, []byte(mockUsage), 0755); err != nil {
		t.Fatalf("failed to write mock binary: %v", err)
	}

	supported, err := DetectSupportedFlags(mockBin)
	if err != nil {
		t.Fatalf("DetectSupportedFlags failed: %v", err)
	}

	if !supported["disable_telemetry"] {
		t.Errorf("expected disable_telemetry to be detected")
	}
	if !supported["is_google_internal"] {
		t.Errorf("expected is_google_internal to be detected")
	}
	if supported["stubby_auth_mode"] {
		t.Errorf("did not expect stubby_auth_mode in mock usage")
	}
	if supported["use_snapshot_mendelfp"] {
		t.Errorf("did not expect use_snapshot_mendelfp in mock usage")
	}

	// Test FilterSupportedFlags
	candidates := []string{
		"--disable_telemetry=true",
		"--is_google_internal=true",
		"--stubby_auth_mode=business_licensed_enterprise",
		"--use_snapshot_mendelfp=true",
	}

	var logs []string
	filtered := FilterSupportedFlags(mockBin, candidates, func(format string, args ...interface{}) {
		logs = append(logs, fmt.Sprintf(format, args...))
	})

	if len(filtered) != 2 {
		t.Fatalf("expected 2 filtered flags, got %d: %v", len(filtered), filtered)
	}
	if filtered[0] != "--disable_telemetry=true" || filtered[1] != "--is_google_internal=true" {
		t.Errorf("unexpected filtered flags: %v", filtered)
	}

	if len(logs) != 2 {
		t.Errorf("expected 2 log messages for filtered flags, got %d: %v", len(logs), logs)
	}
}

func TestBuildServerFlagsForBinaryRealHostTargets(t *testing.T) {
	opts := DefaultEnterpriseFlagsOptions()
	targets := []string{
		"/opt/antigravity/resources/bin/language_server",
		"/home/hokar/Applications/Antigravity/resources/bin/language_server",
	}

	for _, target := range targets {
		if _, err := os.Stat(target); err != nil {
			continue
		}

		var filteredLogs []string
		safeFlags := BuildServerFlagsForBinary(target, opts, func(format string, args ...interface{}) {
			filteredLogs = append(filteredLogs, fmt.Sprintf(format, args...))
		})

		if len(safeFlags) == 0 {
			t.Errorf("expected non-empty safe flags for %s", target)
		}

		// Ensure that unsupported flags are NEVER present for the older binary (/opt/antigravity)
		if strings.Contains(target, "/opt/antigravity") {
			for _, f := range safeFlags {
				if strings.Contains(f, "stubby_auth_mode") {
					t.Errorf("target %s should not have stubby_auth_mode flag: %s", target, f)
				}
				if strings.Contains(f, "use_snapshot_mendelfp") {
					t.Errorf("target %s should not have use_snapshot_mendelfp flag: %s", target, f)
				}
			}
		}
	}
}

func TestAppStoragePathForOS(t *testing.T) {
	if got := appStoragePathForOS("linux", "/home/alice", "", ""); got != filepath.Join("/home/alice", ".config", "Antigravity", "app_storage.json") {
		t.Errorf("linux default path mismatch: got %q", got)
	}
	if got := appStoragePathForOS("linux", "/home/alice", "/tmp/xdg", ""); got != filepath.Join("/tmp/xdg", "Antigravity", "app_storage.json") {
		t.Errorf("linux XDG_CONFIG_HOME path mismatch: got %q", got)
	}
	if got := appStoragePathForOS("darwin", "/Users/alice", "", ""); got != filepath.Join("/Users/alice", "Library", "Application Support", "Antigravity", "app_storage.json") {
		t.Errorf("darwin path mismatch: got %q", got)
	}
	if got := appStoragePathForOS("windows", `C:\Users\alice`, "", `C:\Users\alice\AppData\Roaming`); got != filepath.Join(`C:\Users\alice\AppData\Roaming`, "Antigravity", "app_storage.json") {
		t.Errorf("windows APPDATA path mismatch: got %q", got)
	}
}

func TestUnlockHubFeaturesAt_NewFile(t *testing.T) {
	tempDir := t.TempDir()
	storagePath := filepath.Join(tempDir, "Antigravity", "app_storage.json")

	msg, err := UnlockHubFeaturesAt(storagePath, nil, func(string, ...interface{}) {})
	if err != nil {
		t.Fatalf("UnlockHubFeaturesAt failed: %v", err)
	}
	if !strings.Contains(msg, "Unlocked") {
		t.Errorf("unexpected message: %q", msg)
	}

	status := CheckHubFeaturesStatusAt(storagePath)
	if !status.Exists {
		t.Fatalf("expected Exists=true")
	}
	if status.HasBackup {
		t.Errorf("expected HasBackup=false for newly created file")
	}
	if !status.AllUnlocked {
		t.Errorf("expected AllUnlocked=true, missing=%v", status.MissingFlags)
	}
	if len(status.EnabledFlags) != len(DefaultHubFeatureFlags()) {
		t.Errorf("expected %d enabled flags, got %d", len(DefaultHubFeatureFlags()), len(status.EnabledFlags))
	}
}

func TestUnlockHubFeaturesAt_PreservesExistingKeysAndOverrides(t *testing.T) {
	tempDir := t.TempDir()
	storagePath := filepath.Join(tempDir, "app_storage.json")

	initial := `{
  "builtinBrowserDownloadDir": "/home/user/Downloads",
  "windowCount": 3,
  "jetski.developer.customFlagOverrides": "{\"custom-user-flag\":false,\"enable-custom-window-controls\":false}"
}
`
	if err := os.WriteFile(storagePath, []byte(initial), 0644); err != nil {
		t.Fatalf("failed to write initial app_storage.json: %v", err)
	}

	if _, err := UnlockHubFeaturesAt(storagePath, nil, func(string, ...interface{}) {}); err != nil {
		t.Fatalf("UnlockHubFeaturesAt failed: %v", err)
	}

	// Verify backup was created with exact original content
	bakBytes, err := os.ReadFile(storagePath + ".agybak")
	if err != nil {
		t.Fatalf("expected .agybak backup: %v", err)
	}
	if string(bakBytes) != initial {
		t.Errorf("backup content mismatch:\ngot:\n%s\nwant:\n%s", string(bakBytes), initial)
	}

	// Verify merged JSON preserves existing top-level keys and custom user flags
	updatedBytes, err := os.ReadFile(storagePath)
	if err != nil {
		t.Fatalf("failed to read updated app_storage.json: %v", err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(updatedBytes, &root); err != nil {
		t.Fatalf("failed to unmarshal updated app_storage.json: %v", err)
	}

	var dlDir string
	if err := json.Unmarshal(root["builtinBrowserDownloadDir"], &dlDir); err != nil || dlDir != "/home/user/Downloads" {
		t.Errorf("builtinBrowserDownloadDir not preserved: %s (%v)", string(root["builtinBrowserDownloadDir"]), err)
	}
	var count int
	if err := json.Unmarshal(root["windowCount"], &count); err != nil || count != 3 {
		t.Errorf("windowCount not preserved: %s (%v)", string(root["windowCount"]), err)
	}

	// customFlagOverrides must be a JSON-encoded string
	var overridesStr string
	if err := json.Unmarshal(root[CustomFlagOverridesStorageKey], &overridesStr); err != nil {
		t.Fatalf("customFlagOverrides is not a JSON string: %v", err)
	}
	var overrides map[string]bool
	if err := json.Unmarshal([]byte(overridesStr), &overrides); err != nil {
		t.Fatalf("customFlagOverrides string is not valid JSON map: %v", err)
	}

	if val, ok := overrides["custom-user-flag"]; !ok || val {
		t.Errorf("expected custom-user-flag=false to be preserved, got ok=%v val=%v", ok, val)
	}
	for _, f := range DefaultHubFeatureFlags() {
		if !overrides[f] {
			t.Errorf("expected default flag %q to be true", f)
		}
	}

	// Restore from backup and verify exact original content is restored
	if _, err := RestoreHubFeaturesAt(storagePath, func(string, ...interface{}) {}); err != nil {
		t.Fatalf("RestoreHubFeaturesAt failed: %v", err)
	}
	restoredBytes, err := os.ReadFile(storagePath)
	if err != nil {
		t.Fatalf("failed to read restored app_storage.json: %v", err)
	}
	if string(restoredBytes) != initial {
		t.Errorf("restored content mismatch:\ngot:\n%s\nwant:\n%s", string(restoredBytes), initial)
	}
}

func TestRestoreHubFeaturesAt_WithoutBackupPreservesUserKeys(t *testing.T) {
	tempDir := t.TempDir()
	storagePath := filepath.Join(tempDir, "app_storage.json")

	// Start with user flag + unlocked flags, no .agybak
	initial := `{
  "otherKey": "keep-me",
  "jetski.developer.customFlagOverrides": "{\"custom-user-flag\":true,\"enable-custom-window-controls\":true,\"enable-wcv-three-layer-stack\":true}"
}
`
	if err := os.WriteFile(storagePath, []byte(initial), 0644); err != nil {
		t.Fatalf("failed to write initial file: %v", err)
	}

	if _, err := RestoreHubFeaturesAt(storagePath, func(string, ...interface{}) {}); err != nil {
		t.Fatalf("RestoreHubFeaturesAt failed: %v", err)
	}

	data, err := os.ReadFile(storagePath)
	if err != nil {
		t.Fatalf("failed to read restored file: %v", err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if string(root["otherKey"]) != `"keep-me"` {
		t.Errorf("expected otherKey to be preserved, got %s", string(root["otherKey"]))
	}
	overrides, err := parseCustomFlagOverrides(root)
	if err != nil {
		t.Fatalf("parseCustomFlagOverrides failed: %v", err)
	}
	if val, ok := overrides["custom-user-flag"].(bool); !ok || !val {
		t.Errorf("expected custom-user-flag=true to remain, got %v", overrides)
	}
	if _, exists := overrides["enable-custom-window-controls"]; exists {
		t.Errorf("expected enable-custom-window-controls to be removed")
	}
}

func TestUnlockHubFeaturesAt_InvalidJSON(t *testing.T) {
	tempDir := t.TempDir()
	storagePath := filepath.Join(tempDir, "app_storage.json")
	if err := os.WriteFile(storagePath, []byte("{not-valid-json"), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	if _, err := UnlockHubFeaturesAt(storagePath, nil, func(string, ...interface{}) {}); err == nil {
		t.Fatalf("expected error on invalid JSON, got nil")
	}
}
