package patcher

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

var (
	isDarwinRuntime           = func() bool { return runtime.GOOS == "darwin" }
	signAndVerifyDarwinBinary = defaultSignAndVerifyDarwinBinary
)

// IsAppManagementError checks if an error was caused by macOS App Management (EPERM / operation not permitted)
func IsAppManagementError(err error) bool {
	if err == nil {
		return false
	}
	if runtime.GOOS != "darwin" {
		return false
	}
	if errors.Is(err, syscall.EPERM) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "operation not permitted")
}

// FormatAppManagementError wraps an error with actionable guidance for macOS App Management consent
func FormatAppManagementError(operation, targetPath string, err error) error {
	if !IsAppManagementError(err) {
		return err
	}
	return fmt.Errorf("%w\n\n"+
		"🍎 [macOS App Management Protection Blocked This Action]\n"+
		"macOS prevented %s at: %s\n"+
		"To resolve this:\n"+
		"  1. Open System Settings → Privacy & Security → App Management\n"+
		"  2. Allow your Terminal (or the application running Antigravity Cleaner)\n"+
		"  (Quick command: open \"x-apple.systempreferences:com.apple.preference.security?Privacy_AppManagement\")",
		err, operation, targetPath)
}

// CheckAppBundleWriteability verifies that the target application or file path is writeable on macOS
func CheckAppBundleWriteability(targetPath string) (string, error) {
	if targetPath == "" {
		return "", fmt.Errorf("target path is empty")
	}

	testDir := targetPath
	if fi, err := os.Stat(targetPath); err == nil && !fi.IsDir() {
		testDir = filepath.Dir(targetPath)
	}

	tmpFile, err := os.CreateTemp(testDir, ".ag_canary_*")
	if err != nil {
		return "", FormatAppManagementError("bundle write test", testDir, err)
	}
	tmpName := tmpFile.Name()
	_ = tmpFile.Close()
	_ = os.Remove(tmpName)

	return "Write permissions verified", nil
}

// AtomicWrite replaces targetPath with data atomically, preserving file permissions.
func AtomicWrite(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	info, err := os.Stat(targetPath)
	var perm os.FileMode = 0755
	if err == nil {
		perm = info.Mode().Perm()
	}

	// Create temp file in same directory to ensure it is on the same filesystem
	tmpFile, err := os.CreateTemp(dir, ".ag_patch_*")
	if err != nil {
		return FormatAppManagementError("creating temporary file for atomic write", dir, err)
	}
	tmpName := tmpFile.Name()
	defer os.Remove(tmpName) // Cleanup on failure

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		return fmt.Errorf("failed to write patched bytes: %w", err)
	}

	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		return fmt.Errorf("failed to sync temp file: %w", err)
	}

	if err := tmpFile.Chmod(perm); err != nil {
		// Non-fatal on some OSes
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// On macOS, Mach-O binaries (agy, language_server) MUST be ad-hoc signed and strictly verified
	// on the staged temp file BEFORE os.Rename so the kernel refreshes the inode and avoids cs_blob SIGKILL crashes.
	// If signing or verification fails, clean up the temp file and leave targetPath untouched.
	if isDarwinRuntime() && IsMachOBinary(data) {
		if err := signAndVerifyDarwinBinary(tmpName); err != nil {
			return fmt.Errorf("macOS codesign pre-rename verification failed (target untouched): %w", err)
		}
	}

	// On Windows, if destination exists and is running, rename target to .old first
	if runtime.GOOS == "windows" {
		bakPath := targetPath + ".old"
		_ = os.Remove(bakPath)
		_ = os.Rename(targetPath, bakPath)
	}

	// Atomic rename replaces the target inode
	if err := os.Rename(tmpName, targetPath); err != nil {
		return FormatAppManagementError("atomically replacing target file", targetPath, err)
	}

	// For non-Mach-O files on macOS (e.g. app.asar, scripts, configs), clear quarantine attribute only.
	if isDarwinRuntime() && !IsMachOBinary(data) {
		_ = exec.Command("xattr", "-dr", "com.apple.quarantine", targetPath).Run()
	}

	return nil
}

