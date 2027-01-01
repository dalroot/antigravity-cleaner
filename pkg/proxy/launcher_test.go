package proxy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEnsureDefaultIcon(t *testing.T) {
	tmpDir := t.TempDir()
	targetIcon := filepath.Join(tmpDir, "icons", "antigravity.png")

	result := EnsureDefaultIcon(targetIcon)
	if result != targetIcon {
		t.Fatalf("expected result %s, got %s", targetIcon, result)
	}

	fi, err := os.Stat(targetIcon)
	if err != nil {
		t.Fatalf("failed to stat written icon: %v", err)
	}
	if fi.Size() < 1000 {
		t.Fatalf("icon size suspiciously small: %d bytes", fi.Size())
	}
}

func TestFindAllAntigravityExecutables(t *testing.T) {
	// Ensure the function executes safely and returns slice without panicking
	targets := FindAllAntigravityExecutables()
	t.Logf("Discovered targets: %d", len(targets))
	for _, target := range targets {
		t.Logf(" - Target: %s, ExePath: %s, IsIDE: %v", target.Name, target.ExePath, target.IsIDE)
	}

	// Test FindTargetExecutable and FindAntigravityExecutable
	defaultExe := FindAntigravityExecutable()
	ideExe := FindTargetExecutable("ide")
	appExe := FindTargetExecutable("app")

	t.Logf("Default Exe: %s", defaultExe)
	t.Logf("IDE Exe: %s", ideExe)
	t.Logf("App Exe: %s", appExe)

	if len(targets) > 0 {
		if defaultExe == "" {
			t.Fatalf("expected non-empty default executable when targets exist")
		}
	}
}

func TestBuildAntigravityLaunchArgs_Defaults(t *testing.T) {
	args := BuildAntigravityLaunchArgs("socks5h://127.0.0.1:10808", nil)

	if len(args) < 2 {
		t.Fatalf("expected at least 2 args, got %v", args)
	}
	if args[0] != "--proxy-server=socks5://127.0.0.1:10808" {
		t.Fatalf("expected normalized socks5 proxy arg, got %q", args[0])
	}
	if args[1] != "--proxy-bypass-list=localhost;127.0.0.1;::1" {
		t.Fatalf("expected proxy bypass list arg, got %q", args[1])
	}

	for _, expected := range AntigravityBypassAndStabilityFlags() {
		if !slices.Contains(args, expected) {
			t.Errorf("expected flag %q in launch args %v", expected, args)
		}
	}
}

func TestBuildAntigravityLaunchArgs_ExtraArgsOverride(t *testing.T) {
	extra := []string{"--disable_unleash=false", "--disable-quic", "--new-window"}
	args := BuildAntigravityLaunchArgs("http://127.0.0.1:7890", extra)

	if slices.Contains(args, "--disable_unleash=true") {
		t.Fatalf("expected extraArgs to override --disable_unleash=true, got %v", args)
	}
	if !slices.Contains(args, "--disable_unleash=false") {
		t.Fatalf("expected --disable_unleash=false in %v", args)
	}

	quicCount := 0
	for _, a := range args {
		if a == "--disable-quic" {
			quicCount++
		}
	}
	if quicCount != 1 {
		t.Fatalf("expected --disable-quic exactly once, got %d in %v", quicCount, args)
	}
	if args[len(args)-1] != "--new-window" {
		t.Fatalf("expected trailing --new-window, got %v", args)
	}
}

func TestBuildProxyEnv_AgyProxyURLAndLeakStripping(t *testing.T) {
	t.Setenv("JETSKI_OAUTH_TOKEN", "secret-token")
	t.Setenv("GEMINI_API_KEY", "secret-key")

	env := BuildProxyEnv("socks5://127.0.0.1:59999")
	var foundAgyProxy bool
	for _, e := range env {
		if strings.HasPrefix(e, "AGY_PROXY_URL=") {
			foundAgyProxy = true
			if !strings.Contains(e, "127.0.0.1:59999") {
				t.Errorf("unexpected AGY_PROXY_URL: %s", e)
			}
		}
		if strings.HasPrefix(e, "JETSKI_OAUTH_TOKEN=") || strings.HasPrefix(e, "GEMINI_API_KEY=") {
			t.Errorf("sensitive variable was not stripped: %s", e)
		}
	}
	if !foundAgyProxy {
		t.Errorf("expected AGY_PROXY_URL to be set in BuildProxyEnv")
	}
}

