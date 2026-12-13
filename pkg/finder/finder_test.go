package finder

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDynamicFinderPerformanceAndCoverage(t *testing.T) {
	start := time.Now()
	engine := NewDynamicFinder()
	targets := engine.DiscoverAll()
	elapsed := time.Since(start)

	t.Logf("Discovery took %v, found %d targets", elapsed, len(targets))

	if elapsed > 1*time.Second {
		t.Errorf("Discovery took too long: %v (expected < 1s)", elapsed)
	}

	if len(targets) == 0 {
		t.Log("Note: No targets found on this environment (might be clean container)")
		return
	}

	// Verify all returned targets are valid regular files
	for _, target := range targets {
		if target.Path == "" {
			t.Errorf("Target path is empty: %+v", target)
		}
		fi, err := os.Stat(target.Path)
		if err != nil {
			t.Errorf("Target path does not exist on disk: %s", target.Path)
		} else if fi.IsDir() && target.Category != CategoryIDE && target.Category != CategoryHub && target.Category != CategoryExtension {
			// On macOS, .app is a directory, and Extensions are directories
			t.Errorf("Target is a directory but category is %s: %s", target.Category, target.Path)
		}
	}
}

func TestDeduplicateTargets(t *testing.T) {
	targets := []FoundTarget{
		{Category: CategoryIDE, Path: "/opt/antigravity/antigravity", IsActive: false},
		{Category: CategoryIDE, Path: "/opt/antigravity/antigravity", IsActive: true},
		{Category: CategoryLanguageServer, Path: "/opt/antigravity/resources/bin/language_server"},
	}

	deduped := DeduplicateTargets(targets)
	if len(deduped) != 2 {
		t.Fatalf("Expected 2 unique targets, got %d", len(deduped))
	}
}

func TestFilterByCategory(t *testing.T) {
	targets := []FoundTarget{
		{Category: CategoryIDE, Path: "/opt/antigravity/antigravity"},
		{Category: CategoryLanguageServer, Path: "/opt/antigravity/resources/bin/language_server"},
		{Category: CategoryCLI, Path: "/usr/local/bin/agy"},
	}

	ides := FilterByCategory(targets, CategoryIDE)
	if len(ides) != 1 || ides[0].Path != "/opt/antigravity/antigravity" {
		t.Errorf("Unexpected IDE filter results: %+v", ides)
	}

	ls := FilterByCategory(targets, CategoryLanguageServer)
	if len(ls) != 1 || ls[0].Path != "/opt/antigravity/resources/bin/language_server" {
		t.Errorf("Unexpected LS filter results: %+v", ls)
	}
}

func TestCleanXDGExecLine(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{`antigravity %U`, `antigravity`},
		{`"~/.local/bin/antigravity-smart-launcher.sh" %F`, `~/.local/bin/antigravity-smart-launcher.sh`},
		{`/opt/antigravity/antigravity --no-sandbox`, `/opt/antigravity/antigravity`},
		{`env GDK_BACKEND=x11 /usr/bin/antigravity %u`, `/usr/bin/antigravity`},
	}

	for _, tc := range tests {
		got := cleanXDGExecLine(tc.input)
		if got != tc.expected {
			t.Errorf("cleanXDGExecLine(%q) = %q; expected %q", tc.input, got, tc.expected)
		}
	}
}

func TestVerifierFileExclusion(t *testing.T) {
	if !IsExcludedFile("/path/to/binary.agybak") {
		t.Error("Expected .agybak to be excluded")
	}
	if !IsExcludedFile("/home/user/.local/bin/antigravity-cleaner") {
		t.Error("Expected antigravity-cleaner to be excluded")
	}
	if IsExcludedFile("/opt/antigravity/antigravity") {
		t.Error("Did not expect legitimate binary to be excluded")
	}
}

func TestXDGDataDirsSpecification(t *testing.T) {
	dirs := XDGDataDirs()
	if len(dirs) == 0 {
		t.Fatal("Expected non-empty XDG data directories")
	}

	// Verify directories are cleaned
	for _, d := range dirs {
		if filepath.Clean(d) != d {
			t.Errorf("Directory is not clean: %s", d)
		}
	}
}