// ResignDarwinAppBundle re-signs the enclosing app only if its signature is invalid.
func ResignDarwinAppBundle(filePath string) error {
	if !isDarwinRuntime() {
		return nil
	}
	dir := filepath.Clean(filePath)
	for !strings.HasSuffix(dir, ".app") {
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}

	verify := []string{"--verify", "--deep", "--strict", dir}
	if exec.Command("/usr/bin/codesign", verify...).Run() == nil {
		return nil
	}

	// codesign treats plist backups under Contents as nested code. Sign them first.
	backup := filepath.Join(dir, "Contents", "Info.plist.agybak")
	args := []string{"--force", "--sign", "-", "--preserve-metadata=entitlements"}
	for _, path := range []string{backup, backupManifestPath(backup)} {
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			args = append(args, path)
		}
	}
	if out, err := exec.Command("/usr/bin/codesign", append(args, dir)...).CombinedOutput(); err != nil {
		return fmt.Errorf("sign %s: %w (%s)", dir, err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("/usr/bin/codesign", verify...).CombinedOutput(); err != nil {
		return fmt.Errorf("verify %s: %w (%s)", dir, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// IsMachOBinary checks if the data slice begins with Mach-O magic numbers (32-bit, 64-bit, or Universal fat binary)
func IsMachOBinary(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	magic := binary.BigEndian.Uint32(data[:4])
	return magic == 0xfeedface || magic == 0xcefaedfe || // 32-bit Mach-O
		magic == 0xfeedfacf || magic == 0xcffaedfe || // 64-bit Mach-O
		magic == 0xcafebabe || magic == 0xbebafeca // Fat / Universal binary
}

func defaultSignAndVerifyDarwinBinary(filePath string) error {
	_ = exec.Command("xattr", "-dr", "com.apple.quarantine", filePath).Run()

	signCmd := exec.Command("codesign", "--force", "--sign", "-", filePath)
	if out, err := signCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("codesign --force --sign - failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	verifyCmd := exec.Command("codesign", "--verify", "--strict", filePath)
	if out, err := verifyCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("codesign --verify --strict failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ResignDarwinBinary clears quarantine flags, applies an ad-hoc signature, and strictly verifies it on macOS.
// Never passes --options runtime or --deep to an outer .app bundle.
func ResignDarwinBinary(targetPath string) error {
	if !isDarwinRuntime() {
		return nil
	}
	return signAndVerifyDarwinBinary(targetPath)
}

// FileLock represents an advisory lockfile held on a target path.
type FileLock struct {
	path string
	file *os.File
}

// Release releases and removes the advisory lockfile.
func (l *FileLock) Release() error {
	if l == nil {
		return nil
	}
	var closeErr error
	if l.file != nil {
		closeErr = l.file.Close()
		l.file = nil
	}
	if l.path != "" {
		if rmErr := os.Remove(l.path); rmErr != nil && !os.IsNotExist(rmErr) && closeErr == nil {
			closeErr = rmErr
		}
		l.path = ""
	}
	return closeErr
}

// AcquireFileLock acquires an advisory lockfile (<targetPath>.aglock) for concurrent patch safety.
func AcquireFileLock(targetPath string) (*FileLock, error) {
	return acquireFileLockWithTimeout(targetPath, 3*time.Second, 5*time.Minute)
}

func acquireFileLockWithTimeout(targetPath string, timeout, staleAge time.Duration) (*FileLock, error) {
	if targetPath == "" {
		return nil, fmt.Errorf("target path is empty")
	}
	lockPath := targetPath + ".aglock"
	deadline := time.Now().Add(timeout)

	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "pid=%d\ntime=%s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339Nano))
			return &FileLock{path: lockPath, file: f}, nil
		}

		if !os.IsExist(err) {
			return nil, FormatAppManagementError("acquiring advisory file lock", lockPath, err)
		}

		// Reclaim stale lockfiles left by crashed processes.
		if info, statErr := os.Stat(lockPath); statErr == nil && staleAge > 0 && time.Since(info.ModTime()) > staleAge {
			_ = os.Remove(lockPath)
			continue
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out waiting for advisory lock %s: %w", lockPath, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// WithFileLock executes fn while holding an advisory lock on targetPath.
func WithFileLock(targetPath string, fn func() error) error {
	lock, err := AcquireFileLock(targetPath)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Release() }()
	return fn()
}

// BackupManifest records integrity metadata for an .agybak backup created by BackupFile.
type BackupManifest struct {
	TargetPath string `json:"target_path"`
	BackupPath string `json:"backup_path"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	CreatedAt  string `json:"created_at"`
}

// BackupQuarantineReport describes the result of VerifyAndQuarantineBackup.
type BackupQuarantineReport struct {
	QuarantinedFiles []string
	Reason           string
}

func backupManifestPath(bakPath string) string {
	return bakPath + ".manifest.json"
}

func quarantineFile(path string) (string, error) {
	qPath := fmt.Sprintf("%s.corrupt.%d", path, time.Now().UnixNano())
	if err := os.Rename(path, qPath); err != nil {
		return "", FormatAppManagementError("quarantining corrupt backup artifact", path, err)
	}
	return qPath, nil
}

func computeFileSHA256AndSize(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// VerifyAndQuarantineBackup checks .agybak and its manifest for corruption before patching or restoring.
// Valid existing .agybak (with or without a manifest) and .pre-multiaccount.bak backups are preserved untouched.
// Corrupt backups or corrupt/orphaned manifests are moved to *.corrupt.<timestamp>.
func VerifyAndQuarantineBackup(filePath string) (*BackupQuarantineReport, error) {
	report := &BackupQuarantineReport{}
	bakPath := filePath + ".agybak"
	manifestPath := backupManifestPath(bakPath)

	bakInfo, bakErr := os.Stat(bakPath)
	bakExists := bakErr == nil
	if bakErr != nil && !os.IsNotExist(bakErr) {
		return nil, FormatAppManagementError("checking backup file", bakPath, bakErr)
	}

	_, manErr := os.Stat(manifestPath)
	manExists := manErr == nil
	if manErr != nil && !os.IsNotExist(manErr) {
		return nil, FormatAppManagementError("checking backup manifest", manifestPath, manErr)
	}

	if !bakExists && !manExists {
		return report, nil
	}

	// Orphaned manifest without backup file.
	if !bakExists && manExists {
		if q, err := quarantineFile(manifestPath); err != nil {
			return nil, err
		} else {
			report.QuarantinedFiles = append(report.QuarantinedFiles, q)
			report.Reason = "orphaned backup manifest without .agybak"
		}
		return report, nil
	}

	// Empty or directory .agybak is always corrupt.
	if bakInfo.IsDir() || bakInfo.Size() == 0 {
		if !bakInfo.IsDir() {
			if q, err := quarantineFile(bakPath); err != nil {
				return nil, err
			} else {
				report.QuarantinedFiles = append(report.QuarantinedFiles, q)
			}
		}
		if manExists {
			if q, err := quarantineFile(manifestPath); err != nil {
				return nil, err
			} else {
				report.QuarantinedFiles = append(report.QuarantinedFiles, q)
			}
		}
		report.Reason = "empty or invalid .agybak backup"
		return report, nil
	}

	// Legacy .agybak without manifest: non-empty backup is preserved untouched.
	if !manExists {
		return report, nil
	}

	// Both .agybak and manifest exist: verify manifest JSON and backup SHA-256/size.
	manBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, FormatAppManagementError("reading backup manifest", manifestPath, err)
	}

	var manifest BackupManifest
	if err := json.Unmarshal(manBytes, &manifest); err != nil || manifest.SHA256 == "" || manifest.Size <= 0 {
		// Corrupt manifest: quarantine the manifest, preserve non-empty .agybak untouched.
		if q, qErr := quarantineFile(manifestPath); qErr != nil {
			return nil, qErr
		} else {
			report.QuarantinedFiles = append(report.QuarantinedFiles, q)
			report.Reason = "corrupt backup manifest JSON"
		}
		return report, nil
	}

	actualSHA, actualSize, err := computeFileSHA256AndSize(bakPath)
	if err != nil {
		return nil, FormatAppManagementError("hashing backup file", bakPath, err)
	}

	if actualSize != manifest.Size || !strings.EqualFold(actualSHA, manifest.SHA256) {
		if q, err := quarantineFile(bakPath); err != nil {
			return nil, err
		} else {
			report.QuarantinedFiles = append(report.QuarantinedFiles, q)
		}
		if q, err := quarantineFile(manifestPath); err != nil {
			return nil, err
		} else {
			report.QuarantinedFiles = append(report.QuarantinedFiles, q)
		}
		report.Reason = fmt.Sprintf("backup integrity mismatch (expected size=%d sha256=%s, got size=%d sha256=%s)",
			manifest.Size, manifest.SHA256, actualSize, actualSHA)
		return report, nil
	}

	return report, nil
}

// BackupFile creates an atomic .agybak backup and manifest if a valid backup does not already exist.
// Existing valid .agybak and .pre-multiaccount.bak backups are preserved untouched.
func BackupFile(filePath string) (string, error) {
	if _, err := VerifyAndQuarantineBackup(filePath); err != nil {
		return "", err
	}

	bakPath := filePath + ".agybak"
	if _, err := os.Stat(bakPath); err == nil {
		// Valid backup already exists, keep original untouched
		return bakPath, nil
	}

	src, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("cannot open original file for backup: %w", err)
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return "", err
	}

	dir := filepath.Dir(bakPath)
	tmpBak, err := os.CreateTemp(dir, ".ag_bak_*")
	if err != nil {
		return "", FormatAppManagementError("creating temporary backup file", dir, err)
	}
	tmpBakName := tmpBak.Name()
	defer os.Remove(tmpBakName)

	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmpBak, h), src)
	if err != nil {
		_ = tmpBak.Close()
		return "", fmt.Errorf("failed to copy bytes to backup: %w", err)
	}

	if err := tmpBak.Sync(); err != nil {
		_ = tmpBak.Close()
		return "", fmt.Errorf("failed to flush backup file: %w", err)
	}

	_ = tmpBak.Chmod(info.Mode().Perm())

	if err := tmpBak.Close(); err != nil {
		return "", fmt.Errorf("failed to close backup file: %w", err)
	}

	if err := os.Rename(tmpBakName, bakPath); err != nil {
		return "", FormatAppManagementError("atomically installing backup file", bakPath, err)
	}

	manifest := BackupManifest{
		TargetPath: filePath,
		BackupPath: bakPath,
		SHA256:     hex.EncodeToString(h.Sum(nil)),
		Size:       written,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	manBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err == nil {
		manPath := backupManifestPath(bakPath)
		if tmpMan, mErr := os.CreateTemp(dir, ".ag_man_*"); mErr == nil {
			tmpManName := tmpMan.Name()
			if _, wErr := tmpMan.Write(manBytes); wErr == nil {
				_ = tmpMan.Sync()
				_ = tmpMan.Close()
				if rErr := os.Rename(tmpManName, manPath); rErr != nil {
					_ = os.Remove(tmpManName)
				}
			} else {
				_ = tmpMan.Close()
				_ = os.Remove(tmpManName)
			}
		}
	}

	return bakPath, nil
}

// RestoreFile verifies and restores filePath from filePath.agybak.
func RestoreFile(filePath string) error {
	report, err := VerifyAndQuarantineBackup(filePath)
	if err != nil {
		return err
	}
	if len(report.QuarantinedFiles) > 0 {
		return fmt.Errorf("backup at %s.agybak was corrupt and quarantined (%s)", filePath, report.Reason)
	}

	bakPath := filePath + ".agybak"
	if _, err := os.Stat(bakPath); err != nil {
		return fmt.Errorf("no backup found at %s", bakPath)
	}

	bakData, err := os.ReadFile(bakPath)
	if err != nil {
		return FormatAppManagementError("reading backup file", bakPath, err)
	}

	return AtomicWrite(filePath, bakData)
}
