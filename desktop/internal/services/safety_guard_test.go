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
