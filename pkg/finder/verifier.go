package finder

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Known magic byte signatures for executable formats
var (
	elfMagic = []byte{0x7f, 'E', 'L', 'F'}
	peMagic  = []byte{'M', 'Z'}
	// Mach-O magics (32-bit, 64-bit, big-endian, little-endian, and universal FAT)
	machOMagics = [][]byte{
		{0xfe, 0xed, 0xfa, 0xce}, // Mach-O 32-bit (BE)
		{0xce, 0xfa, 0xed, 0xfe}, // Mach-O 32-bit (LE)
		{0xfe, 0xed, 0xfa, 0xcf}, // Mach-O 64-bit (BE)
		{0xcf, 0xfa, 0xed, 0xfe}, // Mach-O 64-bit (LE)
		{0xca, 0xfe, 0xba, 0xbe}, // Mach-O Universal FAT
		{0xbe, 0xba, 0xfe, 0xca}, // Mach-O Universal FAT (LE)
	}
)

// IsExcludedFile checks if a path is a backup, temporary, or cache artifact
func IsExcludedFile(path string) bool {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".agybak") ||
		strings.HasSuffix(lower, ".bak") ||
		strings.HasSuffix(lower, ".tmp") ||
		strings.HasSuffix(lower, ".swp") ||
		strings.HasSuffix(lower, "~") {
		return true
	}

	base := strings.ToLower(filepath.Base(path))
	if strings.Contains(base, "antigravity-cleaner") || strings.Contains(base, "dynamic-finder") {
		return true
	}

	return false
}

// ValidateNativeBinary verifies that a file is a valid native executable (ELF, PE, or Mach-O)
// matching the current or supported architectures, and NOT a shell script or text file.
func ValidateNativeBinary(path string) bool {
	if IsExcludedFile(path) {
		return false
	}

	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	header := make([]byte, 4)
	n, err := io.ReadFull(f, header)
	if err != nil && err != io.ErrUnexpectedEOF {
		return false
	}
	if n < 2 {
		return false
	}

	switch runtime.GOOS {
	case "linux":
		return n >= 4 && bytes.Equal(header, elfMagic)
	case "windows":
		return bytes.Equal(header[:2], peMagic)
	case "darwin":
		if n < 4 {
			return false
		}
		for _, m := range machOMagics {
			if bytes.Equal(header, m) {
				return true
			}
		}
		return false
	default:
		// On generic OS, check ELF, PE, or Mach-O
		if n >= 4 && bytes.Equal(header, elfMagic) {
			return true
		}
		if bytes.Equal(header[:2], peMagic) {
			return true
		}
		for _, m := range machOMagics {
			if bytes.Equal(header, m) {
				return true
			}
		}
		return false
	}
}

// IsScript checks if a file begins with shebang (#!) or has a script extension
func IsScript(path string) bool {
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".sh") || strings.HasSuffix(lower, ".bash") ||
		strings.HasSuffix(lower, ".bat") || strings.HasSuffix(lower, ".cmd") ||
		strings.HasSuffix(lower, ".ps1") {
		return true
	}

	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	header := make([]byte, 2)
	n, _ := f.Read(header)
	return n == 2 && string(header) == "#!"
}

// ValidateBinary checks if a file is a valid binary executable for the OS
func ValidateBinary(path string) bool {
	return ValidateNativeBinary(path)
}

// ValidateProductJSON validates that a JSON file is a legitimate product.json metadata
func ValidateProductJSON(path string) bool {
	if IsExcludedFile(path) {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	var meta map[string]interface{}
	if err := json.Unmarshal(data, &meta); err != nil {
		return false
	}

	// VS Code / Antigravity product.json contains at least nameShort, nameLong, applicationName, or win32AppId
	_, hasName := meta["nameShort"]
	_, hasLong := meta["nameLong"]
	_, hasApp := meta["applicationName"]
	_, hasWinApp := meta["win32AppId"]
	return hasName || hasLong || hasApp || hasWinApp
}
