package patcher

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPattern(t *testing.T) {
	sig := "80 78 08 00 74 ?? 48 8b ?? 24 ?? 48 89 ?? 60"
	p, err := ParsePattern(sig)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	sample := []byte("\x80\x78\x08\x00\x74\x3b\x48\x8b\x54\x24\x70\x48\x89\x50\x60")
	idx := p.Find(sample)
	if idx != 0 {
		t.Fatalf("Expected match at 0, got %d", idx)
	}
	t.Log("Pattern match passed!")
}

func TestLanguageServerRealBinary(t *testing.T) {
	lsPath := FindLanguageServer()
	if lsPath == "" {
		t.Skip("language_server not installed locally")
	}

	data, err := os.ReadFile(lsPath)
	if err != nil {
		t.Fatalf("Failed to read language_server: %v", err)
	}

	sigUnpatched := "80 78 08 00 74 ?? 48 8b ?? 24 ?? 48 89 ?? 60"
	sigPatched := "c6 40 08 01 90 90 48 8b ?? 24 ?? 48 89 ?? 60"

	pUnpatched, err := ParsePattern(sigUnpatched)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	pPatched, err := ParsePattern(sigPatched)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	idxU := pUnpatched.Find(data)
	idxP := pPatched.Find(data)

	if idxU != -1 {
		t.Logf("Found official unpatched signature at offset: 0x%x (%d)", idxU, idxU)
	} else if idxP != -1 {
		t.Logf("Found unlocked patched signature at offset: 0x%x (%d)", idxP, idxP)
	} else if analyses, ftErr := AnalyzeFreeTierBinary(data); ftErr == nil && len(analyses) > 0 && (analyses[0].Status == "patched" || analyses[0].Status == "unpatched") {
		t.Logf("Found free-tier gate (%s) at offset: 0x%x", analyses[0].Status, analyses[0].BranchOffset)
	} else {
		t.Fatalf("Neither unpatched nor patched signature found in real binary!")
	}
}

func makeSyntheticLanguageServerBinary(t *testing.T) []byte {
	t.Helper()
	buf := make([]byte, 8192)
	// Place x64 unpatched gate signature inside the binary
	sig := []byte{0x80, 0x78, 0x08, 0x00, 0x74, 0x3b, 0x48, 0x8b, 0x54, 0x24, 0x70, 0x48, 0x89, 0x50, 0x60}
	copy(buf[128:], sig)
	return buf
}

func TestPatchSingleLanguageServer_QuarantinesCorruptBackupAndPreservesPreMultiAccount(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "language_server")
	origData := makeSyntheticLanguageServerBinary(t)
	if err := os.WriteFile(binPath, origData, 0755); err != nil {
		t.Fatalf("failed to write synthetic binary: %v", err)
	}

	// Create a corrupt .agybak + mismatched manifest, plus a valid .pre-multiaccount.bak
	corruptBak := binPath + ".agybak"
	corruptMan := corruptBak + ".manifest.json"
	preMulti := binPath + ".pre-multiaccount.bak"

	if err := os.WriteFile(corruptBak, []byte("corrupt-bak"), 0755); err != nil {
		t.Fatal(err)
	}
	manBytes, _ := json.Marshal(BackupManifest{
		TargetPath: binPath,
		BackupPath: corruptBak,
		SHA256:     strings.Repeat("0", 64),
		Size:       99999,
	})
	if err := os.WriteFile(corruptMan, manBytes, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(preMulti, []byte("keep-me-untouched"), 0755); err != nil {
		t.Fatal(err)
	}

	msg, err := PatchSingleLanguageServer(binPath)
	if err != nil {
		t.Fatalf("PatchSingleLanguageServer failed: %v", err)
	}
	if !strings.Contains(msg, "Successfully patched") {
		t.Fatalf("unexpected patch message: %s", msg)
	}

	// Verify .pre-multiaccount.bak was preserved untouched
	if got, err := os.ReadFile(preMulti); err != nil || string(got) != "keep-me-untouched" {
		t.Fatalf(".pre-multiaccount.bak was modified or removed")
	}

	// Verify fresh .agybak matches original unpatched binary
	freshBak, err := os.ReadFile(corruptBak)
	if err != nil || !bytes.Equal(freshBak, origData) {
		t.Fatalf("expected fresh .agybak to match original binary")
	}

	// Verify corrupt artifacts were quarantined
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	quarantinedCount := 0
	for _, e := range entries {
		if strings.Contains(e.Name(), ".corrupt.") {
			quarantinedCount++
		}
		if strings.HasSuffix(e.Name(), ".aglock") {
			t.Fatalf("leftover lockfile found: %s", e.Name())
		}
	}
	if quarantinedCount != 2 {
		t.Fatalf("expected 2 quarantined files (corrupt backup + manifest), got %d", quarantinedCount)
	}
}

func TestPatchSingleLanguageServer_RespectsAdvisoryLock(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "language_server")
	if err := os.WriteFile(binPath, makeSyntheticLanguageServerBinary(t), 0755); err != nil {
		t.Fatal(err)
	}

	lock, err := AcquireFileLock(binPath)
	if err != nil {
		t.Fatalf("AcquireFileLock failed: %v", err)
	}

	go func() {
		time.Sleep(60 * time.Millisecond)
		_ = lock.Release()
	}()

	start := time.Now()
	msg, err := PatchSingleLanguageServer(binPath)
	if err != nil {
		t.Fatalf("PatchSingleLanguageServer failed after lock release: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 45*time.Millisecond {
		t.Fatalf("expected PatchSingleLanguageServer to wait for advisory lock, finished too fast (%v)", elapsed)
	}
	if !strings.Contains(msg, "Successfully patched") {
		t.Fatalf("unexpected message: %s", msg)
	}
}

func TestPatchSingleLanguageServer_X64Disp32(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "language_server")

	buf := make([]byte, 8192)
	// Antigravity 2.42+ disp32 gate sequence from authclient.(*PersonalAuthValidator).Validate
	sig := []byte{
		0x80, 0x78, 0x08, 0x00, 0x74, 0x47,
		0x48, 0x8b, 0x94, 0x24, 0x88, 0x00, 0x00, 0x00,
		0x48, 0x89, 0x50, 0x60,
	}
	copy(buf[256:], sig)
	if err := os.WriteFile(binPath, buf, 0755); err != nil {
		t.Fatal(err)
	}

	msg, err := PatchSingleLanguageServer(binPath)
	if err != nil {
		t.Fatalf("PatchSingleLanguageServer(disp32) failed: %v", err)
	}
	if !strings.Contains(msg, "disp32") {
		t.Fatalf("expected disp32 gate to be applied, got: %s", msg)
	}
	if strings.Contains(msg, "WARN") {
		t.Fatalf("did not expect warning when disp32 auth gate matched, got: %s", msg)
	}

	if status := CheckLanguageServerStatus(binPath); !strings.Contains(status, "disp32") {
		t.Fatalf("expected CheckLanguageServerStatus to report disp32, got: %s", status)
	}

	// Second run must be idempotent
	msg2, err := PatchSingleLanguageServer(binPath)
	if err != nil {
		t.Fatalf("second PatchSingleLanguageServer(disp32) failed: %v", err)
	}
	if !strings.Contains(msg2, "Already patched") {
		t.Fatalf("expected idempotent Already patched message, got: %s", msg2)
	}
}
