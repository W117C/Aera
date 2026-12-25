package services

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CleanPrecheckResult gives the user an exact, zero-disk-write safety report before executing cleanup.
type CleanPrecheckResult struct {
	SafeCount      int      `json:"safe_count"`
	SafeBytes      int64    `json:"safe_bytes"`
	SkippedRunning int      `json:"skipped_running"`
	RunningApps    []string `json:"running_apps"`
	BlockedSafe    int      `json:"blocked_safe"`
	BlockedReasons []string `json:"blocked_reasons"`
	SudoCount      int      `json:"sudo_count"`
	WhitelistSkip  int      `json:"whitelist_skip"`
}

type runningAppRule struct {
	displayName   string
	pathTokens    []string // lowercase substrings in target cache path
	processTokens []string // lowercase substrings in `ps` comm/args
}

// Active application cache locks: if an app is currently open, Aera skips mutating its
// live Chromium/Electron/SQLite cache directories to avoid corruption or sudden crashes.
var runningAppRules = []runningAppRule{
	{
		displayName:   "Notion",
		pathTokens:    []string{"/application support/notion/", "/caches/notion.id", "/caches/com.notion."},
		processTokens: []string{"/notion.app/", "notion helper"},
	},
	{
		displayName:   "Google Chrome",
		pathTokens:    []string{"/google/chrome/", "/caches/com.google.chrome"},
		processTokens: []string{"/google chrome.app/"},
	},
	{
		displayName:   "Safari",
		pathTokens:    []string{"/caches/com.apple.safari", "/safari/"},
		processTokens: []string{"/safari.app/"},
	},
	{
		displayName:   "Arc",
		pathTokens:    []string{"/caches/company.thebrowser.browser", "/application support/arc/"},
		processTokens: []string{"/arc.app/"},
	},
	{
		displayName:   "Brave",
		pathTokens:    []string{"/bravesoftware/brave-browser/", "/caches/com.brave.browser"},
		processTokens: []string{"/brave browser.app/"},
	},
	{
		displayName:   "Microsoft Edge",
		pathTokens:    []string{"/microsoft edge/", "/caches/com.microsoft.edgemac"},
		processTokens: []string{"/microsoft edge.app/"},
	},
	{
		displayName:   "Firefox",
		pathTokens:    []string{"/caches/firefox/", "/caches/org.mozilla.firefox", "/mozilla/firefox/"},
		processTokens: []string{"/firefox.app/"},
	},
	{
		displayName:   "Cursor",
		pathTokens:    []string{"/application support/cursor/", "/caches/com.todesktop.230313mzl4w4u92"},
		processTokens: []string{"/cursor.app/"},
	},
	{
		displayName:   "VS Code",
		pathTokens:    []string{"/application support/code/", "/caches/com.microsoft.vscode"},
		processTokens: []string{"/visual studio code.app/"},
	},
	{
		displayName:   "微信 (WeChat)",
		pathTokens:    []string{"com.tencent.xinwechat"},
		processTokens: []string{"/wechat.app/"},
	},
	{
		displayName:   "企业微信 (WeCom)",
		pathTokens:    []string{"com.tencent.weworkmac"},
		processTokens: []string{"/企业微信.app/", "/wecom.app/"},
	},
	{
		displayName:   "飞书 / Lark",
		pathTokens:    []string{"/application support/lark", "/application support/feishu", "com.electron.lark"},
		processTokens: []string{"/lark.app/", "/feishu.app/"},
	},
	{
		displayName:   "Slack",
		pathTokens:    []string{"/application support/slack/", "com.tinyspeck.slackmacgap"},
		processTokens: []string{"/slack.app/"},
	},
	{
		displayName:   "Discord",
		pathTokens:    []string{"/application support/discord/", "com.hnc.discord"},
		processTokens: []string{"/discord.app/"},
	},
	{
		displayName:   "Telegram",
		pathTokens:    []string{"ru.keepcoder.telegram", "/telegram desktop/"},
		processTokens: []string{"/telegram.app/"},
	},
	{
		displayName:   "Xcode",
		pathTokens:    []string{"/developer/xcode/", "com.apple.dt.xcode"},
		processTokens: []string{"/xcode.app/"},
	},
	{
		displayName:   "Claude",
		pathTokens:    []string{"/application support/claude/", "com.anthropic.claudefordesktop"},
		processTokens: []string{"/claude.app/"},
	},
	{
		displayName:   "Obsidian",
		pathTokens:    []string{"/application support/obsidian/"},
		processTokens: []string{"/obsidian.app/"},
	},
	{
		displayName:   "Spotify",
		pathTokens:    []string{"/caches/com.spotify.client", "/application support/spotify/"},
		processTokens: []string{"/spotify.app/"},
	},
}

