//go:build darwin

package macos

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	watchdogLabel = "io.aera.watchdog"
)

// FindMainAppBundle locates Aera.app containing the current binary (or fallback build/Applications paths).
func FindMainAppBundle() string {
	if exe, err := os.Executable(); err == nil {
		// e.g. .../Aera.app/Contents/MacOS/Aera  OR  .../Aera.app/Contents/Helpers/AeraMenu.app/Contents/MacOS/aera-menubar
		cur := exe
		for i := 0; i < 8; i++ {
			cur = filepath.Dir(cur)
			if strings.HasSuffix(cur, "/Aera.app") || filepath.Base(cur) == "Aera.app" {
				return cur
			}
		}
	}
	for _, cand := range []string{
		"/Applications/Aera.app",
		filepath.Join(os.Getenv("HOME"), "Applications", "Aera.app"),
	} {
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand
		}
	}
	return ""
}

// FindMenuBarHelperApp locates the standalone ultra-light AeraMenu.app helper bundle.
func FindMenuBarHelperApp() string {
	if mainApp := FindMainAppBundle(); mainApp != "" {
		cand := filepath.Join(mainApp, "Contents", "Helpers", "AeraMenu.app")
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand
		}
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "AeraMenu.app")
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand
		}
	}
	return ""
}

// FindCoreEngineBinary locates aera-core bundled inside Aera.app/Contents/MacOS/aera-core.
func FindCoreEngineBinary() string {
	if mainApp := FindMainAppBundle(); mainApp != "" {
		cand := filepath.Join(mainApp, "Contents", "MacOS", "aera-core")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "aera-core")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	return ""
}

// SyncMenuBarHelper starts, reloads (via SIGHUP), or stops the standalone ultra-light AeraMenu.app helper.
// Because AeraMenu runs as a separate WebView-free process (~12-18 MB RSS), closing the main Aera window
// frees 100% of Wails/WebKit RAM while keeping the menu bar popover alive when enabled.
func SyncMenuBarHelper(enabled bool) error {
	if !enabled {
		_ = exec.Command("/usr/bin/pkill", "-x", "aera-menubar").Run()
		return nil
	}

	// If already running, send SIGHUP so it immediately reloads preferences.json (e.g. show_metrics toggle)
	if exec.Command("/usr/bin/pgrep", "-x", "aera-menubar").Run() == nil {
		_ = exec.Command("/usr/bin/pkill", "-HUP", "-x", "aera-menubar").Run()
		return nil
	}

	helperApp := FindMenuBarHelperApp()
	if helperApp == "" {
		return fmt.Errorf("未找到独立顶栏助手 AeraMenu.app")
	}
	// Launch in background without stealing focus (-g)
	return exec.Command("/usr/bin/open", "-g", "-a", helperApp).Run()
}

// LaunchMainApp opens or activates Aera.app, optionally asking it to navigate directly to a route (e.g. "clean").
func LaunchMainApp(route string) error {
	mainApp := FindMainAppBundle()
	if mainApp == "" {
		return fmt.Errorf("未找到 Aera.app 主程序")
	}
	if route != "" {
		// Persist a one-shot launch route handoff so both cold-start and warm activation pick it up cleanly
		home, _ := os.UserHomeDir()
		if home != "" {
			dir := filepath.Join(home, "Library", "Application Support", "Aera")
			_ = os.MkdirAll(dir, 0o755)
			_ = os.WriteFile(filepath.Join(dir, "launch_route.txt"), []byte(route), 0o644)
		}
	}
	return exec.Command("/usr/bin/open", "-a", mainApp).Run()
}

// ConsumeLaunchRoute reads and clears any one-shot launch route requested by AeraMenu.
func ConsumeLaunchRoute() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		return ""
	}
	p := filepath.Join(home, "Library", "Application Support", "Aera", "launch_route.txt")
	raw, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	_ = os.Remove(p)
	return strings.TrimSpace(string(raw))
}

func watchdogPlistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", watchdogLabel+".plist")
}

// SyncWatchdogAgent installs or removes Aera's zero-resident macOS launchd scheduled checkup agent.
// When enabled, launchd runs `aera-core --watchdog` periodically and exits immediately (0 MB idle RAM).
func SyncWatchdogAgent(enabled bool, intervalHours int, minFreeGB int) error {
	plistPath := watchdogPlistPath()
	uid := strconv.Itoa(os.Getuid())
	guiDomain := "gui/" + uid

	// Always bootout existing registration cleanly first
	_ = exec.Command("/bin/launchctl", "bootout", guiDomain, plistPath).Run()

	if !enabled {
		_ = os.Remove(plistPath)
		return nil
	}

	coreBin := FindCoreEngineBinary()
	if coreBin == "" {
		return fmt.Errorf("未找到 aera-core 引擎，无法注册定时巡检")
	}

	if intervalHours <= 0 {
		intervalHours = 6
	}
	if minFreeGB < 5 {
		minFreeGB = 15
	}
	intervalSec := intervalHours * 3600

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>--watchdog</string>
		<string>--min-free-gb</string>
		<string>%d</string>
	</array>
	<key>StartInterval</key>
	<integer>%d</integer>
	<key>RunAtLoad</key>
	<false/>
	<key>LowPriorityIO</key>
	<true/>
	<key>ProcessType</key>
	<string>Background</string>
</dict>
</plist>
`, watchdogLabel, coreBin, minFreeGB, intervalSec)

	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		return err
	}
	out, err := exec.Command("/bin/launchctl", "bootstrap", guiDomain, plistPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl bootstrap 失败: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RunWatchdogCheckNow invokes `aera-core --watchdog --verbose` once on demand for user testing.
func RunWatchdogCheckNow(minFreeGB int) (string, error) {
	coreBin := FindCoreEngineBinary()
	if coreBin == "" {
		return "", fmt.Errorf("未找到 aera-core 引擎")
	}
	if minFreeGB < 5 {
		minFreeGB = 15
	}
	out, err := exec.Command(coreBin, "--watchdog", "--min-free-gb", strconv.Itoa(minFreeGB), "--verbose").CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
