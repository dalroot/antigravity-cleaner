package patcher

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildRemoteSSHTestAsar(t *testing.T, files map[string][]byte) []byte {
	t.Helper()

	root := map[string]any{"files": map[string]any{}}
	var payload bytes.Buffer

	for rel, content := range files {
		parts := strings.Split(rel, "/")
		cur := root["files"].(map[string]any)
		for i, part := range parts {
			if i == len(parts)-1 {
				off := payload.Len()
				payload.Write(content)
				cur[part] = map[string]any{
					"size":   float64(len(content)),
					"offset": string(bytes.TrimSpace([]byte(intToStr(off)))),
				}
			} else {
				next, ok := cur[part].(map[string]any)
				if !ok {
					next = map[string]any{"files": map[string]any{}}
					cur[part] = next
				}
				cur = next["files"].(map[string]any)
			}
		}
	}

	headerJSON, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal test asar header: %v", err)
	}
	strLen := len(headerJSON)
	alignedStrLen := (strLen + 3) &^ 3
	padding := alignedStrLen - strLen
	headerPickleSize := 4 + alignedStrLen
	headerSize := 4 + headerPickleSize

	var out bytes.Buffer
	var hdr [16]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 4)
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(headerSize))
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(headerPickleSize))
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(strLen))
	out.Write(hdr[:])
	out.Write(headerJSON)
	for i := 0; i < padding; i++ {
		out.WriteByte(0)
	}
	out.Write(payload.Bytes())
	return out.Bytes()
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestSSDMitigationDisabledByDefault(t *testing.T) {
	cfgDir := t.TempDir()
	logsDir := filepath.Join(cfgDir, "logs")
	if err := os.MkdirAll(logsDir, 0755); err != nil {
		t.Fatal(err)
	}
	markerFile := filepath.Join(logsDir, "app.log")
	if err := os.WriteFile(markerFile, []byte("keep-me"), 0644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultSSDMitigationOptions()
	if opts.Enabled {
		t.Fatalf("expected DefaultSSDMitigationOptions().Enabled to be false")
	}
	opts.ConfigDir = cfgDir
	opts.VolatileDir = t.TempDir()

	res, err := EnableSSDMitigation(opts)
	if err != nil {
		t.Fatalf("EnableSSDMitigation(disabled) returned error: %v", err)
	}
	if !res.Skipped || res.Applied {
		t.Fatalf("expected Skipped=true, Applied=false; got %+v", res)
	}
	if IsSSDMitigationEnabled(cfgDir) {
		t.Fatalf("expected IsSSDMitigationEnabled to be false")
	}
	if fi, err := os.Lstat(logsDir); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("expected logsDir to remain a normal directory")
	}
}

