package monitor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	MacLaunchAgentLabel = "com.agimaulana.ig-scraper.monitor"
	WinTaskName         = "IGCommentsScraperMonitor"
)

// SchedulerStatus reports OS user-level background runner registration state.
type SchedulerStatus struct {
	Platform         string `json:"platform"`
	Supported        bool   `json:"supported"`
	Registered       bool   `json:"registered"`
	HelperPath       string `json:"helper_path"`
	RegistrationPath string `json:"registration_path,omitempty"`
	IntervalMinutes  int    `json:"interval_minutes"`
	Note             string `json:"note"`
}

func macPlistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", MacLaunchAgentLabel+".plist")
}

// BuildMacLaunchAgentPlist generates a macOS 12+ compatible LaunchAgent plist XML for running `monitor run-due`.
func BuildMacLaunchAgentPlist(helperBinary string, intervalSeconds int, logDir string) string {
	if intervalSeconds < 300 {
		intervalSeconds = 900
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>monitor</string>
    <string>run-due</string>
  </array>
  <key>StartInterval</key>
  <integer>%d</integer>
  <key>RunAtLoad</key>
  <true/>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`, MacLaunchAgentLabel, helperBinary, intervalSeconds,
		filepath.Join(logDir, "monitor.stdout.log"),
		filepath.Join(logDir, "monitor.stderr.log"))
}

// ResolveHelperBinary locates the stable `discoursa` CLI binary alongside the app or in PATH.
func ResolveHelperBinary() string {
	candidates := []string{"discoursa", "ig-scraper"}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, base := range candidates {
			name := base
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			sibling := filepath.Join(dir, name)
			if st, serr := os.Stat(sibling); serr == nil && !st.IsDir() {
				return sibling
			}
		}
	}
	for _, base := range candidates {
		if p, err := exec.LookPath(base); err == nil {
			return p
		}
	}
	return "discoursa"
}

// GetSchedulerStatus inspects whether the OS user scheduler job is registered.
func GetSchedulerStatus() SchedulerStatus {
	helper := ResolveHelperBinary()
	st := SchedulerStatus{
		Platform:        runtime.GOOS,
		HelperPath:      helper,
		IntervalMinutes: 15,
		Note:            "Computer must be awake, signed in, and online for scheduled refreshes to run.",
	}
	switch runtime.GOOS {
	case "darwin":
		st.Supported = true
		p := macPlistPath()
		st.RegistrationPath = p
		if _, err := os.Stat(p); err == nil {
			st.Registered = true
		}
	case "windows":
		st.Supported = true
		st.RegistrationPath = WinTaskName
		if err := exec.Command("schtasks", "/Query", "/TN", WinTaskName).Run(); err == nil {
			st.Registered = true
		}
	default:
		st.Supported = false
		st.Note = "On Linux, run `discoursa monitor run-due` via cron or systemd user timer."
	}
	return st
}

// RegisterOSScheduler installs and enables the single per-user OS scheduler trigger.
func RegisterOSScheduler(helperPath string, intervalMinutes int) (SchedulerStatus, error) {
	if strings.TrimSpace(helperPath) == "" {
		helperPath = ResolveHelperBinary()
	}
	if intervalMinutes < 5 {
		intervalMinutes = 15
	}
	switch runtime.GOOS {
	case "darwin":
		plistPath := macPlistPath()
		if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
			return GetSchedulerStatus(), err
		}
		logDir := filepath.Join(filepath.Dir(plistPath), "..", "Logs", "ig-scraper")
		_ = os.MkdirAll(logDir, 0o755)
		content := BuildMacLaunchAgentPlist(helperPath, intervalMinutes*60, logDir)
		if err := os.WriteFile(plistPath, []byte(content), 0o644); err != nil {
			return GetSchedulerStatus(), err
		}
		// Unload any prior version first, then load (compatible across macOS 12+)
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		if out, err := exec.Command("launchctl", "load", "-w", plistPath).CombinedOutput(); err != nil {
			return GetSchedulerStatus(), fmt.Errorf("launchctl load failed (%s): %w", strings.TrimSpace(string(out)), err)
		}
		return GetSchedulerStatus(), nil

	case "windows":
		cmdLine := fmt.Sprintf(`"%s" monitor run-due`, helperPath)
		args := []string{"/Create", "/F", "/SC", "MINUTE", "/MO", fmt.Sprintf("%d", intervalMinutes), "/TN", WinTaskName, "/TR", cmdLine}
		if out, err := exec.Command("schtasks", args...).CombinedOutput(); err != nil {
			return GetSchedulerStatus(), fmt.Errorf("schtasks /Create failed (%s): %w", strings.TrimSpace(string(out)), err)
		}
		return GetSchedulerStatus(), nil

	default:
		return GetSchedulerStatus(), fmt.Errorf("automatic OS scheduler registration is supported on macOS and Windows; on %s run `discoursa monitor run-due` via cron", runtime.GOOS)
	}
}

// UnregisterOSScheduler cleanly disables and removes the OS scheduler trigger.
func UnregisterOSScheduler() (SchedulerStatus, error) {
	switch runtime.GOOS {
	case "darwin":
		plistPath := macPlistPath()
		_ = exec.Command("launchctl", "unload", "-w", plistPath).Run()
		if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
			return GetSchedulerStatus(), err
		}
		return GetSchedulerStatus(), nil

	case "windows":
		_ = exec.Command("schtasks", "/Delete", "/F", "/TN", WinTaskName).Run()
		return GetSchedulerStatus(), nil

	default:
		return GetSchedulerStatus(), nil
	}
}
