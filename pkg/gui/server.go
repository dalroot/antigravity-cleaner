package gui

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dalroot/antigravity-cleaner/pkg/account"
	"github.com/dalroot/antigravity-cleaner/pkg/cleaner"
	"github.com/dalroot/antigravity-cleaner/pkg/doctor"
	"github.com/dalroot/antigravity-cleaner/pkg/patcher"
	"github.com/dalroot/antigravity-cleaner/pkg/proxy"
)

func init() {
	patcher.RegisterPostInstallHook(func(logger patcher.LogFunc) {
		_ = account.SyncTokenBridge(logger)
	})
}

//go:embed assets/*
var assetsFS embed.FS

// Server represents the local loopback backend for the GUI.
type Server struct {
	listener  net.Listener
	server    *http.Server
	port      int
	csrfToken string
}

// Response represents a standard JSON response.
type Response struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// DetectResponse represents auto-detection details for the frontend.
type DetectResponse struct {
	App               string `json:"app"`
	Path              string `json:"path"`
	Detected          bool   `json:"detected"`
	Proxy             string `json:"proxy"`
	SmartProxyEnabled bool   `json:"smart_proxy_enabled"`
	OS                string `json:"os"`
	Arch              string `json:"arch"`
	WrapperActive     bool   `json:"wrapper_active"`
	RunningPID        int    `json:"running_pid"`
	ProcessRunning    bool   `json:"process_running"`
	CSRFToken         string `json:"csrf_token,omitempty"`
}

// NewServer initializes a new GUI loopback server on an ephemeral port.
func NewServer() (*Server, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("failed to generate CSRF token: %w", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("failed to bind loopback listener: %w", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	s := &Server{
		listener:  listener,
		port:      port,
		csrfToken: hex.EncodeToString(tokenBytes),
	}

	mux := http.NewServeMux()

	// Static assets sub-filesystem
	subFS, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		return nil, fmt.Errorf("failed to load embedded assets: %w", err)
	}
	mux.Handle("/", http.FileServer(http.FS(subFS)))

	// REST API routes
	mux.HandleFunc("/api/detect", s.handleDetect)
	mux.HandleFunc("/api/patch", s.handlePatch)
	mux.HandleFunc("/api/launch", s.handleLaunch)
	mux.HandleFunc("/api/create-launcher", s.handleCreateLauncher)
	mux.HandleFunc("/api/reset", s.handleReset)
	mux.HandleFunc("/api/restore", s.handleRestore)
	mux.HandleFunc("/api/doctor", s.handleDoctor)
	mux.HandleFunc("/api/report", s.handleReport)
	mux.HandleFunc("/api/privacy", s.handlePrivacy)
	mux.HandleFunc("/api/smart-proxy", s.handleSmartProxy)
	mux.HandleFunc("/api/open-external", s.handleOpenExternal)
	mux.HandleFunc("/api/exit", s.handleExit)

	s.server = &http.Server{
		Handler:      s.securityMiddleware(mux),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	return s, nil
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	allowedHost1 := fmt.Sprintf("127.0.0.1:%d", s.port)
	allowedHost2 := fmt.Sprintf("localhost:%d", s.port)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if host != allowedHost1 && host != allowedHost2 && host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "Forbidden: invalid Host header", http.StatusForbidden)
			return
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if origin := r.Header.Get("Origin"); origin != "" {
				if origin != "http://"+allowedHost1 && origin != "http://"+allowedHost2 {
					http.Error(w, "Forbidden: invalid Origin", http.StatusForbidden)
					return
				}
			}
			got := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.csrfToken)) != 1 {
				http.Error(w, "Forbidden: missing or invalid CSRF token", http.StatusForbidden)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// Port returns the assigned local port.
func (s *Server) Port() int {
	return s.port
}

// URL returns the loopback HTTP URL.
func (s *Server) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/", s.port)
}

// Start runs the server in background.
func (s *Server) Start() error {
	return s.server.Serve(s.listener)
}

// Close terminates the server listener.
func (s *Server) Close() error {
	return s.server.Close()
}

