package patcher

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIsMachOBinary(t *testing.T) {
	tests := []struct {
		name     string
		header   []byte
		expected bool
	}{
		{"Short slice", []byte{0xfe, 0xed}, false},
		{"Mach-O 32-bit BE", []byte{0xfe, 0xed, 0xfa, 0xce, 0x00, 0x00}, true},
		{"Mach-O 32-bit LE", []byte{0xce, 0xfa, 0xed, 0xfe, 0x00, 0x00}, true},
		{"Mach-O 64-bit BE", []byte{0xfe, 0xed, 0xfa, 0xcf, 0x00, 0x00}, true},
		{"Mach-O 64-bit LE", []byte{0xcf, 0xfa, 0xed, 0xfe, 0x00, 0x00}, true},
		{"Fat Mach-O BE", []byte{0xca, 0xfe, 0xba, 0xbe, 0x00, 0x00}, true},
		{"Fat Mach-O LE", []byte{0xbe, 0xba, 0xfe, 0xca, 0x00, 0x00}, true},
		{"ELF binary", []byte{0x7f, 0x45, 0x4c, 0x46, 0x00, 0x00}, false},
		{"Windows PE", []byte{0x4d, 0x5a, 0x90, 0x00, 0x00, 0x00}, false},
		{"JavaScript text", []byte("const x = 1;"), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if res := IsMachOBinary(tc.header); res != tc.expected {
				t.Fatalf("expected IsMachOBinary(%v) = %v, got %v", tc.header, tc.expected, res)
			}
		})
	}
}

func TestResignDarwinBinaryNonDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		// On non-Darwin, ResignDarwinBinary should safely return nil immediately
		if err := ResignDarwinBinary("/tmp/non-existent-binary"); err != nil {
			t.Fatalf("expected nil error on non-darwin, got %v", err)
		}
	}
}

func TestAtomicWriteAndBackup(t *testing.T) {
	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "test.bin")

	initial := []byte("initial binary data")
	if err := os.WriteFile(target, initial, 0755); err != nil {
		t.Fatalf("failed to write initial file: %v", err)
	}

	bak, err := BackupFile(target)
	if err != nil {
		t.Fatalf("BackupFile failed: %v", err)
	}
	if bak != target+".agybak" {
		t.Fatalf("unexpected backup path: %s", bak)
	}

	updated := []byte("updated patched binary data")
	if err := AtomicWrite(target, updated); err != nil {
		t.Fatalf("AtomicWrite failed: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(updated) {
		t.Fatalf("AtomicWrite data mismatch")
	}

	if err := RestoreFile(target); err != nil {
		t.Fatalf("RestoreFile failed: %v", err)
	}

	restored, err := os.ReadFile(target)
	if err != nil || string(restored) != string(initial) {
		t.Fatalf("RestoreFile data mismatch")
	}
}

func TestAtomicWriteDarwinMachOPreRenameCodesignSuccess(t *testing.T) {
	origDarwin := isDarwinRuntime
	origSign := signAndVerifyDarwinBinary
	t.Cleanup(func() {
		isDarwinRuntime = origDarwin
		signAndVerifyDarwinBinary = origSign
	})

	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "language_server")
	initial := []byte{0xcf, 0xfa, 0xed, 0xfe, 0x01, 0x02, 0x03, 0x04}
	updated := []byte{0xcf, 0xfa, 0xed, 0xfe, 0xaa, 0xbb, 0xcc, 0xdd}
	if err := os.WriteFile(target, initial, 0755); err != nil {
		t.Fatalf("write initial failed: %v", err)
	}

	var signedPath string
	var targetDuringSign []byte
	isDarwinRuntime = func() bool { return true }
	signAndVerifyDarwinBinary = func(path string) error {
		signedPath = path
		var err error
		targetDuringSign, err = os.ReadFile(target)
		return err
	}

	if err := AtomicWrite(target, updated); err != nil {
		t.Fatalf("AtomicWrite failed: %v", err)
	}

	if signedPath == "" || signedPath == target {
		t.Fatalf("expected codesign to run on staged temp file before rename, got %q", signedPath)
	}
	if !bytes.Equal(targetDuringSign, initial) {
		t.Fatalf("target should still hold initial bytes while codesign runs on staged temp file")
	}

	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, updated) {
		t.Fatalf("expected target to be updated atomically, got %x (err=%v)", got, err)
	}

	entries, _ := os.ReadDir(tmpDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".ag_patch_") {
			t.Fatalf("leftover temp file found: %s", e.Name())
		}
	}
}

