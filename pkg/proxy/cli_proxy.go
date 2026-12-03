package proxy

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	jsoncLineCommentRe   = regexp.MustCompile(`(?m)^\s*//.*$`)
	jsoncTrailingCommaRe = regexp.MustCompile(`,(\s*[}\]])`)
)

// ResolveProxyEnvURLs returns HTTP/HTTPS proxy and ALL_PROXY URLs from customProxy or active proxy detection.
func ResolveProxyEnvURLs(customProxy string) (httpProxy string, allProxy string, err error) {
	if customProxy != "" {
		clean := strings.TrimSpace(customProxy)
		if !strings.Contains(clean, "://") {
			clean = "http://" + clean
		}
		return SafeNetHttpProxyURL(clean), clean, nil
	}

	ep, err := GetBestProxy()
	if err != nil {
		return "", "", err
	}

	if ep.HasHttp {
		httpProxy = "http://" + ep.Address
	} else {
		httpProxy = "socks5://" + ep.Address
	}

	if ep.HasSocks {
		allProxy = "socks5h://" + ep.Address
	} else {
		allProxy = httpProxy
	}
	return httpProxy, allProxy, nil
}

// LaunchAgyWithProxy executes the agy CLI binary with detected or custom proxy environment variables injected.
func LaunchAgyWithProxy(agyPath string, args []string, customProxy string) error {
	if agyPath == "" {
		return fmt.Errorf("agy CLI binary not found")
	}

	httpProxy, allProxy, err := ResolveProxyEnvURLs(customProxy)
	if err != nil {
		return fmt.Errorf("no active local proxy found: %w", err)
	}

	cmd := exec.Command(agyPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	env := os.Environ()
	env = setEnvVar(env, "HTTP_PROXY", httpProxy)
	env = setEnvVar(env, "HTTPS_PROXY", httpProxy)
	env = setEnvVar(env, "ALL_PROXY", allProxy)
	env = setEnvVar(env, "http_proxy", httpProxy)
	env = setEnvVar(env, "https_proxy", httpProxy)
	env = setEnvVar(env, "all_proxy", allProxy)
	cmd.Env = env

	return cmd.Run()
}

func setEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, prefix+val)
}

func editorSettingsPaths() []struct {
	Name string
	Root string
	File string
} {
	var baseDir string
	if runtime.GOOS == "windows" {
		baseDir = os.Getenv("APPDATA")
	} else if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		baseDir = filepath.Join(home, "Library", "Application Support")
	} else {
		baseDir = os.Getenv("XDG_CONFIG_HOME")
		if baseDir == "" {
			home, _ := os.UserHomeDir()
			baseDir = filepath.Join(home, ".config")
		}
	}
	if baseDir == "" {
		return nil
	}

	editors := []string{"Code", "Code - Insiders", "VSCodium", "Cursor", "Windsurf"}
	var paths []struct {
		Name string
		Root string
		File string
	}
	for _, ed := range editors {
		root := filepath.Join(baseDir, ed)
		paths = append(paths, struct {
			Name string
			Root string
			File string
		}{
			Name: ed,
			Root: root,
			File: filepath.Join(root, "User", "settings.json"),
		})
	}
	return paths
}

// ConfigureEditorProxies safely updates http.proxy and http.proxySupport in installed VS Code/Cursor/Windsurf settings.json files.
func ConfigureEditorProxies(customProxy string) ([]string, error) {
	httpProxy, _, err := ResolveProxyEnvURLs(customProxy)
	if err != nil {
		return nil, err
	}

	var updated []string
	for _, ed := range editorSettingsPaths() {
		fi, err := os.Stat(ed.Root)
		if err != nil || !fi.IsDir() {
			continue
		}

		settings := make(map[string]any)
		if raw, err := os.ReadFile(ed.File); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
			cleaned := jsoncLineCommentRe.ReplaceAllString(string(raw), "")
			cleaned = jsoncTrailingCommaRe.ReplaceAllString(cleaned, "$1")
			if err := json.Unmarshal([]byte(cleaned), &settings); err != nil {
				continue
			}
		}

		if curProxy, ok := settings["http.proxy"].(string); ok && curProxy == httpProxy {
			if curSup, ok2 := settings["http.proxySupport"].(string); ok2 && curSup == "override" {
				updated = append(updated, ed.Name+" (already set)")
				continue
			}
		}

		settings["http.proxy"] = httpProxy
		settings["http.proxySupport"] = "override"

		if err := os.MkdirAll(filepath.Dir(ed.File), 0755); err != nil {
			continue
		}
		out, err := json.MarshalIndent(settings, "", "    ")
		if err != nil {
			continue
		}
		tmp := ed.File + ".agctmp"
		if err := os.WriteFile(tmp, append(out, '\n'), 0644); err != nil {
			_ = os.Remove(tmp)
			continue
		}
		if err := os.Rename(tmp, ed.File); err != nil {
			_ = os.Remove(tmp)
			continue
		}
		updated = append(updated, ed.Name)
	}

	return updated, nil
}
