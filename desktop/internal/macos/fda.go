//go:build darwin

package macos

import (
	"os"
	"os/exec"
	"path/filepath"
)

// FDAStatus describes whether Aera has macOS Full Disk Access.
type FDAStatus struct {
	Granted       bool     `json:"granted"`
	CheckedPaths  []string `json:"checked_paths"`
	GrantedPaths  []string `json:"granted_paths,omitempty"`
	DeniedPaths   []string `json:"denied_paths"`
	SettingsURL   string   `json:"settings_url"`
	AppBundlePath string   `json:"app_bundle_path,omitempty"`
}

const fdaSettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"

// CheckFullDiskAccess performs a strictly read-only probe against canonical macOS TCC
// Full-Disk-Access-only targets. Without FDA, macOS denies EVERY target with EPERM;
// on newer macOS (15+/26/27), individual directories like Mail/Cookies may carry extra
// Data Vault restrictions, so succeeding on ANY canonical FDA-only target confirms FDA.
func CheckFullDiskAccess() FDAStatus {
	home, _ := os.UserHomeDir()
	// Canonical FDA-only probes: ALL fail with EPERM unless Full Disk Access is granted.
	candidates := []string{
		"/Library/Application Support/com.apple.TCC/TCC.db",
		filepath.Join(home, "Library", "Safari", "Bookmarks.plist"),
		filepath.Join(home, "Library", "Safari"),
		filepath.Join(home, "Library", "Messages"),
		filepath.Join(home, "Library", "Mail"),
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
		checked++
		status.CheckedPaths = append(status.CheckedPaths, p)

		f, openErr := os.Open(p)
		if openErr != nil {
			status.DeniedPaths = append(status.DeniedPaths, p)
			continue
		}
		if info.IsDir() {
			_, readErr := f.Readdirnames(1)
			_ = f.Close()
			if readErr != nil && os.IsPermission(readErr) {
				status.DeniedPaths = append(status.DeniedPaths, p)
				continue
			}
		} else {
			var buf [16]byte
			_, readErr := f.Read(buf[:])
			_ = f.Close()
			if readErr != nil && os.IsPermission(readErr) {
				status.DeniedPaths = append(status.DeniedPaths, p)
				continue
			}
		}

		readable++
		status.GrantedPaths = append(status.GrantedPaths, p)
	}

	// If no TCC-protected path existed at all on a clean user profile, treat as granted.
	if checked == 0 {
		status.Granted = true
		return status
	}
	// Succeeding on any FDA-exclusive TCC target proves Full Disk Access is active.
	status.Granted = readable > 0
	return status
}

// OpenFullDiskAccessSettings opens System Settings straight to the Full Disk Access pane.
func OpenFullDiskAccessSettings() error {
	return exec.Command("/usr/bin/open", fdaSettingsURL).Start()
}