// Sensitive filenames / path segments that Aera's Go gatekeeper ALWAYS refuses to touch,
// regardless of what any upstream script emits.
var forbiddenPathSegments = []string{
	"/library/keychains",
	"/library/cloudstorage",
	"/library/mobile documents",
	"/library/mail",
	"/library/messages",
	"/library/calendars",
	"/library/contacts",
	"/library/cookies",
	"/.ssh",
	"/.gnupg",
	"/.aws",
	"/.kube",
}

var forbiddenPathSubstrings = []string{
	".photoslibrary",
}

var forbiddenBaseNames = map[string]bool{
	"cookies":         true,
	"cookies-journal": true,
	"login data":      true,
	"web data":        true,
	"bookmarks":       true,
	"bookmarks.plist": true,
	"history":         true,
	"local storage":   true,
	"session storage": true,
	"indexeddb":       true,
	"notion.db":       true,
	"preferences":     true,
	"local state":     true,
	"accounts":        true,
	"credentials":     true,
	"keychain":        true,
	"keychains":       true,
	".env":            true,
}

// ValidateSafeCleanPath executes Aera's independent 5-gate Go safety verification on a path.
// It checks: absolute cleanliness, direct & ancestor symlink rejection, canonical real-path resolution,
// hardcoded system/user redlines, app credential/DB/cookie protection, and shared Mole whitelist patterns.
func ValidateSafeCleanPath(rawPath, homeDir string, whitelistPatterns []string) (bool, string) {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return false, "空路径"
	}
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	homeClean := ""
	if homeDir != "" {
		homeClean = filepath.Clean(homeDir)
	}
	if p == "~" {
		p = homeClean
	} else if strings.HasPrefix(p, "~/") && homeClean != "" {
		p = filepath.Join(homeClean, p[2:])
	}
	clean := filepath.Clean(p)
	if !filepath.IsAbs(clean) || strings.Contains(clean, "..") {
		return false, "非法的相对路径"
	}

	// Gate 1 (Lexical): Run all redline & whitelist checks on the lexical path first.
	if ok, reason := validateNormalizedCleanPath(clean, homeClean, whitelistPatterns); !ok {
		return false, reason
	}

	// Gate 2 (Symlink & Ancestor Escape Protection):
	// 2a. Direct symlink leaf is always refused.
	if info, err := os.Lstat(clean); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false, "拒绝处理符号链接以防路径逃逸"
	}
	// 2b. Walk every ancestor directory; reject any user-space symlink parent component
	// (only canonical macOS OS root aliases /var, /tmp, /etc -> /private/* are allowed).
	if symAncestor, found := findNonOSSymlinkAncestor(clean); found {
		return false, fmt.Sprintf("路径包含符号链接父目录（%s），拒绝清理以防路径逃逸", filepath.Base(symAncestor))
	}
	// 2c. Resolve the longest existing ancestor through EvalSymlinks (works even if the leaf does
	// not exist yet) and re-run EVERY redline + whitelist rule against the canonical real path.
	resolvedPath := resolveLongestExisting(clean)
	resolvedHome := resolveLongestExisting(homeClean)
	if resolvedPath != clean || resolvedHome != homeClean {
		if ok, reason := validateNormalizedCleanPath(resolvedPath, resolvedHome, whitelistPatterns); !ok {
			return false, "真实目标路径命中安全保护：" + reason
		}
	}

	return true, ""
}

// findNonOSSymlinkAncestor walks every ancestor prefix of clean from root to parent and returns
// the first symlink component that is not one of macOS's standard /var, /tmp, /etc root aliases.
func findNonOSSymlinkAncestor(clean string) (string, bool) {
	parent := filepath.Dir(clean)
	if parent == "/" || parent == "." || parent == "" {
		return "", false
	}
	parts := strings.Split(strings.TrimPrefix(parent, "/"), "/")
	cur := ""
	for _, seg := range parts {
		if seg == "" {
			continue
		}
		cur += "/" + seg
		if cur == "/var" || cur == "/tmp" || cur == "/etc" {
			continue
		}
		if info, err := os.Lstat(cur); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return cur, true
		}
	}
	return "", false
}

