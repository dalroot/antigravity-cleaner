package finder

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// TargetCategory defines the classification of Antigravity component
type TargetCategory string

const (
	CategoryIDE            TargetCategory = "IDE Application"
	CategoryLanguageServer TargetCategory = "Language Server Core"
	CategoryCLI            TargetCategory = "CLI (agy)"
	CategoryProductMeta    TargetCategory = "Product Metadata"
	CategoryHub            TargetCategory = "Standalone Hub"
	CategoryExtension      TargetCategory = "VS Code Extension"
)

// FoundTarget represents a dynamically discovered Antigravity component
type FoundTarget struct {
	Category TargetCategory `json:"category"`
	Path     string         `json:"path"`
	Method   string         `json:"method"`
	Size     int64          `json:"size"`
	IsActive bool           `json:"is_active"`
	Extra    string         `json:"extra,omitempty"`
}

// LogFunc defines the standard formatting logging signature
type LogFunc func(format string, args ...interface{})

// Engine defines the dynamic discovery contract
type Engine interface {
	DiscoverAll() []FoundTarget
	DiscoverWithLog(logger LogFunc) []FoundTarget
}

// NewDynamicFinder creates an OS-specific dynamic finder engine
func NewDynamicFinder() Engine {
	switch runtime.GOOS {
	case "linux":
		return &LinuxFinder{}
	case "darwin":
		return &DarwinFinder{}
	case "windows":
		return &WindowsFinder{}
	default:
		return &FallbackFinder{}
	}
}

// ResolveRegularFile verifies a file exists, is regular, evaluates symlinks, and returns cleaned real path
func ResolveRegularFile(path string) (string, int64, bool) {
	if path == "" {
		return "", 0, false
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		realPath = path
	}
	realPath = filepath.Clean(realPath)

	fi, err := os.Stat(realPath)
	if err != nil || fi.IsDir() {
		return "", 0, false
	}
	return realPath, fi.Size(), true
}

// ResolveDirectory verifies a directory exists and evaluates symlinks
func ResolveDirectory(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		realPath = path
	}
	realPath = filepath.Clean(realPath)

	fi, err := os.Stat(realPath)
	if err != nil || !fi.IsDir() {
		return "", false
	}
	return realPath, true
}

// DeduplicateTargets filters out duplicate paths and sorts stably
func DeduplicateTargets(targets []FoundTarget) []FoundTarget {
	seen := make(map[string]bool)
	var unique []FoundTarget

	for _, t := range targets {
		key := fmt.Sprintf("%s:%s", t.Category, strings.ToLower(t.Path))
		if !seen[key] {
			seen[key] = true
			unique = append(unique, t)
		}
	}

	// Sort active processes first, then by Category, then by Path
	sort.SliceStable(unique, func(i, j int) bool {
		if unique[i].IsActive != unique[j].IsActive {
			return unique[i].IsActive
		}
		if unique[i].Category != unique[j].Category {
			return unique[i].Category < unique[j].Category
		}
		return unique[i].Path < unique[j].Path
	})

	return unique
}

// FilterByCategory returns only targets matching the specified category
func FilterByCategory(targets []FoundTarget, cat TargetCategory) []FoundTarget {
	var filtered []FoundTarget
	for _, t := range targets {
		if t.Category == cat {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

// ExtractPaths returns string slice of target paths
func ExtractPaths(targets []FoundTarget) []string {
	paths := make([]string, 0, len(targets))
	for _, t := range targets {
		paths = append(paths, t.Path)
	}
	return paths
}