func TestAtomicWriteDarwinMachOPreRenameCodesignFailureLeavesTargetUntouched(t *testing.T) {
	origDarwin := isDarwinRuntime
	origSign := signAndVerifyDarwinBinary
	t.Cleanup(func() {
		isDarwinRuntime = origDarwin
		signAndVerifyDarwinBinary = origSign
	})

	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "agy")
	initial := []byte{0xcf, 0xfa, 0xed, 0xfe, 0x11, 0x22, 0x33, 0x44}
	updated := []byte{0xcf, 0xfa, 0xed, 0xfe, 0x99, 0x88, 0x77, 0x66}
	if err := os.WriteFile(target, initial, 0755); err != nil {
		t.Fatalf("write initial failed: %v", err)
	}

	isDarwinRuntime = func() bool { return true }
	signAndVerifyDarwinBinary = func(path string) error {
		return errors.New("codesign --verify --strict failed")
	}

	err := AtomicWrite(target, updated)
	if err == nil {
		t.Fatalf("expected AtomicWrite to fail when codesign fails")
	}

	got, readErr := os.ReadFile(target)
	if readErr != nil || !bytes.Equal(got, initial) {
		t.Fatalf("target should remain untouched on codesign failure, got %x (err=%v)", got, readErr)
	}

	entries, _ := os.ReadDir(tmpDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".ag_patch_") {
			t.Fatalf("temp file was not cleaned up on codesign failure: %s", e.Name())
		}
	}
}

func TestAtomicWriteDarwinNonMachOSkipsCodesign(t *testing.T) {
	origDarwin := isDarwinRuntime
	origSign := signAndVerifyDarwinBinary
	t.Cleanup(func() {
		isDarwinRuntime = origDarwin
		signAndVerifyDarwinBinary = origSign
	})

	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "app_storage.json")
	called := false
	isDarwinRuntime = func() bool { return true }
	signAndVerifyDarwinBinary = func(path string) error {
		called = true
		return errors.New("should not be called for non-Mach-O")
	}

	if err := AtomicWrite(target, []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("AtomicWrite failed for non-Mach-O: %v", err)
	}
	if called {
		t.Fatalf("codesign should not be called for non-Mach-O data")
	}
}

func TestAdvisoryFileLockContentionAndStaleReclaim(t *testing.T) {
	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "language_server")

	lock, err := AcquireFileLock(target)
	if err != nil {
		t.Fatalf("AcquireFileLock failed: %v", err)
	}

	// Second acquisition should time out while lock is held.
	if _, err := acquireFileLockWithTimeout(target, 60*time.Millisecond, 5*time.Minute); err == nil {
		t.Fatalf("expected second lock acquisition to fail while held")
	}

	if err := lock.Release(); err != nil {
		t.Fatalf("Release failed: %v", err)
	}

	// After release, acquisition should succeed.
	lock2, err := acquireFileLockWithTimeout(target, 60*time.Millisecond, 5*time.Minute)
	if err != nil {
		t.Fatalf("expected lock acquisition after release to succeed: %v", err)
	}
	_ = lock2.Release()

	// Stale lockfile should be reclaimed.
	staleLockPath := target + ".aglock"
	if err := os.WriteFile(staleLockPath, []byte("pid=999999\n"), 0600); err != nil {
		t.Fatalf("failed to write stale lock: %v", err)
	}
	oldTime := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(staleLockPath, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes failed: %v", err)
	}

	lock3, err := acquireFileLockWithTimeout(target, 100*time.Millisecond, 1*time.Minute)
	if err != nil {
		t.Fatalf("expected stale lock to be reclaimed: %v", err)
	}
	_ = lock3.Release()
}