// resolveLongestExisting resolves symlinks on the deepest existing ancestor of p and re-attaches
// any trailing non-existent segments so symlinked parents are caught even for not-yet-existing leaves.
func resolveLongestExisting(p string) string {
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}
	var tail []string
	cur := clean
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Clean(filepath.Join(parts...))
		}
	}
}

func hasPathSegment(lowPath, seg string) bool {
	return strings.HasSuffix(lowPath, seg) || strings.Contains(lowPath, seg+"/")
}

func validateNormalizedCleanPath(clean, homeClean string, whitelistPatterns []string) (bool, string) {
	// Gate 1: Hardcoded system & user root redlines (never delete root/user personal roots).
	exactForbidden := map[string]bool{
		"/":             true,
		"/System":       true,
		"/usr":          true,
		"/bin":          true,
		"/sbin":         true,
		"/etc":          true,
		"/private":      true,
		"/private/etc":  true,
		"/private/var":  true,
		"/var":          true,
		"/Applications": true,
		"/Users":        true,
		"/Library":      true,
	}
	if homeClean != "" {
		exactForbidden[homeClean] = true
		exactForbidden[filepath.Join(homeClean, "Desktop")] = true
		exactForbidden[filepath.Join(homeClean, "Documents")] = true
		exactForbidden[filepath.Join(homeClean, "Downloads")] = true
		exactForbidden[filepath.Join(homeClean, "Pictures")] = true
		exactForbidden[filepath.Join(homeClean, "Movies")] = true
		exactForbidden[filepath.Join(homeClean, "Music")] = true
		exactForbidden[filepath.Join(homeClean, "Library")] = true
		exactForbidden[filepath.Join(homeClean, "Library", "Application Support")] = true
		exactForbidden[filepath.Join(homeClean, "Library", "Caches")] = true
		exactForbidden[filepath.Join(homeClean, "Library", "Preferences")] = true
		exactForbidden[filepath.Join(homeClean, "Library", "Containers")] = true
		exactForbidden[filepath.Join(homeClean, "Library", "Group Containers")] = true
	}
	if exactForbidden[clean] {
		return false, "系统或用户根目录红线保护"
	}

	// Gate 3: Sensitive subpath & credential/DB filename redlines.
	low := strings.ToLower(clean)
	for _, seg := range forbiddenPathSegments {
		if hasPathSegment(low, seg) {
			return false, "命中敏感数据红线（钥匙串/密钥/网盘/个人库）"
		}
	}
	for _, sub := range forbiddenPathSubstrings {
		if strings.Contains(low, sub) {
			return false, "命中敏感数据红线（照片图库）"
		}
	}
	if homeClean != "" {
		hLow := strings.ToLower(homeClean)
		for _, personal := range []string{"/desktop/", "/documents/", "/pictures/", "/movies/", "/music/"} {
			if strings.HasPrefix(low, hLow+personal) {
				return false, "命中个人文件目录红线"
			}
		}
	}

	base := strings.ToLower(filepath.Base(clean))
	if forbiddenBaseNames[base] || strings.HasSuffix(base, ".keychain") || strings.HasSuffix(base, ".keychain-db") {
		return false, "命中应用凭证/数据库保护（" + filepath.Base(clean) + "）"
	}
	// Also refuse traversing directly inside Local Storage / IndexedDB / Session Storage / Cookies
	for _, sub := range []string{"/local storage/", "/session storage/", "/indexeddb/", "/cookies/"} {
		if strings.Contains(low, sub) {
			return false, "命中应用登录态与存储目录保护"
		}
	}

	// Gate 4: Shared ~/.config/mole/whitelist double-check (both lexical and resolved patterns).
	if matchesWhitelist(clean, homeClean, whitelistPatterns) {
		return false, "命中白名单保护"
	}

	return true, ""
}

func matchesWhitelist(cleanPath, homeDir string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	for _, raw := range patterns {
		pat := strings.TrimSpace(raw)
		if pat == "" || strings.HasPrefix(pat, "#") {
			continue
		}
		if pat == "~" && homeDir != "" {
			pat = homeDir
		} else if strings.HasPrefix(pat, "~/") && homeDir != "" {
			pat = filepath.Join(homeDir, pat[2:])
		}
		pat = filepath.Clean(pat)
		candidates := []string{pat}
		if rp := resolveLongestExisting(pat); rp != "" && rp != pat {
			candidates = append(candidates, rp)
		}
		for _, c := range candidates {
			if cleanPath == c || strings.HasPrefix(cleanPath, c+"/") {
				return true
			}
			if matched, err := filepath.Match(c, cleanPath); err == nil && matched {
				return true
			}
		}
		if strings.HasSuffix(pat, "/*") {
			prefix := strings.TrimSuffix(pat, "/*")
			if cleanPath == prefix || strings.HasPrefix(cleanPath, prefix+"/") {
				return true
			}
		}
	}
	return false
}

