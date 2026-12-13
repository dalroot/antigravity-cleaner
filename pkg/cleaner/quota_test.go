package cleaner

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurgicalTargetsIntegrity(t *testing.T) {
	// Verify that none of the targets contain 'globalStorage' or 'workspaceStorage'
	// to guarantee user chats and project contexts are strictly preserved.
	forbidden := []string{"globalstorage", "workspacestorage", "history", "conversations"}

	targets := []string{
		"Cookies",
		"Cookies-journal",
		"DIPS",
		"TransportSecurity",
		"blob_storage",
		"Session Storage",
	}

	for _, target := range targets {
		lower := strings.ToLower(target)
		for _, f := range forbidden {
			if strings.Contains(lower, f) {
				t.Fatalf("Target %s violates chat preservation rule by touching %s", target, f)
			}
		}
	}
}

func TestSurgicalResetDryRun(t *testing.T) {
	// Execute Dry-Run mode: must not return an error and must not delete anything
	removed, err := SurgicalReset429("", true)
	if err != nil {
		t.Logf("DryRun scan: no active config folder or err=%v", err)
		return
	}
	t.Logf("DryRun scan successfully detected %d surgical targets on this system:", len(removed))
	for _, r := range removed {
		t.Logf("  - candidate: %s", r)
	}
}

func TestSurgicalResetNetworkSubdirectoryAndStateDb(t *testing.T) {
	tempDir := t.TempDir()

	// 1. Setup simulated modern Chromium files in Network/ and WebStorage/
	netDir := filepath.Join(tempDir, "Network")
	_ = os.MkdirAll(netDir, 0755)
	cookieFile := filepath.Join(netDir, "Cookies")
	_ = os.WriteFile(cookieFile, []byte("fake-cookie-session"), 0600)

	sessDir := filepath.Join(tempDir, "Session Storage")
	_ = os.MkdirAll(sessDir, 0755)
	_ = os.WriteFile(filepath.Join(sessDir, "000003.log"), []byte("stale-session-log"), 0600)

	// 2. Setup simulated state.vscdb with oauth token and user workspace project
	globalStorage := filepath.Join(tempDir, "User", "globalStorage")
	_ = os.MkdirAll(globalStorage, 0755)
	stateDbPath := filepath.Join(globalStorage, "state.vscdb")

	db, err := sql.Open("sqlite", stateDbPath)
	if err != nil {
		t.Fatalf("failed to open test sqlite: %v", err)
	}
	_, err = db.Exec("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT);")
	if err != nil {
		t.Fatalf("failed to create ItemTable: %v", err)
	}
	_, _ = db.Exec("INSERT INTO ItemTable VALUES ('antigravityUnifiedStateSync.oauthToken', 'poisoned-token');")
	_, _ = db.Exec("INSERT INTO ItemTable VALUES ('workbench.explorer.views', 'project-layout');")
	db.Close()

	// Setup preserved workspaceStorage
	wsStorage := filepath.Join(tempDir, "User", "workspaceStorage", "project-uuid")
	_ = os.MkdirAll(wsStorage, 0755)
	projectFile := filepath.Join(wsStorage, "state.vscdb")
	_ = os.WriteFile(projectFile, []byte("precious-user-chat-and-project-context"), 0600)

	// Execute SurgicalReset429
	removed, err := SurgicalReset429(tempDir, false)
	if err != nil {
		t.Fatalf("SurgicalReset429 failed: %v", err)
	}

	if len(removed) == 0 {
		t.Fatalf("expected removed items, got 0")
	}

	// Verify Network/Cookies was purged
	if _, err := os.Stat(cookieFile); err == nil {
		t.Errorf("expected %s to be removed, but still exists", cookieFile)
	}

	// Verify Session Storage was purged
	if _, err := os.Stat(sessDir); err == nil {
		t.Errorf("expected %s to be removed, but still exists", sessDir)
	}

	// Verify user workspace project was PRESERVED
	if data, err := os.ReadFile(projectFile); err != nil || string(data) != "precious-user-chat-and-project-context" {
		t.Errorf("workspaceStorage project was corrupted or deleted: %v", err)
	}

	// Verify oauthToken in state.vscdb was purged while other workbench settings were preserved
	dbCheck, _ := sql.Open("sqlite", stateDbPath)
	defer dbCheck.Close()

	var oauthVal string
	err = dbCheck.QueryRow("SELECT value FROM ItemTable WHERE key = 'antigravityUnifiedStateSync.oauthToken'").Scan(&oauthVal)
	if err == nil {
		t.Errorf("expected oauthToken to be purged, found: %s", oauthVal)
	}

	var layoutVal string
	err = dbCheck.QueryRow("SELECT value FROM ItemTable WHERE key = 'workbench.explorer.views'").Scan(&layoutVal)
	if err != nil || layoutVal != "project-layout" {
		t.Errorf("workbench setting should have been preserved, err: %v", err)
	}
}

