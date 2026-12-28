package proxy

import (
	"encoding/json"
	"errors"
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
		if strings.EqualFold(strings.TrimSpace(customProxy), "none") ||
			strings.EqualFold(strings.TrimSpace(customProxy), "skip") ||
			strings.EqualFold(strings.TrimSpace(customProxy), "direct") ||
			strings.EqualFold(strings.TrimSpace(customProxy), "off") {
			return "", "", ErrProxyDisabled
		}
		ep := BuildCustomEndpoint(customProxy)
		if ep.HasHttp {
			httpProxy = "http://" + ep.Address
		} else {
			httpProxy = SafeNetHttpProxyURL(ep.URL)
		}
		if ep.HasSocks {
			allProxy = ep.URL
			if !strings.HasPrefix(allProxy, "socks5h://") && strings.HasPrefix(allProxy, "socks5://") {
				allProxy = strings.Replace(allProxy, "socks5://", "socks5h://", 1)
			}
		} else {
			allProxy = httpProxy
		}
		return httpProxy, allProxy, nil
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
		if errors.Is(err, ErrProxyDisabled) || os.Getenv("AGC_AUTO_FALLBACK") == "1" {
			cmd := exec.Command(agyPath, args...)
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			return cmd.Run()
		}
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
		if errors.Is(err, ErrProxyDisabled) {
			return nil, nil
		}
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
		mode := os.FileMode(0600)
		if info, statErr := os.Stat(ed.File); statErr == nil {
			mode = info.Mode().Perm()
		}
		tmp := ed.File + ".agctmp"
		if err := os.WriteFile(tmp, append(out, '\n'), mode); err != nil {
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

const (
	agyShellBlockStart = "# >>> antigravity-cleaner agy proxy >>>"
	agyShellBlockEnd   = "# <<< antigravity-cleaner agy proxy <<<"
)

const unixAgyShellBlock = agyShellBlockStart + `
agy() {
  if command -v agc >/dev/null 2>&1; then
    AGC_AUTO_FALLBACK=1 agc cli "$@"
  else
    command agy "$@"
  fi
}
` + agyShellBlockEnd

const windowsAgyShellBlock = agyShellBlockStart + `
function agy {
    if (Get-Command agc -ErrorAction SilentlyContinue) {
        $env:AGC_AUTO_FALLBACK = "1"
        try { agc cli @args } finally { Remove-Item Env:AGC_AUTO_FALLBACK -ErrorAction SilentlyContinue }
    } else {
        $exe = (Get-Command agy -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
        if ($exe) { & $exe @args }
    }
}
` + agyShellBlockEnd

func agyShellProfileTargets() ([]struct {
	Name  string
	Path  string
	Block string
}, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	type target struct {
		Name  string
		Path  string
		Block string
	}
	var targets []struct {
		Name  string
		Path  string
		Block string
	}

	if runtime.GOOS == "windows" {
		docs := filepath.Join(home, "Documents")
		targets = append(targets,
			target{"PowerShell 5", filepath.Join(docs, "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1"), windowsAgyShellBlock},
			target{"PowerShell 7", filepath.Join(docs, "PowerShell", "Microsoft.PowerShell_profile.ps1"), windowsAgyShellBlock},
		)
		return targets, nil
	}

	bashrc := filepath.Join(home, ".bashrc")
	zshrc := filepath.Join(home, ".zshrc")
	_, hasBash := os.Stat(bashrc)
	_, hasZsh := os.Stat(zshrc)
	if hasBash == nil || hasZsh != nil {
		targets = append(targets, target{".bashrc", bashrc, unixAgyShellBlock})
	}
	if hasZsh == nil {
		targets = append(targets, target{".zshrc", zshrc, unixAgyShellBlock})
	}
	return targets, nil
}

func upsertMarkedBlock(content, startMarker, endMarker, block string) (string, bool) {
	if s := strings.Index(content, startMarker); s != -1 {
		if e := strings.Index(content[s:], endMarker); e != -1 {
			endIdx := s + e + len(endMarker)
			existing := content[s:endIdx]
			if existing == block {
				return content, false
			}
			updated := content[:s] + block + content[endIdx:]
			return updated, true
		}
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if content != "" && !strings.HasSuffix(content, "\n\n") {
		content += "\n"
	}
	return content + block + "\n", true
}

func removeMarkedBlock(content, startMarker, endMarker string) (string, bool) {
	s := strings.Index(content, startMarker)
	if s == -1 {
		return content, false
	}
	e := strings.Index(content[s:], endMarker)
	if e == -1 {
		return content, false
	}
	endIdx := s + e + len(endMarker)
	if endIdx < len(content) && content[endIdx] == '\r' {
		endIdx++
	}
	if endIdx < len(content) && content[endIdx] == '\n' {
		endIdx++
	}
	updated := strings.TrimRight(content[:s], "\r\n")
	rest := strings.TrimLeft(content[endIdx:], "\r\n")
	if updated != "" && rest != "" {
		return updated + "\n\n" + rest, true
	}
	if updated != "" {
		return updated + "\n", true
	}
	return rest, true
}

// ConfigureAgyShellProxy installs an idempotent shell wrapper so running `agy` directly
// automatically routes through `agc cli` when a local proxy is active.
func ConfigureAgyShellProxy() ([]string, error) {
	targets, err := agyShellProfileTargets()
	if err != nil {
		return nil, err
	}

	var configured []string
	for _, t := range targets {
		raw, err := os.ReadFile(t.Path)
		if err != nil && !os.IsNotExist(err) {
			continue
		}
		updated, changed := upsertMarkedBlock(string(raw), agyShellBlockStart, agyShellBlockEnd, t.Block)
		if !changed {
			configured = append(configured, t.Name+" (already set)")
			continue
		}
		if err := os.MkdirAll(filepath.Dir(t.Path), 0755); err != nil {
			continue
		}
		if err := os.WriteFile(t.Path, []byte(updated), 0644); err != nil {
			continue
		}
		configured = append(configured, t.Name)
	}
	return configured, nil
}

// RemoveAgyShellProxy removes the shell wrapper installed by ConfigureAgyShellProxy.
func RemoveAgyShellProxy() ([]string, error) {
	targets, err := agyShellProfileTargets()
	if err != nil {
		return nil, err
	}

	var removed []string
	for _, t := range targets {
		raw, err := os.ReadFile(t.Path)
		if err != nil {
			continue
		}
		updated, changed := removeMarkedBlock(string(raw), agyShellBlockStart, agyShellBlockEnd)
		if !changed {
			continue
		}
		if err := os.WriteFile(t.Path, []byte(updated), 0644); err != nil {
			continue
		}
		removed = append(removed, t.Name)
	}
	return removed, nil
}