// SnapshotRunningProcesses returns lowercased active command lines on macOS (~5ms).
func SnapshotRunningProcesses() string {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/ps", "-Axo", "command=").Output()
	if err != nil {
		return ""
	}
	return strings.ToLower(string(out))
}

// DetectRunningAppConflict checks if targetPath belongs to a currently running desktop app.
func DetectRunningAppConflict(targetPath, runningProcDump string) string {
	if targetPath == "" || runningProcDump == "" {
		return ""
	}
	low := strings.ToLower(targetPath)
	for _, rule := range runningAppRules {
		pathHit := false
		for _, pt := range rule.pathTokens {
			if strings.Contains(low, pt) {
				pathHit = true
				break
			}
		}
		if !pathHit {
			continue
		}
		for _, procTok := range rule.processTokens {
			if strings.Contains(runningProcDump, procTok) {
				return rule.displayName
			}
		}
	}
	return ""
}

// PrecheckCleanItems runs all 5 safety gates + running-app detection across selected items without modifying disk.
func PrecheckCleanItems(items []CleanItem, homeDir string, whitelistPatterns []string, runningProcDump string) (
	res CleanPrecheckResult,
	safeUserItems []CleanItem,
	safeSudoItems []CleanItem,
) {
	runningSet := make(map[string]bool)
	reasonSet := make(map[string]bool)

	for _, item := range items {
		ok, reason := ValidateSafeCleanPath(item.Path, homeDir, whitelistPatterns)
		if !ok {
			if reason == "命中白名单保护" {
				res.WhitelistSkip++
			} else {
				res.BlockedSafe++
				if !reasonSet[reason] && len(res.BlockedReasons) < 6 {
					reasonSet[reason] = true
					res.BlockedReasons = append(res.BlockedReasons, reason)
				}
			}
			continue
		}

		if appName := DetectRunningAppConflict(item.Path, runningProcDump); appName != "" {
			res.SkippedRunning++
			runningSet[appName] = true
			continue
		}

		if item.RequiresSudo {
			res.SudoCount++
			safeSudoItems = append(safeSudoItems, item)
		} else {
			safeUserItems = append(safeUserItems, item)
		}
		res.SafeCount++
		if !item.CoveredBySize() && item.SizeKnown && item.SizeBytes > 0 {
			res.SafeBytes += item.SizeBytes
		}
	}

	for name := range runningSet {
		res.RunningApps = append(res.RunningApps, name)
	}
	sort.Strings(res.RunningApps)
	return res, safeUserItems, safeSudoItems
}

func (c CleanItem) CoveredBySize() bool {
	return c.CoveredBy != ""
}

// AppendSafeCleanOpLog writes a standard Mole-compatible audit line into ~/.config/mole/operations.log
// so Aera's History page and AeraMenu lifetime stats track Trash-mode cleanups seamlessly.
func AppendSafeCleanOpLog(mode string, cleanedCount int, freedBytes int64) {
	if cleanedCount <= 0 {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	logDir := filepath.Join(home, ".config", "mole")
	_ = os.MkdirAll(logDir, 0o755)
	logPath := filepath.Join(logDir, "operations.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	ts := time.Now().Format("2006-01-02 15:04:05")
	sizeStr := formatOpLogBytes(freedBytes)
	line := fmt.Sprintf("[%s] [%s] SUMMARY items=%d freed=%s\n", ts, mode, cleanedCount, sizeStr)
	_, _ = f.WriteString(line)
}

func formatOpLogBytes(b int64) string {
	if b <= 0 {
		return "0B"
	}
	switch {
	case b >= 1_000_000_000:
		return fmt.Sprintf("%.2fGB", float64(b)/1e9)
	case b >= 1_000_000:
		return fmt.Sprintf("%.1fMB", float64(b)/1e6)
	case b >= 1_000:
		return fmt.Sprintf("%.0fKB", float64(b)/1e3)
	default:
		return fmt.Sprintf("%dB", b)
	}
}
