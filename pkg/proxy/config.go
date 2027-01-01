package proxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Config stores persistent user preferences for Antigravity Cleaner.
type Config struct {
	SmartProxyEnabled *bool `json:"smart_proxy_enabled,omitempty"`
}

// ConfigPath returns the path to the persistent config.json file.
// Honors AGC_CONFIG_PATH when set (useful for tests and portable setups).
func ConfigPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("AGC_CONFIG_PATH")); override != "" {
		return override, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "antigravity-cleaner", "config.json"), nil
}

// LoadConfig reads persistent configuration from disk.
// Missing or unreadable files safely return an empty default Config.
func LoadConfig() Config {
	var cfg Config
	p, err := ConfigPath()
	if err != nil {
		return cfg
	}
	raw, err := os.ReadFile(p)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return cfg
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}
	}
	return cfg
}

// SaveConfig atomically writes the persistent configuration to disk.
func SaveConfig(cfg Config) error {
	p, err := ConfigPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := p + ".agctmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func parseBoolEnv(name string) (val bool, ok bool) {
	raw, exists := os.LookupEnv(name)
	if !exists {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

// IsSmartProxyEnabled reports whether Smart Proxy injection is enabled.
// Precedence: AGC_SMART_PROXY env var > config.json > default (true).
func IsSmartProxyEnabled() bool {
	if v, ok := parseBoolEnv("AGC_SMART_PROXY"); ok {
		return v
	}
	cfg := LoadConfig()
	if cfg.SmartProxyEnabled != nil {
		return *cfg.SmartProxyEnabled
	}
	return true
}

// SetSmartProxyEnabled persists the Smart Proxy preference in config.json.
func SetSmartProxyEnabled(enabled bool) error {
	cfg := LoadConfig()
	cfg.SmartProxyEnabled = &enabled
	return SaveConfig(cfg)
}