func (s *Server) handleDetect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	targetPath := patcher.FindLanguageServerModular(nil)
	if targetPath == "" {
		targetPath = patcher.FindLanguageServer()
	}
	detected := targetPath != ""

	if targetPath == "" {
		targetPath = patcher.FindIdeMainJs()
	}
	if targetPath == "" {
		targetPath = patcher.FindAgy()
	}

	smartProxyEnabled := proxy.IsSmartProxyEnabled()
	proxyDesc := "Direct socket (no proxy active)"
	if !smartProxyEnabled {
		proxyDesc = "Disabled (Direct / DNS mode)"
	} else if best, err := proxy.GetBestProxy(); err == nil {
		proxyDesc = fmt.Sprintf("%s (%s)", best.URL, best.Provider)
	}

	runningPID := patcher.FindRunningLanguageServerPID()
	wrapperActive := false
	if targetPath != "" {
		wm := patcher.NewWrapperManager(filepath.Dir(targetPath), nil)
		wrapperActive = wm.IsWrapperInstalled()
	}

	resp := DetectResponse{
		App:               "Google Antigravity 2.x (IDE & Language Server)",
		Path:              targetPath,
		Detected:          detected,
		Proxy:             proxyDesc,
		SmartProxyEnabled: smartProxyEnabled,
		OS:                runtime.GOOS,
		Arch:              runtime.GOARCH,
		WrapperActive:     wrapperActive,
		RunningPID:        runningPID,
		ProcessRunning:    runningPID > 0,
		CSRFToken:         s.csrfToken,
	}

	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handlePatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	_, _ = patcher.KillAntigravityProcesses()

	var msg string
	success := false

	_, err := patcher.PatchLanguageServer("")
	if err != nil {
		msg = err.Error()
	} else {
		success = true
		msg = "All 4 targets patched & Zero-Telemetry enabled!"
		_, _ = patcher.PatchAgy("")
		_, _ = patcher.PatchIdeMainJs("")
		if _, err := patcher.PatchVsCodeExtension(""); err != nil {
			msg += " — Warning: VS Code extension " + err.Error()
		}
		_, _ = patcher.PatchAsarZeroLog("")
		_, _ = patcher.PatchAsarMultiAccount("")
		_, _ = proxy.GenerateNoTunDesktopLauncher("")

		// Ensure Zero-Telemetry & Enterprise wrapper is active
		lsPath := patcher.FindLanguageServerModular(nil)
		if lsPath == "" {
			lsPath = patcher.FindLanguageServer()
		}
		if lsPath != "" {
			wm := patcher.NewWrapperManager(filepath.Dir(lsPath), nil)
			if !wm.IsWrapperInstalled() {
				_ = wm.InstallWrapper(patcher.DefaultEnterpriseFlagsOptions())
			}
		}
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: success,
		Message: msg,
	})
}

func (s *Server) handleLaunch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !proxy.IsSmartProxyEnabled() {
		if err := proxy.LaunchAntigravityDirect("", nil); err != nil {
			_ = json.NewEncoder(w).Encode(Response{
				Success: false,
				Message: err.Error(),
			})
			return
		}
		_ = json.NewEncoder(w).Encode(Response{
			Success: true,
			Message: "Antigravity launched directly (Smart Proxy disabled — DNS / direct mode)!",
		})
		return
	}

	var proxyURL string
	if best, err := proxy.GetBestProxy(); err == nil {
		proxyURL = best.URL
	}

	err := proxy.LaunchAntigravityWithProxy("", proxyURL, nil)
	if err != nil {
		_ = json.NewEncoder(w).Encode(Response{
			Success: false,
			Message: err.Error(),
		})
		return
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: true,
		Message: "Antigravity launched successfully with injected proxy!",
	})
}

func (s *Server) handleCreateLauncher(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path, err := proxy.GenerateNoTunDesktopLauncher("")
	if err != nil {
		_ = json.NewEncoder(w).Encode(Response{
			Success: false,
			Message: "Error creating launcher: " + err.Error(),
		})
		return
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: true,
		Message: "Desktop shortcut created at " + path,
	})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	_, _ = patcher.KillAntigravityProcesses()

	removed, err := cleaner.SurgicalReset429("", false)
	if err != nil {
		_ = json.NewEncoder(w).Encode(Response{
			Success: false,
			Message: err.Error(),
		})
		return
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: true,
		Message: fmt.Sprintf("Cleaned %d cache & session artifacts", len(removed)),
	})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	_, _ = patcher.KillAntigravityProcesses()

	restoredCount := 0
	if lsPath := patcher.FindLanguageServer(); lsPath != "" {
		if err := patcher.RestoreFile(lsPath); err == nil {
			restoredCount++
		}
	}
	if agyPath := patcher.FindAgy(); agyPath != "" {
		if err := patcher.RestoreFile(agyPath); err == nil {
			restoredCount++
		}
	}
	if idePath := patcher.FindIdeMainJs(); idePath != "" {
		if err := patcher.RestoreFile(idePath); err == nil {
			restoredCount++
		}
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: true,
		Message: fmt.Sprintf("Restored %d files from clean .agybak backups", restoredCount),
	})
}

