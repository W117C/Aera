//go:build darwin

package macos

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// RevealInFinder highlights a file or directory in macOS Finder.
func RevealInFinder(target string) error {
	cleaned := expandHome(target)
	if cleaned == "" {
		return fmt.Errorf("empty path")
	}
	if _, err := os.Lstat(cleaned); err != nil {
		return err
	}
	return exec.Command("/usr/bin/open", "-R", cleaned).Start()
}

// OpenPath opens a file, directory, or app with macOS default handler.
func OpenPath(target string) error {
	cleaned := expandHome(target)
	if cleaned == "" {
		return fmt.Errorf("empty path")
	}
	return exec.Command("/usr/bin/open", cleaned).Start()
}

// OpenURL opens an http/https/systempreferences URL in macOS.
func OpenURL(rawURL string) error {
	if !strings.HasPrefix(rawURL, "https://") &&
		!strings.HasPrefix(rawURL, "http://") &&
		!strings.HasPrefix(rawURL, "x-apple.systempreferences:") {
		return fmt.Errorf("unsupported url scheme")
	}
	return exec.Command("/usr/bin/open", rawURL).Start()
}

// OpenTrash opens the current user's macOS Finder Trash window so users can review or Put Back trashed items.
func OpenTrash() error {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return fmt.Errorf("cannot locate home directory")
	}
	return exec.Command("/usr/bin/open", filepath.Join(home, ".Trash")).Run()
}

func expandHome(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	if trimmed == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
	}
	if strings.HasPrefix(trimmed, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, trimmed[2:])
		}
	}
	return filepath.Clean(trimmed)
}