func TestVerifyAndQuarantineBackup(t *testing.T) {
	t.Run("preserves legacy .agybak and .pre-multiaccount.bak untouched", func(t *testing.T) {
		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "language_server")
		legacyBak := target + ".agybak"
		preMulti := target + ".pre-multiaccount.bak"

		if err := os.WriteFile(legacyBak, []byte("legacy-backup-bytes"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(preMulti, []byte("pre-multi-bytes"), 0755); err != nil {
			t.Fatal(err)
		}

		report, err := VerifyAndQuarantineBackup(target)
		if err != nil {
			t.Fatalf("VerifyAndQuarantineBackup failed: %v", err)
		}
		if len(report.QuarantinedFiles) != 0 {
			t.Fatalf("expected no quarantined files for valid legacy backups, got %v", report.QuarantinedFiles)
		}
		if got, err := os.ReadFile(legacyBak); err != nil || string(got) != "legacy-backup-bytes" {
			t.Fatalf("legacy .agybak was modified or missing")
		}
		if got, err := os.ReadFile(preMulti); err != nil || string(got) != "pre-multi-bytes" {
			t.Fatalf(".pre-multiaccount.bak was modified or missing")
		}
	})

	t.Run("quarantines empty .agybak and preserves .pre-multiaccount.bak", func(t *testing.T) {
		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "language_server")
		bak := target + ".agybak"
		preMulti := target + ".pre-multiaccount.bak"

		if err := os.WriteFile(bak, []byte{}, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(preMulti, []byte("pre-multi-bytes"), 0755); err != nil {
			t.Fatal(err)
		}

		report, err := VerifyAndQuarantineBackup(target)
		if err != nil {
			t.Fatalf("VerifyAndQuarantineBackup failed: %v", err)
		}
		if len(report.QuarantinedFiles) != 1 {
			t.Fatalf("expected 1 quarantined file, got %v", report.QuarantinedFiles)
		}
		if _, err := os.Stat(bak); !os.IsNotExist(err) {
			t.Fatalf("expected empty .agybak to be quarantined")
		}
		if _, err := os.Stat(report.QuarantinedFiles[0]); err != nil {
			t.Fatalf("expected quarantined file to exist: %v", err)
		}
		if got, err := os.ReadFile(preMulti); err != nil || string(got) != "pre-multi-bytes" {
			t.Fatalf(".pre-multiaccount.bak must remain untouched")
		}
	})

	t.Run("quarantines corrupt manifest JSON while preserving valid .agybak", func(t *testing.T) {
		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "language_server")
		bak := target + ".agybak"
		man := backupManifestPath(bak)

		if err := os.WriteFile(bak, []byte("valid-backup"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(man, []byte("{corrupt-json"), 0644); err != nil {
			t.Fatal(err)
		}

		report, err := VerifyAndQuarantineBackup(target)
		if err != nil {
			t.Fatalf("VerifyAndQuarantineBackup failed: %v", err)
		}
		if len(report.QuarantinedFiles) != 1 {
			t.Fatalf("expected only corrupt manifest to be quarantined, got %v", report.QuarantinedFiles)
		}
		if _, err := os.Stat(bak); err != nil {
			t.Fatalf("expected valid .agybak to remain untouched, got %v", err)
		}
		if _, err := os.Stat(man); !os.IsNotExist(err) {
			t.Fatalf("expected corrupt manifest to be quarantined")
		}
	})

	t.Run("quarantines checksum-mismatched backup and blocks RestoreFile", func(t *testing.T) {
		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "language_server")
		if err := os.WriteFile(target, []byte("original-binary"), 0755); err != nil {
			t.Fatal(err)
		}

		bak, err := BackupFile(target)
		if err != nil {
			t.Fatalf("BackupFile failed: %v", err)
		}
		manPath := backupManifestPath(bak)
		if _, err := os.Stat(manPath); err != nil {
			t.Fatalf("expected manifest to be created: %v", err)
		}

		// Tamper with backup bytes after manifest creation.
		if err := os.WriteFile(bak, []byte("corrupted-bytes"), 0755); err != nil {
			t.Fatal(err)
		}

		if err := RestoreFile(target); err == nil {
			t.Fatalf("expected RestoreFile to fail on corrupted backup")
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != "original-binary" {
			t.Fatalf("target must remain untouched when backup is corrupt")
		}
		if _, err := os.Stat(bak); !os.IsNotExist(err) {
			t.Fatalf("expected corrupt .agybak to be quarantined")
		}
		if _, err := os.Stat(manPath); !os.IsNotExist(err) {
			t.Fatalf("expected mismatched manifest to be quarantined")
		}
	})

	t.Run("quarantines orphaned manifest", func(t *testing.T) {
		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "language_server")
		man := backupManifestPath(target + ".agybak")
		manBytes, _ := json.Marshal(BackupManifest{TargetPath: target, SHA256: "abc", Size: 3})
		if err := os.WriteFile(man, manBytes, 0644); err != nil {
			t.Fatal(err)
		}

		report, err := VerifyAndQuarantineBackup(target)
		if err != nil {
			t.Fatalf("VerifyAndQuarantineBackup failed: %v", err)
		}
		if len(report.QuarantinedFiles) != 1 {
			t.Fatalf("expected orphaned manifest to be quarantined, got %v", report.QuarantinedFiles)
		}
	})
}
