package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateSafeCleanPathRedlines(t *testing.T) {
	tmpHome := t.TempDir()

	blockedCases := []struct {
		name string
		path string
	}{
		{"root", "/"},
		{"system", "/System"},
		{"home", tmpHome},
		{"desktop", filepath.Join(tmpHome, "Desktop")},
		{"desktop file", filepath.Join(tmpHome, "Desktop", "report.pdf")},
		{"documents", filepath.Join(tmpHome, "Documents", "thesis.docx")},
		{"keychain", filepath.Join(tmpHome, "Library", "Keychains", "login.keychain-db")},
		{"cloudstorage", filepath.Join(tmpHome, "Library", "CloudStorage", "GoogleDrive-a", "foo")},
		{"notion cookies", filepath.Join(tmpHome, "Library", "Application Support", "Notion", "Partitions", "notion", "Cookies")},
		{"notion db", filepath.Join(tmpHome, "Library", "Application Support", "Notion", "notion.db")},
		{"notion local storage", filepath.Join(tmpHome, "Library", "Application Support", "Notion", "Local Storage", "leveldb")},
		{"chrome login data", filepath.Join(tmpHome, "Library", "Application Support", "Google", "Chrome", "Default", "Login Data")},
		{"chrome bookmarks", filepath.Join(tmpHome, "Library", "Application Support", "Google", "Chrome", "Default", "Bookmarks")},
		{"ssh keys", filepath.Join(tmpHome, ".ssh", "id_ed25519")},
		{"caches root", filepath.Join(tmpHome, "Library", "Caches")},
		{"app support root", filepath.Join(tmpHome, "Library", "Application Support")},
	}

	for _, tc := range blockedCases {
		t.Run("block_"+tc.name, func(t *testing.T) {
			ok, reason := ValidateSafeCleanPath(tc.path, tmpHome, nil)
			if ok {
				t.Fatalf("expected path %q to be BLOCKED, but it was allowed", tc.path)
			}
			if reason == "" {
				t.Fatalf("expected non-empty block reason for %q", tc.path)
			}
		})
	}

	allowedCases := []struct {
		name string
		path string
	}{
		{"notion partition cache", filepath.Join(tmpHome, "Library", "Application Support", "Notion", "Partitions", "notion", "Cache", "Cache_Data")},
		{"notion code cache", filepath.Join(tmpHome, "Library", "Application Support", "Notion", "Partitions", "notion", "Code Cache", "js")},
		{"app cache subdir", filepath.Join(tmpHome, "Library", "Caches", "com.example.app", "http-cache")},
		{"project node_modules", filepath.Join(tmpHome, "Projects", "demo", "node_modules")},
		{"downloads dmg", filepath.Join(tmpHome, "Downloads", "Installer-1.0.dmg")},
	}

	for _, tc := range allowedCases {
		t.Run("allow_"+tc.name, func(t *testing.T) {
			ok, reason := ValidateSafeCleanPath(tc.path, tmpHome, nil)
			if !ok {
				t.Fatalf("expected path %q to be ALLOWED, but blocked with: %s", tc.path, reason)
			}
		})
	}
}

func TestValidateSafeCleanPathSymlinkAndWhitelist(t *testing.T) {
	tmpHome := t.TempDir()
	docsDir := filepath.Join(tmpHome, "Documents")
	cacheDir := filepath.Join(tmpHome, "Library", "Caches", "evil-app")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(cacheDir, "escape")
	if err := os.Symlink(docsDir, link); err != nil {
		t.Fatal(err)
	}
	if ok, _ := ValidateSafeCleanPath(link, tmpHome, nil); ok {
		t.Fatalf("expected symlink %q to be BLOCKED", link)
	}

	// Whitelist protection
	wlTarget := filepath.Join(tmpHome, "Library", "Caches", "keep-me", "blob")
	if ok, reason := ValidateSafeCleanPath(wlTarget, tmpHome, []string{"~/Library/Caches/keep-me"}); ok || reason != "命中白名单保护" {
		t.Fatalf("expected whitelist block, got ok=%v reason=%q", ok, reason)
	}
}

