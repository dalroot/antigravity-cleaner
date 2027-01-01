package gui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuiServerAndEndpoints(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("AGC_CONFIG_PATH", filepath.Join(tmpDir, "config.json"))
	t.Setenv("AGC_SMART_PROXY", "")
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("HOME", tmpDir)
	t.Setenv("APPDATA", filepath.Join(tmpDir, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(tmpDir, "AppData", "Local"))

	server, err := NewServer()
	if err != nil {
		t.Fatalf("Failed to create GUI server: %v", err)
	}
	defer server.Close()

	go func() {
		_ = server.Start()
	}()

	client := &http.Client{}

	// Test 1: Root embedded HTML page
	resp, err := client.Get(server.URL())
	if err != nil {
		t.Fatalf("Failed to GET root URL: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 OK, got %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Failed to read body: %v", err)
	}

	bodyStr := string(bodyBytes)
	if !strings.Contains(bodyStr, "DALROOT") {
		t.Errorf("Expected embedded HTML to contain DALROOT logo text")
	}
	if !strings.Contains(bodyStr, "Antigravity PATCH") {
		t.Errorf("Expected embedded HTML to contain Antigravity PATCH title")
	}
	if !strings.Contains(bodyStr, "chkSmartProxy") {
		t.Errorf("Expected embedded HTML to contain Smart Proxy toggle checkbox")
	}

	// Test 2: /api/detect endpoint
	detectResp, err := client.Get(server.URL() + "api/detect")
	if err != nil {
		t.Fatalf("Failed to GET /api/detect: %v", err)
	}
	defer detectResp.Body.Close()

	if detectResp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK from /api/detect, got %d", detectResp.StatusCode)
	}

	var dResp DetectResponse
	if err := json.NewDecoder(detectResp.Body).Decode(&dResp); err != nil {
		t.Fatalf("Failed to decode /api/detect JSON: %v", err)
	}

	if dResp.App == "" {
		t.Errorf("Expected non-empty App in detect response")
	}
	if dResp.OS == "" {
		t.Errorf("Expected non-empty OS in detect response")
	}
	if dResp.Arch == "" {
		t.Errorf("Expected non-empty Arch in detect response")
	}
	if !dResp.SmartProxyEnabled {
		t.Errorf("Expected SmartProxyEnabled to default to true")
	}

	// Test 3: /api/privacy GET method not allowed
	privGet, err := client.Get(server.URL() + "api/privacy")
	if err == nil {
		defer privGet.Body.Close()
		if privGet.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("Expected 405 Method Not Allowed for GET /api/privacy, got %d", privGet.StatusCode)
		}
	}

	// Test 3.5: /api/smart-proxy method, CSRF, and toggle persistence
	spGet, err := client.Get(server.URL() + "api/smart-proxy")
	if err == nil {
		defer spGet.Body.Close()
		if spGet.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("Expected 405 Method Not Allowed for GET /api/smart-proxy, got %d", spGet.StatusCode)
		}
	}

	noCsrfReq, _ := http.NewRequest(http.MethodPost, server.URL()+"api/smart-proxy", bytes.NewBufferString(`{"enabled":false}`))
	noCsrfResp, err := client.Do(noCsrfReq)
	if err == nil {
		defer noCsrfResp.Body.Close()
		if noCsrfResp.StatusCode != http.StatusForbidden {
			t.Errorf("Expected 403 Forbidden for POST /api/smart-proxy without CSRF, got %d", noCsrfResp.StatusCode)
		}
	}

	offReq, _ := http.NewRequest(http.MethodPost, server.URL()+"api/smart-proxy", bytes.NewBufferString(`{"enabled":false}`))
	offReq.Header.Set("Content-Type", "application/json")
	offReq.Header.Set("X-CSRF-Token", dResp.CSRFToken)
	offResp, err := client.Do(offReq)
	if err != nil {
		t.Fatalf("POST /api/smart-proxy off failed: %v", err)
	}
	defer offResp.Body.Close()
	var spResult struct {
		Success bool   `json:"success"`
		Enabled bool   `json:"enabled"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(offResp.Body).Decode(&spResult); err != nil {
		t.Fatalf("Failed to decode /api/smart-proxy response: %v", err)
	}
	if !spResult.Success || spResult.Enabled {
		t.Fatalf("Expected success=true enabled=false, got %+v", spResult)
	}

	detectAfterOff, err := client.Get(server.URL() + "api/detect")
	if err != nil {
		t.Fatalf("GET /api/detect after off failed: %v", err)
	}
	defer detectAfterOff.Body.Close()
	var dOff DetectResponse
	if err := json.NewDecoder(detectAfterOff.Body).Decode(&dOff); err != nil {
		t.Fatalf("Failed to decode /api/detect after off: %v", err)
	}
	if dOff.SmartProxyEnabled {
		t.Errorf("Expected SmartProxyEnabled=false after disabling")
	}
	if !strings.Contains(dOff.Proxy, "Disabled") {
		t.Errorf("Expected Disabled proxy description, got %q", dOff.Proxy)
	}

	// Test 4: /api/open-external security check
	extBad, err := client.Get(server.URL() + "api/open-external?url=https://malicious.site")
	if err == nil {
		defer extBad.Body.Close()
		if extBad.StatusCode != http.StatusForbidden {
			t.Errorf("Expected 403 Forbidden for unauthorized URL, got %d", extBad.StatusCode)
		}
	}

	t.Setenv("AG_NO_BROWSER", "1")
	extGood, err := client.Get(server.URL() + "api/open-external?url=https://t.me/dallrep")
	if err == nil {
		defer extGood.Body.Close()
		if extGood.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 OK for allowed Telegram URL, got %d", extGood.StatusCode)
		}
	}
}