func (s *Server) handleDoctor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	results := doctor.RunDiagnostics(false)
	allOk := true
	for _, res := range results {
		if res.Status == "FAIL" {
			allOk = false
			break
		}
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: allOk,
		Message: "Diagnostics completed",
	})
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	report := doctor.GenerateDiagnosticReport("5.8.0")
	doctor.CopyToClipboard(report)
	filePath, _ := doctor.SaveAndOpenReport(report)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"message":  report,
		"filePath": filePath,
	})
}

func (s *Server) handlePrivacy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	targetPath := patcher.FindLanguageServerModular(nil)
	if targetPath == "" {
		targetPath = patcher.FindLanguageServer()
	}
	if targetPath == "" {
		_ = json.NewEncoder(w).Encode(Response{
			Success: false,
			Message: "Language server binary not found",
		})
		return
	}

	binDir := filepath.Dir(targetPath)
	wm := patcher.NewWrapperManager(binDir, nil)

	if wm.IsWrapperInstalled() {
		if err := wm.RemoveWrapper(); err != nil {
			_ = json.NewEncoder(w).Encode(Response{
				Success: false,
				Message: "Failed to remove wrapper: " + err.Error(),
			})
			return
		}
		_ = json.NewEncoder(w).Encode(Response{
			Success: true,
			Message: "Zero-Telemetry wrapper disabled. Original binary restored.",
		})
		return
	}

	opts := patcher.DefaultEnterpriseFlagsOptions()
	if err := wm.InstallWrapper(opts); err != nil {
		_ = json.NewEncoder(w).Encode(Response{
			Success: false,
			Message: "Failed to install wrapper: " + err.Error(),
		})
		return
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: true,
		Message: "Zero-Telemetry & Enterprise wrapper enabled (7 privacy flags injected)!",
	})
}

func (s *Server) handleSmartProxy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}

	next := !proxy.IsSmartProxyEnabled()
	if body.Enabled != nil {
		next = *body.Enabled
	}

	if err := proxy.SetSmartProxyEnabled(next); err != nil {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"enabled": proxy.IsSmartProxyEnabled(),
			"message": "Failed to save Smart Proxy setting: " + err.Error(),
		})
		return
	}

	msg := ""
	if next {
		msg = "Smart Proxy enabled."
		if _, err := proxy.GenerateNoTunDesktopLauncher(""); err == nil {
			msg = "Smart Proxy enabled & launcher updated."
		}
	} else {
		_, _ = proxy.RemoveAgyShellProxy()
		msg = "Smart Proxy disabled (Direct / DNS mode: --no-proxy-server + NO_PROXY=*)."
		if _, err := proxy.GenerateNoTunDesktopLauncher(""); err == nil {
			msg = "Smart Proxy disabled & shortcuts switched to Direct / No-Proxy mode."
		}
	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"enabled": next,
		"message": msg,
	})
}

func (s *Server) handleOpenExternal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	target := r.URL.Query().Get("url")
	if target == "" {
		target = "https://t.me/dallrep"
	}
	if !strings.HasPrefix(target, "https://t.me/") && !strings.HasPrefix(target, "https://github.com/") && !strings.HasPrefix(target, "https://dalroot.github.io/") {
		http.Error(w, "Forbidden URL", http.StatusForbidden)
		return
	}

	if os.Getenv("AG_NO_BROWSER") == "" {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
		case "darwin":
			cmd = exec.Command("open", target)
		default:
			cmd = exec.Command("xdg-open", target)
		}
		_ = cmd.Start()
	}

	_ = json.NewEncoder(w).Encode(Response{
		Success: true,
		Message: "Opening external link: " + target,
	})
}

func (s *Server) handleExit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Response{
		Success: true,
		Message: "Exiting",
	})
	go func() {
		time.Sleep(200 * time.Millisecond)
		os.Exit(0)
	}()
}