func TestSSDMitigationEnableIdempotentAndRevert(t *testing.T) {
	cfgDir := t.TempDir()
	volDir := t.TempDir()

	logsDir := filepath.Join(cfgDir, "logs")
	if err := os.MkdirAll(logsDir, 0755); err != nil {
		t.Fatal(err)
	}
	origLog := filepath.Join(logsDir, "main.log")
	if err := os.WriteFile(origLog, []byte("original-log-data"), 0644); err != nil {
		t.Fatal(err)
	}

	opts := SSDMitigationOptions{
		Enabled:     true,
		ConfigDir:   cfgDir,
		VolatileDir: volDir,
		Subdirs:     []string{"logs", "GPUCache"},
	}

	res, err := EnableSSDMitigation(opts)
	if err != nil {
		t.Fatalf("EnableSSDMitigation failed: %v", err)
	}
	if !res.Applied || res.Skipped {
		t.Fatalf("expected Applied=true, Skipped=false; got %+v", res)
	}
	if !IsSSDMitigationEnabled(cfgDir) {
		t.Fatalf("expected IsSSDMitigationEnabled to be true")
	}

	// Verify symlinks point to volatileDir.
	for _, sub := range []string{"logs", "GPUCache"} {
		target := filepath.Join(cfgDir, sub)
		fi, err := os.Lstat(target)
		if err != nil {
			t.Fatalf("lstat %s: %v", target, err)
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("expected %s to be a symlink", target)
		}
		dest, err := os.Readlink(target)
		if err != nil || dest != filepath.Join(volDir, sub) {
			t.Fatalf("unexpected symlink target for %s: %q (err=%v)", target, dest, err)
		}
	}

	// Idempotent second call.
	res2, err := EnableSSDMitigation(opts)
	if err != nil {
		t.Fatalf("second EnableSSDMitigation failed: %v", err)
	}
	if !res2.Skipped || res2.Applied {
		t.Fatalf("expected second EnableSSDMitigation to skip; got %+v", res2)
	}

	// Revert and verify original directory & file are restored.
	rev, err := RevertSSDMitigation(cfgDir)
	if err != nil {
		t.Fatalf("RevertSSDMitigation failed: %v", err)
	}
	if !rev.Reverted || rev.Skipped {
		t.Fatalf("expected Reverted=true, Skipped=false; got %+v", rev)
	}
	if IsSSDMitigationEnabled(cfgDir) {
		t.Fatalf("expected IsSSDMitigationEnabled to be false after revert")
	}

	got, err := os.ReadFile(origLog)
	if err != nil || string(got) != "original-log-data" {
		t.Fatalf("expected restored log file content, got %q (err=%v)", string(got), err)
	}
	if _, err := os.Lstat(filepath.Join(cfgDir, "GPUCache")); !os.IsNotExist(err) {
		t.Fatalf("expected non-originally-existing GPUCache symlink to be removed, err=%v", err)
	}

	// Idempotent second revert.
	rev2, err := RevertSSDMitigation(cfgDir)
	if err != nil {
		t.Fatalf("second RevertSSDMitigation failed: %v", err)
	}
	if !rev2.Skipped || rev2.Reverted {
		t.Fatalf("expected second revert to skip; got %+v", rev2)
	}
}

func TestPatchAsarRemoteSSHAbsentReturnsFalseNil(t *testing.T) {
	dir := t.TempDir()
	asarPath := filepath.Join(dir, "app.asar")
	raw := buildRemoteSSHTestAsar(t, map[string][]byte{
		"dist/main.js": []byte("console.log('ok');\n"),
	})
	if err := os.WriteFile(asarPath, raw, 0644); err != nil {
		t.Fatal(err)
	}

	changed, err := PatchAsarRemoteSSH(asarPath)
	if err != nil {
		t.Fatalf("expected nil error when bootstrapScript.js absent, got: %v", err)
	}
	if changed {
		t.Fatalf("expected changed=false when bootstrapScript.js absent")
	}
}