func TestValidateSafeCleanPathParentSymlinkBypassBlocked(t *testing.T) {
	tmpHome := t.TempDir()
	cachesRoot := filepath.Join(tmpHome, "Library", "Caches")

	// Prepare sensitive targets inside tmpHome
	sshDir := filepath.Join(tmpHome, ".ssh")
	awsDir := filepath.Join(tmpHome, ".aws")
	msgDir := filepath.Join(tmpHome, "Library", "Messages")
	docsDir := filepath.Join(tmpHome, "Documents")
	keepDir := filepath.Join(cachesRoot, "keep-me")
	otherCache := filepath.Join(cachesRoot, "other-app")
	for _, d := range []string{sshDir, awsDir, msgDir, docsDir, keepDir, otherCache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(sshDir, "id_ed25519"), []byte("secret"), 0o600)
	_ = os.WriteFile(filepath.Join(awsDir, "config"), []byte("[default]\n"), 0o600)
	_ = os.WriteFile(filepath.Join(msgDir, "chat.db"), []byte("sqlite"), 0o600)
	_ = os.WriteFile(filepath.Join(docsDir, "nested.txt"), []byte("doc"), 0o644)
	_ = os.WriteFile(filepath.Join(keepDir, "blob"), []byte("keep"), 0o644)
	_ = os.WriteFile(filepath.Join(otherCache, "item.bin"), []byte("cache"), 0o644)

	links := map[string]string{
		"link-ssh":   sshDir,
		"link-aws":   awsDir,
		"link-msg":   msgDir,
		"link-docs":  docsDir,
		"link-keep":  keepDir,
		"link-other": otherCache,
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(cachesRoot, name)); err != nil {
			t.Fatal(err)
		}
	}

	bypassCases := []struct {
		name string
		path string
		wl   []string
	}{
		{"parent symlink to ~/.ssh existing file", filepath.Join(cachesRoot, "link-ssh", "id_ed25519"), nil},
		{"parent symlink to ~/.ssh nonexistent child", filepath.Join(cachesRoot, "link-ssh", "future_key"), nil},
		{"parent symlink to ~/.aws config", filepath.Join(cachesRoot, "link-aws", "config"), nil},
		{"parent symlink to ~/Library/Messages", filepath.Join(cachesRoot, "link-msg", "chat.db"), nil},
		{"grandparent symlink to ~/Documents", filepath.Join(cachesRoot, "link-docs", "sub", "nested.txt"), nil},
		{"parent symlink to whitelisted dir", filepath.Join(cachesRoot, "link-keep", "blob"), []string{"~/Library/Caches/keep-me"}},
		{"any user-space parent symlink inside caches", filepath.Join(cachesRoot, "link-other", "item.bin"), nil},
	}

	for _, tc := range bypassCases {
		t.Run(tc.name, func(t *testing.T) {
			if ok, reason := ValidateSafeCleanPath(tc.path, tmpHome, tc.wl); ok {
				t.Fatalf("expected parent symlink bypass %q to be BLOCKED, but was allowed", tc.path)
			} else if reason == "" {
				t.Fatalf("expected non-empty block reason for %q", tc.path)
			}
		})
	}

	// Sanity check: genuine non-symlink path inside macOS /var/folders temp home MUST still pass.
	legit := filepath.Join(otherCache, "item.bin")
	if ok, reason := ValidateSafeCleanPath(legit, tmpHome, nil); !ok {
		t.Fatalf("expected genuine cache path %q to be ALLOWED, but blocked: %s", legit, reason)
	}
}

func TestDetectRunningAppConflict(t *testing.T) {
	psDump := "/applications/notion.app/contents/macos/notion\n/applications/google chrome.app/contents/macos/google chrome\n"
	notionCache := "/Users/demo/Library/Application Support/Notion/Partitions/notion/Cache/Cache_Data"
	if got := DetectRunningAppConflict(notionCache, psDump); got != "Notion" {
		t.Fatalf("expected Notion conflict, got %q", got)
	}
	cursorCache := "/Users/demo/Library/Application Support/Cursor/GPUCache"
	if got := DetectRunningAppConflict(cursorCache, psDump); got != "" {
		t.Fatalf("expected no conflict for closed Cursor, got %q", got)
	}
}
