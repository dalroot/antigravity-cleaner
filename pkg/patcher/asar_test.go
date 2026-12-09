package patcher

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAsarZeroLogByteLengths(t *testing.T) {
	if len(asarConsoleTarget) != len(asarConsolePatched) {
		t.Fatalf("length mismatch: console target is %d bytes, patched is %d bytes",
			len(asarConsoleTarget), len(asarConsolePatched))
	}

	if len(asarWriteFnTarget) != len(asarWriteFnPatched) {
		t.Fatalf("length mismatch: writeFn target is %d bytes, patched is %d bytes",
			len(asarWriteFnTarget), len(asarWriteFnPatched))
	}

	for i, v := range updaterVariants {
		if len(v.target) != len(v.patched) {
			t.Fatalf("length mismatch for updater variant %d: target is %d bytes, patched is %d bytes",
				i, len(v.target), len(v.patched))
		}
	}
}

func TestPatchAsarAntiUpdate(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")
	fakeYml := filepath.Join(tmpDir, "app-update.yml")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata\n"),
		asarUpdaterTarget,
		[]byte("\nend_of_file"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}
	if err := os.WriteFile(fakeYml, []byte("provider: generic\nurl: https://antigravity-hub-auto-updater.run.app/\n"), 0644); err != nil {
		t.Fatalf("failed to write fake yml: %v", err)
	}

	res, err := PatchAsarAntiUpdate(fakeAsar)
	if err != nil {
		t.Fatalf("PatchAsarAntiUpdate failed: %v", err)
	}
	if res == "" {
		t.Fatalf("expected non-empty success message")
	}

	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}
	if !bytes.Contains(patchedData, asarUpdaterPatched) {
		t.Errorf("patched asar missing updater patched bytes")
	}

	ymlData, err := os.ReadFile(fakeYml)
	if err != nil {
		t.Fatalf("failed to read yml: %v", err)
	}
	if !bytes.Contains(ymlData, []byte("127.0.0.1:0")) {
		t.Errorf("expected neutralized yml, got: %s", string(ymlData))
	}
}

func TestPatchAsarZeroLog(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata_test_data\n"),
		asarConsoleTarget,
		[]byte("\nsome_intermediate_code\n"),
		asarWriteFnTarget,
		[]byte("\nend_of_asar"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}

	// 1. First patch
	res, err := PatchAsarZeroLog(fakeAsar)
	if err != nil {
		t.Fatalf("PatchAsarZeroLog failed: %v", err)
	}
	if res == "" {
		t.Fatalf("expected non-empty success message")
	}

	// Verify content
	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}

	if len(patchedData) != len(fakeContent) {
		t.Fatalf("asar length changed! original=%d, patched=%d", len(fakeContent), len(patchedData))
	}

	if !bytes.Contains(patchedData, asarConsolePatched) {
		t.Errorf("patched asar missing console patched string")
	}

	if !bytes.Contains(patchedData, asarWriteFnPatched) {
		t.Errorf("patched asar missing writeFn patched string")
	}

	// 2. Second patch (idempotent)
	res2, err := PatchAsarZeroLog(fakeAsar)
	if err != nil {
		t.Fatalf("second patch call failed: %v", err)
	}
	if !bytes.Contains([]byte(res2), []byte("Already patched")) {
		t.Errorf("expected idempotent message, got: %s", res2)
	}
}

func TestPatchAsarAntiUpdateV239(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")
	fakeYml := filepath.Join(tmpDir, "app-update.yml")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata\n"),
		asarUpdaterV239Target,
		[]byte("\n    // isn't packaged.\nend_of_file"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}
	if err := os.WriteFile(fakeYml, []byte("provider: generic\nurl: https://antigravity-hub-auto-updater.run.app/\n"), 0644); err != nil {
		t.Fatalf("failed to write fake yml: %v", err)
	}

	res, err := PatchAsarAntiUpdate(fakeAsar)
	if err != nil {
		t.Fatalf("PatchAsarAntiUpdate failed: %v", err)
	}
	if res == "" {
		t.Fatalf("expected non-empty success message")
	}

	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}
	if len(patchedData) != len(fakeContent) {
		t.Fatalf("asar length changed! original=%d, patched=%d", len(fakeContent), len(patchedData))
	}
	if !bytes.Contains(patchedData, asarUpdaterV239Patched) {
		t.Errorf("patched asar missing v2.39.0 updater patched bytes")
	}

	// Idempotent second call
	res2, err := PatchAsarAntiUpdate(fakeAsar)
	if err != nil {
		t.Fatalf("second PatchAsarAntiUpdate call failed: %v", err)
	}
	if !bytes.Contains([]byte(res2), []byte("Already patched")) {
		t.Errorf("expected idempotent message, got: %s", res2)
	}
}

