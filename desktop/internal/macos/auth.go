//go:build darwin

package macos

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

var sudoTicketRequested atomic.Bool

// HasSudoSession checks non-interactively whether a valid sudo credential ticket exists.
func HasSudoSession(ctx context.Context) bool {
	if os.Getenv("MOLE_TEST_NO_AUTH") == "1" || os.Getenv("AERA_TEST_NO_AUTH") == "1" {
		return false
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/sudo", "-n", "true")
	return cmd.Run() == nil
}

// EnsureSudoSession requests macOS administrator authorization via a temporary
// SUDO_ASKPASS dialog so that Mole scripts still run as the regular non-root user
// while having an authorized sudo ticket for their narrow privileged steps.
// Returns (true, nil) when authorized, (false, nil) when the user cancels, or an error.
func EnsureSudoSession(ctx context.Context, reason string) (bool, error) {
	if os.Getenv("MOLE_TEST_NO_AUTH") == "1" || os.Getenv("AERA_TEST_NO_AUTH") == "1" {
		return false, nil
	}
	if HasSudoSession(ctx) {
		return true, nil
	}

	if strings.TrimSpace(reason) == "" {
		reason = "Aera needs administrator permission to clean protected system items."
	}

	// Sanitize prompt text so it cannot break AppleScript string literal quoting.
	safeReason := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "\r", " ").Replace(reason)

	askpassFile, err := os.CreateTemp("", "aera-askpass-*.sh")
	if err != nil {
		return false, fmt.Errorf("create askpass helper: %w", err)
	}
	askpassPath := askpassFile.Name()
	defer func() {
		_ = os.Remove(askpassPath)
	}()

	script := fmt.Sprintf(`#!/bin/sh
/usr/bin/osascript -e 'display dialog "%s" with title "Aera 管理员授权（本次会话仅需一次）" default answer "" with hidden answer buttons {"取消", "授权"} default button "授权" with icon caution' -e 'text returned of result' 2>/dev/null
`, safeReason)

	if err := askpassFile.Chmod(0o700); err != nil {
		_ = askpassFile.Close()
		return false, err
	}
	if _, err := askpassFile.WriteString(script); err != nil {
		_ = askpassFile.Close()
		return false, err
	}
	if err := askpassFile.Close(); err != nil {
		return false, err
	}

	sudoTicketRequested.Store(true)
	cmd := exec.CommandContext(ctx, "/usr/bin/sudo", "-A", "-v")
	cmd.Env = append(os.Environ(), "SUDO_ASKPASS="+askpassPath)
	if err := cmd.Run(); err != nil {
		// User clicked Cancel or entered an invalid password.
		return false, nil
	}
	return true, nil
}

// RevokeSudoSession clears the cached sudo timestamp immediately after a privileged task ends.
func RevokeSudoSession() {
	if os.Getenv("MOLE_TEST_NO_AUTH") == "1" || os.Getenv("AERA_TEST_NO_AUTH") == "1" {
		return
	}
	if !sudoTicketRequested.Swap(false) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	_ = exec.CommandContext(ctx, "/usr/bin/sudo", "-k").Run()
}