func TestPsQuoteList(t *testing.T) {
	got := psQuoteList([]string{"--disable_unleash=true", "--a='b'"})
	want := "'--disable_unleash=true', '--a=''b'''"
	if got != want {
		t.Fatalf("psQuoteList = %q, want %q", got, want)
	}
}

func TestBuildDirectLaunchArgs(t *testing.T) {
	args := BuildDirectLaunchArgs([]string{"--disable_unleash=false", "--new-window"})
	if len(args) == 0 || args[0] != "--no-proxy-server" {
		t.Fatalf("expected --no-proxy-server first, got %v", args)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "--proxy-server=") {
			t.Fatalf("unexpected --proxy-server flag in direct launch args: %v", args)
		}
	}
	if slices.Contains(args, "--disable_unleash=true") {
		t.Fatalf("expected extraArgs to override --disable_unleash=true, got %v", args)
	}
	if !slices.Contains(args, "--disable_unleash=false") || !slices.Contains(args, "--new-window") {
		t.Fatalf("expected overrides and extra args preserved in %v", args)
	}
}

func TestBuildDirectEnv(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:10808")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:10808")
	t.Setenv("ALL_PROXY", "socks5h://127.0.0.1:10808")
	t.Setenv("GRPC_PROXY", "http://127.0.0.1:10808")
	t.Setenv("AGY_PROXY_URL", "http://127.0.0.1:10808")
	t.Setenv("NO_PROXY", "localhost")
	t.Setenv("JETSKI_OAUTH_TOKEN", "secret-token")

	env := BuildDirectEnv()
	var hasUpperNoProxy, hasLowerNoProxy bool
	for _, e := range env {
		if e == "NO_PROXY=*" {
			hasUpperNoProxy = true
		} else if e == "no_proxy=*" {
			hasLowerNoProxy = true
		} else if strings.HasPrefix(e, "HTTP_PROXY=") ||
			strings.HasPrefix(e, "HTTPS_PROXY=") ||
			strings.HasPrefix(e, "ALL_PROXY=") ||
			strings.HasPrefix(e, "GRPC_PROXY=") ||
			strings.HasPrefix(e, "AGY_PROXY_URL=") ||
			strings.HasPrefix(e, "JETSKI_OAUTH_TOKEN=") {
			t.Errorf("expected variable to be stripped in direct mode: %s", e)
		}
	}
	if !hasUpperNoProxy || !hasLowerNoProxy {
		t.Fatalf("expected NO_PROXY=* and no_proxy=* in BuildDirectEnv (upper=%v lower=%v)", hasUpperNoProxy, hasLowerNoProxy)
	}
}

func TestRenderDirectLaunchers(t *testing.T) {
	win := renderWindowsDirectLauncherPS1(`C:\Antigravity\Antigravity.exe`)
	for _, want := range []string{"--no-proxy-server", "$env:NO_PROXY = '*'", "$env:no_proxy = '*'", "Remove-Item"} {
		if !strings.Contains(win, want) {
			t.Errorf("Windows direct launcher missing %q", want)
		}
	}
	if strings.Contains(win, "10808") || strings.Contains(win, "--proxy-server=") {
		t.Errorf("Windows direct launcher should not contain proxy scanning or --proxy-server")
	}

	lin := renderUnixDirectLauncher("/opt/antigravity/antigravity")
	for _, want := range []string{"--no-proxy-server", `export NO_PROXY="*"`, `export no_proxy="*"`} {
		if !strings.Contains(lin, want) {
			t.Errorf("Linux direct launcher missing %q", want)
		}
	}
	if strings.Contains(lin, "10808") || strings.Contains(lin, "--proxy-server=") {
		t.Errorf("Linux direct launcher should not contain proxy scanning or --proxy-server")
	}

	mac := renderDarwinDirectLauncher("/Applications/Antigravity.app/Contents/MacOS/Antigravity")
	for _, want := range []string{"--no-proxy-server", `export NO_PROXY="*"`, `export no_proxy="*"`} {
		if !strings.Contains(mac, want) {
			t.Errorf("macOS direct launcher missing %q", want)
		}
	}
}