func TestPatchAsarZeroLogV239(t *testing.T) {
	tmpDir := t.TempDir()
	fakeAsar := filepath.Join(tmpDir, "app.asar")

	fakeContent := bytes.Join([][]byte{
		[]byte("header_metadata_test_data\n"),
		asarConsoleTarget,
		[]byte("\nsome_intermediate_code\n"),
		asarWriteFnTarget,
		[]byte("\nmore_code\n"),
		asarUpdaterV239Target,
		[]byte("\nend_of_asar"),
	}, nil)

	if err := os.WriteFile(fakeAsar, fakeContent, 0644); err != nil {
		t.Fatalf("failed to write fake asar: %v", err)
	}

	if _, err := PatchAsarZeroLog(fakeAsar); err != nil {
		t.Fatalf("PatchAsarZeroLog failed: %v", err)
	}

	patchedData, err := os.ReadFile(fakeAsar)
	if err != nil {
		t.Fatalf("failed to read patched asar: %v", err)
	}
	if len(patchedData) != len(fakeContent) {
		t.Fatalf("asar length changed! original=%d, patched=%d", len(fakeContent), len(patchedData))
	}
	if !bytes.Contains(patchedData, asarConsolePatched) {
		t.Errorf("patched asar missing console patched string")
	}
	if !bytes.Contains(patchedData, asarUpdaterV239Patched) {
		t.Errorf("patched asar missing v2.39.0 updater patched string")
	}
}

func TestCheckAsarPatchStatus(t *testing.T) {
	tmpDir := t.TempDir()

	// Non-existent file
	if zl, au := CheckAsarPatchStatus(filepath.Join(tmpDir, "missing.asar")); zl || au {
		t.Errorf("expected (false, false) for missing file, got (%v, %v)", zl, au)
	}

	// Unpatched v2.39.0 asar
	unpatchedPath := filepath.Join(tmpDir, "unpatched.asar")
	unpatched := bytes.Join([][]byte{
		asarConsoleTarget,
		[]byte("\n"),
		asarUpdaterV239Target,
	}, nil)
	if err := os.WriteFile(unpatchedPath, unpatched, 0644); err != nil {
		t.Fatalf("write unpatched: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(unpatchedPath); zl || au {
		t.Errorf("expected (false, false) for unpatched asar, got (%v, %v)", zl, au)
	}

	// ZeroLog only
	zlOnlyPath := filepath.Join(tmpDir, "zl.asar")
	if err := os.WriteFile(zlOnlyPath, asarConsolePatched, 0644); err != nil {
		t.Fatalf("write zl: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(zlOnlyPath); !zl || au {
		t.Errorf("expected (true, false) for zeroLog-only asar, got (%v, %v)", zl, au)
	}

	// AntiUpdate only (v2.39.0)
	auOnlyPath := filepath.Join(tmpDir, "au.asar")
	if err := os.WriteFile(auOnlyPath, asarUpdaterV239Patched, 0644); err != nil {
		t.Fatalf("write au: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(auOnlyPath); zl || !au {
		t.Errorf("expected (false, true) for antiUpdate-only asar, got (%v, %v)", zl, au)
	}

	// Both patched (v2.39.0)
	if _, err := PatchAsarZeroLog(unpatchedPath); err != nil {
		t.Fatalf("PatchAsarZeroLog failed: %v", err)
	}
	if zl, au := CheckAsarPatchStatus(unpatchedPath); !zl || !au {
		t.Errorf("expected (true, true) after patching, got (%v, %v)", zl, au)
	}
}
