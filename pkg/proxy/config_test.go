package proxy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSmartProxyConfig_DefaultAndToggle(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "nested", "config.json")
	t.Setenv("AGC_CONFIG_PATH", cfgPath)
	t.Setenv("AGC_SMART_PROXY", "")

	// Default when file does not exist is enabled (backward compatible).
	if !IsSmartProxyEnabled() {
		t.Fatal("expected Smart Proxy to default to enabled when config is missing")
	}

	// Persist disabled state.
	if err := SetSmartProxyEnabled(false); err != nil {
		t.Fatalf("SetSmartProxyEnabled(false) failed: %v", err)
	}
	if IsSmartProxyEnabled() {
		t.Fatal("expected Smart Proxy to be disabled after saving false")
	}

	// Persist enabled state.
	if err := SetSmartProxyEnabled(true); err != nil {
		t.Fatalf("SetSmartProxyEnabled(true) failed: %v", err)
	}
	if !IsSmartProxyEnabled() {
		t.Fatal("expected Smart Proxy to be enabled after saving true")
	}
}

func TestSmartProxyConfig_EnvOverride(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("AGC_CONFIG_PATH", cfgPath)

	if err := SetSmartProxyEnabled(true); err != nil {
		t.Fatalf("SetSmartProxyEnabled(true) failed: %v", err)
	}

	for _, val := range []string{"0", "false", "NO", " off "} {
		t.Setenv("AGC_SMART_PROXY", val)
		if IsSmartProxyEnabled() {
			t.Errorf("expected AGC_SMART_PROXY=%q to disable Smart Proxy", val)
		}
	}

	if err := SetSmartProxyEnabled(false); err != nil {
		t.Fatalf("SetSmartProxyEnabled(false) failed: %v", err)
	}

	for _, val := range []string{"1", "true", "YES", " on "} {
		t.Setenv("AGC_SMART_PROXY", val)
		if !IsSmartProxyEnabled() {
			t.Errorf("expected AGC_SMART_PROXY=%q to enable Smart Proxy", val)
		}
	}

	// Invalid env value falls back to persisted config.
	t.Setenv("AGC_SMART_PROXY", "maybe")
	if IsSmartProxyEnabled() {
		t.Error("expected invalid AGC_SMART_PROXY to fall back to config file (false)")
	}
}

func TestSmartProxyConfig_CorruptFileFallsBackToDefault(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("AGC_CONFIG_PATH", cfgPath)
	t.Setenv("AGC_SMART_PROXY", "")

	if err := os.WriteFile(cfgPath, []byte("{not valid json"), 0600); err != nil {
		t.Fatalf("failed to write corrupt config: %v", err)
	}
	if !IsSmartProxyEnabled() {
		t.Fatal("expected corrupt config.json to safely fall back to enabled")
	}
}