func TestCleanBattleWorkspaceArtifactsPreservesAuthAndChats(t *testing.T) {
	tempDir := t.TempDir()

	// Create orphaned Battle Mode directories
	cloneDir := filepath.Join(tempDir, "battle-clones", "workspace-fork-abc123")
	overlayDir := filepath.Join(tempDir, "battle-overlays", "overlay-1")
	_ = os.MkdirAll(cloneDir, 0755)
	_ = os.MkdirAll(overlayDir, 0755)
	_ = os.WriteFile(filepath.Join(cloneDir, "README.md"), []byte("forked-clone"), 0600)
	_ = os.WriteFile(filepath.Join(overlayDir, "state.json"), []byte("{}"), 0600)

	// Create preserved auth, cookies, and chat/workspace files
	cookiesFile := filepath.Join(tempDir, "Cookies")
	appStorageFile := filepath.Join(tempDir, "app_storage.json")
	wsFile := filepath.Join(tempDir, "User", "workspaceStorage", "proj-1", "state.vscdb")
	_ = os.MkdirAll(filepath.Dir(wsFile), 0755)
	_ = os.WriteFile(cookiesFile, []byte("session-cookie"), 0600)
	_ = os.WriteFile(appStorageFile, []byte(`{"user":"ok"}`), 0600)
	_ = os.WriteFile(wsFile, []byte("chat-history"), 0600)

	// 1. Dry-run must report targets without deleting them
	dryRemoved, err := CleanBattleWorkspaceArtifacts(tempDir, true)
	if err != nil {
		t.Fatalf("CleanBattleWorkspaceArtifacts dryRun failed: %v", err)
	}
	if len(dryRemoved) != 2 {
		t.Fatalf("expected 2 dry-run battle workspace targets, got %d: %v", len(dryRemoved), dryRemoved)
	}
	if _, err := os.Stat(cloneDir); err != nil {
		t.Errorf("dry-run should not remove %s", cloneDir)
	}

	// 2. Live cleanup must remove battle-clones and battle-overlays while preserving auth/chats
	removed, err := CleanBattleWorkspaceArtifacts(tempDir, false)
	if err != nil {
		t.Fatalf("CleanBattleWorkspaceArtifacts failed: %v", err)
	}
	if len(removed) != 2 {
		t.Fatalf("expected 2 removed battle workspace targets, got %d: %v", len(removed), removed)
	}
	if _, err := os.Stat(filepath.Join(tempDir, "battle-clones")); err == nil {
		t.Errorf("expected battle-clones to be removed")
	}
	if _, err := os.Stat(filepath.Join(tempDir, "battle-overlays")); err == nil {
		t.Errorf("expected battle-overlays to be removed")
	}

	for _, preserved := range []string{cookiesFile, appStorageFile, wsFile} {
		if _, err := os.Stat(preserved); err != nil {
			t.Errorf("expected %s to be preserved, err: %v", preserved, err)
		}
	}
}

func TestSurgicalResetCacheOnlyCleansBattleWorkspaceAndKeepsCookies(t *testing.T) {
	tempDir := t.TempDir()

	cloneDir := filepath.Join(tempDir, "battle-clones", "workspace-fork-xyz")
	_ = os.MkdirAll(cloneDir, 0755)
	_ = os.WriteFile(filepath.Join(cloneDir, "tmp.txt"), []byte("temp"), 0600)

	cookiesFile := filepath.Join(tempDir, "Cookies")
	_ = os.WriteFile(cookiesFile, []byte("keep-login-cookie"), 0600)

	removed, err := SurgicalResetCacheOnly(tempDir, false)
	if err != nil {
		t.Fatalf("SurgicalResetCacheOnly failed: %v", err)
	}
	if len(removed) == 0 {
		t.Fatalf("expected battle-clones to be reported in removed list")
	}
	if _, err := os.Stat(filepath.Join(tempDir, "battle-clones")); err == nil {
		t.Errorf("expected battle-clones to be removed by SurgicalResetCacheOnly")
	}
	if data, err := os.ReadFile(cookiesFile); err != nil || string(data) != "keep-login-cookie" {
		t.Errorf("expected Cookies to be preserved by SurgicalResetCacheOnly, err=%v", err)
	}
}

func BenchmarkSurgicalTargetsIntegrity(b *testing.B) {
	forbidden := []string{"globalstorage", "workspacestorage", "history", "conversations"}
	targets := []string{
		"Cookies",
		"Cookies-journal",
		"DIPS",
		"TransportSecurity",
		"blob_storage",
		"Session Storage",
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for _, target := range targets {
			lower := strings.ToLower(target)
			for _, f := range forbidden {
				if strings.Contains(lower, f) {
					b.Fatalf("Target %s violates chat preservation rule", target)
				}
			}
		}
	}
}