func TestPatchAsarRemoteSSHIdempotentAndZeroStdout(t *testing.T) {
	dir := t.TempDir()
	asarPath := filepath.Join(dir, "app.asar")
	origJS := `module.exports = function() {
  return "#!/bin/sh\nprintf 'HANDSHAKE_OK\\n'\n";
};
`
	raw := buildRemoteSSHTestAsar(t, map[string][]byte{
		"dist/remote/bootstrapScript.js": []byte(origJS),
	})
	if err := os.WriteFile(asarPath, raw, 0644); err != nil {
		t.Fatal(err)
	}

	changed, err := PatchAsarRemoteSSH(asarPath)
	if err != nil {
		t.Fatalf("PatchAsarRemoteSSH failed: %v", err)
	}
	if !changed {
		t.Fatalf("expected changed=true on first patch")
	}

	// Second call must be idempotent.
	changed2, err := PatchAsarRemoteSSH(asarPath)
	if err != nil {
		t.Fatalf("second PatchAsarRemoteSSH failed: %v", err)
	}
	if changed2 {
		t.Fatalf("expected changed=false on second patch")
	}

	// Read back patched script from ASAR.
	patchedAsarBytes, err := os.ReadFile(asarPath)
	if err != nil {
		t.Fatal(err)
	}
	arch, err := ParseAsar(patchedAsarBytes)
	if err != nil {
		t.Fatal(err)
	}
	patchedJS, err := arch.ReadFile("dist/remote/bootstrapScript.js")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(patchedJS, []byte(remoteSSHElf64Marker)) {
		t.Fatalf("expected marker %q in patched bootstrapScript.js", remoteSSHElf64Marker)
	}

	// If node & sh are available, execute the generated bootstrap script against a
	// synthetic ELF64 language_server binary and verify zero extra stdout bytes.
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed in PATH; skipping runtime sh/node hook execution")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not installed in PATH; skipping runtime sh/node hook execution")
	}

	jsPath := filepath.Join(dir, "bootstrapScript.js")
	if err := os.WriteFile(jsPath, patchedJS, 0644); err != nil {
		t.Fatal(err)
	}

	genCmd := exec.Command("node", "-e", `console.log(require(process.argv[1])());`, jsPath)
	shBytes, err := genCmd.Output()
	if err != nil {
		t.Fatalf("node failed to evaluate patched bootstrapScript.js: %v", err)
	}

	// Create synthetic $HOME/.antigravity-server/bin/v1/language_server_linux_x64 ELF64 binary.
	fakeHome := t.TempDir()
	fakeBinDir := filepath.Join(fakeHome, ".antigravity-server", "bin", "v1")
	if err := os.MkdirAll(fakeBinDir, 0755); err != nil {
		t.Fatal(err)
	}
	elfBin := make([]byte, 128)
	elfBin[0], elfBin[1], elfBin[2], elfBin[3] = 0x7f, 'E', 'L', 'F'
	elfBin[4] = 2 // ELFCLASS64
	binary.LittleEndian.PutUint16(elfBin[0x12:0x14], 0x3e) // EM_X86_64
	unp, _ := hex.DecodeString("80780800740a488b44241048894060")
	copy(elfBin[64:], unp)
	lsPath := filepath.Join(fakeBinDir, "language_server_linux_x64")
	if err := os.WriteFile(lsPath, elfBin, 0755); err != nil {
		t.Fatal(err)
	}

	shPath := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(shPath, shBytes, 0755); err != nil {
		t.Fatal(err)
	}

	tmpLogDir := t.TempDir()
	runCmd := exec.Command("sh", shPath)
	var cleanEnv []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "TMPDIR=") {
			continue
		}
		cleanEnv = append(cleanEnv, kv)
	}
	cleanEnv = append(cleanEnv, "HOME="+fakeHome, "TMPDIR="+tmpLogDir)
	runCmd.Env = cleanEnv
	var stdout, stderr bytes.Buffer
	runCmd.Stdout = &stdout
	runCmd.Stderr = &stderr
	if err := runCmd.Run(); err != nil {
		t.Fatalf("sh execution failed: %v (stderr=%s)", err, stderr.String())
	}

	// Only the original script's HANDSHAKE_OK line may appear on stdout.
	if stdout.String() != "HANDSHAKE_OK\n" {
		t.Fatalf("expected exact stdout %q, got %q (stderr=%q)", "HANDSHAKE_OK\n", stdout.String(), stderr.String())
	}

	// Verify ELF64 binary was patched and backup created.
	patchedBin, err := os.ReadFile(lsPath)
	if err != nil {
		t.Fatal(err)
	}
	wantPat, _ := hex.DecodeString("c64008019090")
	if !bytes.Equal(patchedBin[64:70], wantPat) {
		logData, _ := os.ReadFile(filepath.Join(tmpLogDir, "agy-remote-unlock.log"))
		t.Fatalf("expected ELF64 binary to be patched to %x, got %x (log=%q)", wantPat, patchedBin[64:70], string(logData))
	}
	if _, err := os.Stat(lsPath + ".agybak"); err != nil {
		t.Fatalf("expected .agybak backup to be created: %v", err)
	}
}
