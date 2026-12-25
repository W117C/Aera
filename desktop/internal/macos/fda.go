//go:build darwin

package macos

import (
	"os"
	"os/exec"
	"path/filepath"
)

// FDAStatus describes whether Aera appears to have macOS Full Disk Access.
type FDAStatus struct {
	Granted       bool     `json:"granted"`
	CheckedPaths  []string `json:"checked_paths"`
	DeniedPaths   []string `json:"denied_paths"`
	SettingsURL   string   `json:"settings_url"`
	AppBundlePath string   `json:"app_bundle_path,omitempty"`
}

const fdaSettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"

// CheckFullDiskAccess performs a strictly read-only probe of standard TCC-protected
// directories to determine whether Full Disk Access is granted.
func CheckFullDiskAccess() FDAStatus {
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, "Library", "Mail"),
		filepath.Join(home, "Library", "Safari"),
		filepath.Join(home, "Library", "Messages"),
		filepath.Join(home, "Library", "Cookies"),
		filepath.Join(home, "Library", "Application Support", "com.apple.TCC"),
	}

	status := FDAStatus{
		SettingsURL: fdaSettingsURL,
	}
	if exe, err := os.Executable(); err == nil {
		status.AppBundlePath = exe
	}

	checked := 0
	readable := 0
	for _, p := range candidates {
		info, err := os.Stat(p)
		if err != nil {
			if os.IsPermission(err) {
				checked++
				status.CheckedPaths = append(status.CheckedPaths, p)
				status.DeniedPaths = append(status.DeniedPaths, p)
			}
			continue
		}
		if !info.IsDir() {
			continue
		}
		checked++
		status.CheckedPaths = append(status.CheckedPaths, p)
		f, openErr := os.Open(p)
		if openErr != nil {
			status.DeniedPaths = append(status.DeniedPaths, p)
			continue
		}
		_, readErr := f.Readdirnames(1)
		_ = f.Close()
		if readErr != nil && os.IsPermission(readErr) {
			status.DeniedPaths = append(status.DeniedPaths, p)
			continue
		}
		readable++
	}

	// If no TCC-protected path existed at all on a clean user profile, treat as granted.
	if checked == 0 {
		status.Granted = true
		return status
	}
	status.Granted = len(status.DeniedPaths) == 0 && readable > 0
	return status
}

// OpenFullDiskAccessSettings opens System Settings straight to the Full Disk Access pane.
func OpenFullDiskAccessSettings() error {
	return exec.Command("/usr/bin/open", fdaSettingsURL).Start()
}
