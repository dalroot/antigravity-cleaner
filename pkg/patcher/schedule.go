package patcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	systemdServiceName = "antigravity-cleaner-repair.service"
	systemdPathName    = "antigravity-cleaner-repair.path"
	launchdLabel       = "com.antigravity-cleaner.repair"
	winTaskName        = "AntigravityCleanerAutoRepair"
)

// InstallAutoRepairSchedule registers an OS-native background watcher/schedule
// to re-apply patches automatically after silent Antigravity updates.
func InstallAutoRepairSchedule(exePath string) (string, error) {
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("failed to resolve executable path: %w", err)
		}
	}

	switch runtime.GOOS {
	case "linux":
		return installLinuxSystemdSchedule(exePath)
	case "darwin":
		return installDarwinLaunchdSchedule(exePath)
	case "windows":
		return installWindowsTaskSchedule(exePath)
	default:
		return "", fmt.Errorf("auto-repair schedule not supported on %s", runtime.GOOS)
	}
}

// UninstallAutoRepairSchedule removes the OS-native auto-repair watcher/schedule.
func UninstallAutoRepairSchedule() (string, error) {
	switch runtime.GOOS {
	case "linux":
		return uninstallLinuxSystemdSchedule()
	case "darwin":
		return uninstallDarwinLaunchdSchedule()
	case "windows":
		return uninstallWindowsTaskSchedule()
	default:
		return "", fmt.Errorf("auto-repair schedule not supported on %s", runtime.GOOS)
	}
}

// GetAutoRepairScheduleStatus returns the current installation/active state of the auto-repair schedule.
func GetAutoRepairScheduleStatus() string {
	switch runtime.GOOS {
	case "linux":
		home, _ := os.UserHomeDir()
		pathUnit := filepath.Join(home, ".config", "systemd", "user", systemdPathName)
		if _, err := os.Stat(pathUnit); err != nil {
			return "Not Installed"
		}
		out, err := exec.Command("systemctl", "--user", "is-active", systemdPathName).Output()
		if err == nil && strings.TrimSpace(string(out)) == "active" {
			return "Active (systemd --user .path)"
		}
		return "Installed (inactive)"
	case "darwin":
		home, _ := os.UserHomeDir()
		plist := filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
		if _, err := os.Stat(plist); err == nil {
			return "Installed (launchd WatchPaths)"
		}
		return "Not Installed"
	case "windows":
		out, err := exec.Command("schtasks", "/Query", "/TN", winTaskName).CombinedOutput()
		if err == nil && len(out) > 0 {
			return "Installed (Task Scheduler)"
		}
		return "Not Installed"
	default:
		return "Unsupported OS"
	}
}

func renderSystemdUnits(exePath string, watchTargets []string) (serviceUnit, pathUnit string) {
	serviceUnit = fmt.Sprintf(`[Unit]
Description=Antigravity Cleaner Auto-Repair

[Service]
Type=oneshot
ExecStart=%s patch manager
`, exePath)

	var watches strings.Builder
	for _, t := range watchTargets {
		if t != "" {
			watches.WriteString("PathChanged=" + t + "\n")
		}
	}
	if watches.Len() == 0 {
		home, _ := os.UserHomeDir()
		watches.WriteString("PathChanged=" + filepath.Join(home, "Applications", "Antigravity", "resources", "bin", "language_server") + "\n")
	}

	pathUnit = fmt.Sprintf(`[Unit]
Description=Watch Antigravity binaries for updates

[Path]
%s
[Install]
WantedBy=default.target
`, watches.String())
	return serviceUnit, pathUnit
}

func installLinuxSystemdSchedule(exePath string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	unitDir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(unitDir, 0755); err != nil {
		return "", err
	}

	targets := FindAllLanguageServers(nil)
	svc, pth := renderSystemdUnits(exePath, targets)

	if err := os.WriteFile(filepath.Join(unitDir, systemdServiceName), []byte(svc), 0644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(unitDir, systemdPathName), []byte(pth), 0644); err != nil {
		return "", err
	}

	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	if out, err := exec.Command("systemctl", "--user", "enable", "--now", systemdPathName).CombinedOutput(); err != nil {
		return fmt.Sprintf("Wrote systemd units in %s (systemctl enable warning: %v: %s)", unitDir, err, strings.TrimSpace(string(out))), nil
	}
	return fmt.Sprintf("Installed & enabled systemd --user watcher (%s)", systemdPathName), nil
}

func uninstallLinuxSystemdSchedule() (string, error) {
	_ = exec.Command("systemctl", "--user", "disable", "--now", systemdPathName).Run()
	home, _ := os.UserHomeDir()
	unitDir := filepath.Join(home, ".config", "systemd", "user")
	_ = os.Remove(filepath.Join(unitDir, systemdPathName))
	_ = os.Remove(filepath.Join(unitDir, systemdServiceName))
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return "Removed systemd --user auto-repair schedule", nil
}

func installDarwinLaunchdSchedule(exePath string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	agentDir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(agentDir, 0755); err != nil {
		return "", err
	}
	plistPath := filepath.Join(agentDir, launchdLabel+".plist")
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array><string>%s</string><string>patch</string><string>manager</string></array>
  <key>WatchPaths</key>
  <array><string>/Applications/Antigravity.app/Contents/Resources/bin</string></array>
</dict>
</plist>
`, launchdLabel, exePath)
	if err := os.WriteFile(plistPath, []byte(plist), 0644); err != nil {
		return "", err
	}
	_ = exec.Command("launchctl", "unload", plistPath).Run()
	_ = exec.Command("launchctl", "load", plistPath).Run()
	return fmt.Sprintf("Installed launchd WatchPaths agent (%s)", plistPath), nil
}

func uninstallDarwinLaunchdSchedule() (string, error) {
	home, _ := os.UserHomeDir()
	plistPath := filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
	_ = exec.Command("launchctl", "unload", plistPath).Run()
	_ = os.Remove(plistPath)
	return "Removed launchd auto-repair agent", nil
}

func installWindowsTaskSchedule(exePath string) (string, error) {
	cmd := exec.Command("schtasks", "/Create", "/F", "/SC", "MINUTE", "/MO", "15",
		"/TN", winTaskName, "/TR", fmt.Sprintf(`"%s" patch manager`, exePath))
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("schtasks failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return fmt.Sprintf("Installed Windows scheduled task (%s)", winTaskName), nil
}

func uninstallWindowsTaskSchedule() (string, error) {
	_ = exec.Command("schtasks", "/Delete", "/F", "/TN", winTaskName).Run()
	return "Removed Windows scheduled task", nil
}
