package services

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aera-app/aera/desktop/internal/macos"
)

// CleanAppGroup is Level 2 in the 3-tier scan tree (Category -> App/Project -> File paths).
type CleanAppGroup struct {
	ID           string      `json:"id"`
	NameZH       string      `json:"name_zh"`
	NameEN       string      `json:"name_en"`
	BundlePath   string      `json:"bundle_path,omitempty"`
	IconDataURL  string      `json:"icon_data_url,omitempty"`
	Source       string      `json:"source"` // "clean" | "purge" | "installer"
	Badge        string      `json:"badge,omitempty"`
	TotalBytes   int64       `json:"total_bytes"`
	ItemCount    int         `json:"item_count"`
	RequiresSudo bool        `json:"requires_sudo"`
	Items        []CleanItem `json:"items"`
}

// UnifiedCategory is Level 1 in the 3-tier scan tree (8 clear user-facing categories).
type UnifiedCategory struct {
	ID           string          `json:"id"` // system | ai | dev | comm | browser | apps | installer | other
	NameZH       string          `json:"name_zh"`
	NameEN       string          `json:"name_en"`
	DescZH       string          `json:"desc_zh"`
	DescEN       string          `json:"desc_en"`
	Risk         string          `json:"risk"` // "safe" | "rebuild" | "review" | "admin"
	TotalBytes   int64           `json:"total_bytes"`
	ItemCount    int             `json:"item_count"`
	RequiresSudo bool            `json:"requires_sudo"`
	Apps         []CleanAppGroup `json:"apps"`
}

type categoryMeta struct {
	ID     string
	NameZH string
	NameEN string
	DescZH string
	DescEN string
	Risk   string
}

var categoryDefs = map[string]categoryMeta{
	"system": {
		ID:     "system",
		NameZH: "系统数据",
		NameEN: "System Data",
		DescZH: "系统缓存、崩溃日志、更新残留与废纸篓",
		DescEN: "System caches, crash logs, update leftovers & Trash",
		Risk:   "safe",
	},
	"ai": {
		ID:     "ai",
		NameZH: "AI 工具",
		NameEN: "AI Tools",
		DescZH: "AI 桌面端与编程助手的可重建缓存，不删对话与模型",
		DescEN: "Rebuildable caches for AI apps & coding agents",
		Risk:   "safe",
	},
	"dev": {
		ID:     "dev",
		NameZH: "开发工具",
		NameEN: "Developer Tools",
		DescZH: "包管理器、IDE 缓存与可重新构建的项目产物",
		DescEN: "Package caches, IDE caches & rebuildable build artifacts",
		Risk:   "rebuild",
	},
	"comm": {
		ID:     "comm",
		NameZH: "通讯工具",
		NameEN: "Communication",
		DescZH: "聊天协作软件的网页与临时缓存，保留聊天记录",
		DescEN: "Web & temporary media caches; chat history stays intact",
		Risk:   "safe",
	},
	"browser": {
		ID:     "browser",
		NameZH: "浏览器",
		NameEN: "Browsers",
		DescZH: "网页图片与脚本缓存，保留书签与登录状态",
		DescEN: "Web asset & script caches; bookmarks & logins stay safe",
		Risk:   "safe",
	},
	"apps": {
		ID:     "apps",
		NameZH: "其他应用缓存",
		NameEN: "Other App Caches",
		DescZH: "日常办公、影音与设计软件的临时缓存及更新包",
		DescEN: "Temporary caches & updaters for everyday desktop apps",
		Risk:   "safe",
	},
	"installer": {
		ID:     "installer",
		NameZH: "安装包",
		NameEN: "Installers",
		DescZH: "下载目录与缓存中残留的软件镜像与安装压缩包",
		DescEN: "Leftover .dmg, .pkg, .iso, .xip & installer archives",
		Risk:   "review",
	},
	"other": {
		ID:     "other",
		NameZH: "其他",
		NameEN: "Other",
		DescZH: "未能归属到具体应用的零散缓存与临时文件",
		DescEN: "Uncategorized caches & temporary files",
		Risk:   "review",
	},
}

type appSignature struct {
	tokens   []string
	category string
	nameZH   string
	nameEN   string
	appNames []string // candidate .app bundle names in /Applications
}

var knownAppSignatures = []appSignature{
	// AI Tools
	{tokens: []string{"anthropic", "claudefordesktop", "/claude/"}, category: "ai", nameZH: "Claude", nameEN: "Claude", appNames: []string{"Claude.app"}},
	{tokens: []string{"openai.codex", "codex-runtimes", "/codex/"}, category: "ai", nameZH: "Codex", nameEN: "Codex", appNames: []string{"Codex.app"}},
	{tokens: []string{"openai.chat", "chatgpt"}, category: "ai", nameZH: "ChatGPT", nameEN: "ChatGPT", appNames: []string{"ChatGPT.app"}},
	{tokens: []string{"cursor", "todesktop.230313mzl4w4u92"}, category: "ai", nameZH: "Cursor", nameEN: "Cursor", appNames: []string{"Cursor.app"}},
	{tokens: []string{"windsurf", "codeium"}, category: "ai", nameZH: "Windsurf", nameEN: "Windsurf", appNames: []string{"Windsurf.app"}},
	{tokens: []string{"trae"}, category: "ai", nameZH: "TRAE", nameEN: "TRAE", appNames: []string{"TRAE.app", "TRAE CN.app"}},
	{tokens: []string{"qoder"}, category: "ai", nameZH: "Qoder", nameEN: "Qoder", appNames: []string{"Qoder.app"}},
	{tokens: []string{"codebuddy"}, category: "ai", nameZH: "CodeBuddy", nameEN: "CodeBuddy", appNames: []string{"CodeBuddy.app"}},
	{tokens: []string{"antigravity"}, category: "ai", nameZH: "Antigravity", nameEN: "Antigravity", appNames: []string{"Antigravity.app"}},
	{tokens: []string{"lmstudio", "lm-studio"}, category: "ai", nameZH: "LM Studio", nameEN: "LM Studio", appNames: []string{"LM Studio.app"}},
	{tokens: []string{"ollama"}, category: "ai", nameZH: "Ollama", nameEN: "Ollama", appNames: []string{"Ollama.app"}},
	{tokens: []string{"huggingface"}, category: "ai", nameZH: "Hugging Face", nameEN: "Hugging Face"},
	{tokens: []string{"deepseek"}, category: "ai", nameZH: "DeepSeek", nameEN: "DeepSeek"},
	{tokens: []string{"cherrystudio", "cherry-studio"}, category: "ai", nameZH: "Cherry Studio", nameEN: "Cherry Studio", appNames: []string{"Cherry Studio.app"}},
	{tokens: []string{"opencode"}, category: "ai", nameZH: "OpenCode", nameEN: "OpenCode"},

	// Browsers
	{tokens: []string{"com.apple.safari", "/safari/"}, category: "browser", nameZH: "Safari 浏览器", nameEN: "Safari", appNames: []string{"Safari.app"}},
	{tokens: []string{"google/chrome", "com.google.chrome", "chrome canary"}, category: "browser", nameZH: "Google Chrome", nameEN: "Google Chrome", appNames: []string{"Google Chrome.app"}},
	{tokens: []string{"microsoft/edge", "com.microsoft.edgemac", "edgeupdater"}, category: "browser", nameZH: "Microsoft Edge", nameEN: "Microsoft Edge", appNames: []string{"Microsoft Edge.app"}},
	{tokens: []string{"company.thebrowser.browser", "/arc/"}, category: "browser", nameZH: "Arc 浏览器", nameEN: "Arc", appNames: []string{"Arc.app"}},
	{tokens: []string{"com.brave.browser", "bravesoftware"}, category: "browser", nameZH: "Brave 浏览器", nameEN: "Brave", appNames: []string{"Brave Browser.app"}},
	{tokens: []string{"org.mozilla.firefox", "/firefox/"}, category: "browser", nameZH: "Firefox 火狐", nameEN: "Firefox", appNames: []string{"Firefox.app"}},
	{tokens: []string{"net.imput.helium", "/helium"}, category: "browser", nameZH: "Helium 浏览器", nameEN: "Helium", appNames: []string{"Helium.app"}},
	{tokens: []string{"com.citrolabs.ego", "ego lite"}, category: "browser", nameZH: "Ego 浏览器", nameEN: "Ego Lite", appNames: []string{"ego lite.app"}},
	{tokens: []string{"zen-browser", "app.zen-browser"}, category: "browser", nameZH: "Zen 浏览器", nameEN: "Zen", appNames: []string{"Zen.app"}},
	{tokens: []string{"com.vivaldi.vivaldi"}, category: "browser", nameZH: "Vivaldi", nameEN: "Vivaldi", appNames: []string{"Vivaldi.app"}},

	// Communication
	{tokens: []string{"xinwechat", "/wechat/"}, category: "comm", nameZH: "微信", nameEN: "WeChat", appNames: []string{"WeChat.app"}},
	{tokens: []string{"weworkmac", "/wecom/"}, category: "comm", nameZH: "企业微信", nameEN: "WeCom", appNames: []string{"企业微信.app", "WeCom.app"}},
	{tokens: []string{"com.tencent.qq", "/qq/"}, category: "comm", nameZH: "QQ", nameEN: "QQ", appNames: []string{"QQ.app"}},
	{tokens: []string{"feishu", "larkshell", "/lark/"}, category: "comm", nameZH: "飞书", nameEN: "Feishu", appNames: []string{"Lark.app", "Feishu.app"}},
	{tokens: []string{"dingtalk", "aliding", "idingtalk"}, category: "comm", nameZH: "钉钉", nameEN: "DingTalk", appNames: []string{"DingTalk.app"}},
	{tokens: []string{"tinyspeck.slackmacgap", "/slack/"}, category: "comm", nameZH: "Slack", nameEN: "Slack", appNames: []string{"Slack.app"}},
	{tokens: []string{"hnc.discord", "/discord/"}, category: "comm", nameZH: "Discord", nameEN: "Discord", appNames: []string{"Discord.app"}},
	{tokens: []string{"vesktop"}, category: "comm", nameZH: "Vesktop", nameEN: "Vesktop", appNames: []string{"Vesktop.app"}},
	{tokens: []string{"telegram"}, category: "comm", nameZH: "Telegram", nameEN: "Telegram", appNames: []string{"Telegram.app"}},
	{tokens: []string{"microsoft.teams", "/teams/"}, category: "comm", nameZH: "Microsoft Teams", nameEN: "Microsoft Teams", appNames: []string{"Microsoft Teams.app"}},
	{tokens: []string{"us.zoom", "/zoom"}, category: "comm", nameZH: "Zoom", nameEN: "Zoom", appNames: []string{"zoom.us.app"}},
	{tokens: []string{"com.apple.mail"}, category: "comm", nameZH: "邮件", nameEN: "Mail", appNames: []string{"Mail.app"}},

	// Developer Tools
	{tokens: []string{"xcode", "coresimulator", "deriveddata", "devicesupport"}, category: "dev", nameZH: "Xcode 与模拟器", nameEN: "Xcode & Simulators", appNames: []string{"Xcode.app"}},
	{tokens: []string{"homebrew", "/brew"}, category: "dev", nameZH: "Homebrew", nameEN: "Homebrew"},
	{tokens: []string{"/.npm", "/npm/", "node-gyp"}, category: "dev", nameZH: "npm", nameEN: "npm"},
	{tokens: []string{"/pnpm"}, category: "dev", nameZH: "pnpm", nameEN: "pnpm"},
	{tokens: []string{"/yarn"}, category: "dev", nameZH: "Yarn", nameEN: "Yarn"},
	{tokens: []string{"/.bun", "/bun/"}, category: "dev", nameZH: "Bun", nameEN: "Bun"},
	{tokens: []string{"/uv/", ".cache/uv"}, category: "dev", nameZH: "uv (Python)", nameEN: "uv (Python)"},
	{tokens: []string{"/pip/", "pyinstaller", "conda", "micromamba"}, category: "dev", nameZH: "Python / Conda", nameEN: "Python / Conda"},
	{tokens: []string{"go-build", "/go/pkg", "golangci"}, category: "dev", nameZH: "Go 工具链", nameEN: "Go Toolchain"},
	{tokens: []string{"/cargo/", "/rustup/"}, category: "dev", nameZH: "Rust / Cargo", nameEN: "Rust / Cargo"},
	{tokens: []string{"jetbrains"}, category: "dev", nameZH: "JetBrains IDE", nameEN: "JetBrains IDE"},
	{tokens: []string{"microsoft.vscode", "/code/cache", "/code/cacheddata"}, category: "dev", nameZH: "VS Code", nameEN: "VS Code", appNames: []string{"Visual Studio Code.app"}},
	{tokens: []string{"/zed/"}, category: "dev", nameZH: "Zed 编辑器", nameEN: "Zed", appNames: []string{"Zed.app"}},
	{tokens: []string{"/gradle/", "/.m2/", "maven"}, category: "dev", nameZH: "Gradle / Maven", nameEN: "Gradle / Maven"},
	{tokens: []string{"docker", "orbstack", "/utm/", "/tart/"}, category: "dev", nameZH: "Docker 与虚拟机", nameEN: "Docker & VMs", appNames: []string{"Docker.app", "OrbStack.app", "UTM.app"}},
	{tokens: []string{"playwright", "puppeteer"}, category: "dev", nameZH: "自动化测试浏览器", nameEN: "Playwright / Puppeteer"},

	// Everyday Apps
	{tokens: []string{"notion.id", "/notion/"}, category: "apps", nameZH: "Notion", nameEN: "Notion", appNames: []string{"Notion.app"}},
	{tokens: []string{"com.figma", "/figma/"}, category: "apps", nameZH: "Figma", nameEN: "Figma", appNames: []string{"Figma.app"}},
	{tokens: []string{"adobe"}, category: "apps", nameZH: "Adobe Creative Cloud", nameEN: "Adobe"},
	{tokens: []string{"sketch3", "bohemiancoding"}, category: "apps", nameZH: "Sketch", nameEN: "Sketch", appNames: []string{"Sketch.app"}},
	{tokens: []string{"kingsoft", "wps", "lingxi"}, category: "apps", nameZH: "WPS / 灵犀", nameEN: "WPS Office", appNames: []string{"wpsoffice.app"}},
	{tokens: []string{"spotify"}, category: "apps", nameZH: "Spotify", nameEN: "Spotify", appNames: []string{"Spotify.app"}},
	{tokens: []string{"netease.163music"}, category: "apps", nameZH: "网易云音乐", nameEN: "NetEase Music", appNames: []string{"NeteaseMusic.app"}},
	{tokens: []string{"videofusion", "jianying", "capcut"}, category: "apps", nameZH: "剪映 / CapCut", nameEN: "CapCut", appNames: []string{"VideoFusion-macOS.app", "CapCut.app"}},
	{tokens: []string{"raycast"}, category: "apps", nameZH: "Raycast", nameEN: "Raycast", appNames: []string{"Raycast.app"}},
	{tokens: []string{"linear"}, category: "apps", nameZH: "Linear", nameEN: "Linear", appNames: []string{"Linear.app"}},
	{tokens: []string{"futu", "mac_qtnn"}, category: "apps", nameZH: "富途牛牛", nameEN: "Futu NiuNiu", appNames: []string{"FTNN.app"}},
	{tokens: []string{"com.apple.appstore"}, category: "apps", nameZH: "App Store", nameEN: "App Store", appNames: []string{"App Store.app"}},
	{tokens: []string{"com.microsoft.word", "com.microsoft.excel", "com.microsoft.powerpoint", "microsoft/office"}, category: "apps", nameZH: "Microsoft Office", nameEN: "Microsoft Office"},
}

// ClassifyUnifiedItems builds the sorted 3-tier tree (Category -> App/Project -> File Paths),
// hiding 0 B items and resolving macOS app icons for known installed bundles.
func ClassifyUnifiedItems(items []CleanItem, resolveIcons bool) ([]UnifiedCategory, int64, int) {
	catBuckets := make(map[string]map[string]*CleanAppGroup)
	var totalBytes int64
	totalItems := 0

	for _, item := range items {
		// Hide verified 0 B items cleanly per Stage 1 spec.
		if item.SizeKnown && item.SizeBytes <= 0 {
			continue
		}

		catID, appKey, nameZH, nameEN, bundlePath, badge := classifySingleItem(item)
		if _, ok := catBuckets[catID]; !ok {
			catBuckets[catID] = make(map[string]*CleanAppGroup)
		}
		grp, exists := catBuckets[catID][appKey]
		if !exists {
			iconURL := ""
			if resolveIcons && bundlePath != "" {
				iconURL = macos.FileIconDataURL(bundlePath, 48)
			}
			grp = &CleanAppGroup{
				ID:          catID + ":" + appKey,
				NameZH:      nameZH,
				NameEN:      nameEN,
				BundlePath:  bundlePath,
				IconDataURL: iconURL,
				Source:      item.Source,
				Badge:       badge,
				Items:       make([]CleanItem, 0, 4),
			}
			catBuckets[catID][appKey] = grp
		}

		grp.Items = append(grp.Items, item)
		if item.RequiresSudo {
			grp.RequiresSudo = true
		}
		if item.CoveredBy == "" {
			if item.SizeKnown && item.SizeBytes > 0 {
				grp.TotalBytes += item.SizeBytes
				totalBytes += item.SizeBytes
			}
			cnt := item.Count
			if cnt <= 0 {
				cnt = 1
			}
			grp.ItemCount += cnt
			totalItems += cnt
		}
	}

	categories := make([]UnifiedCategory, 0, len(catBuckets))
	for catID, appMap := range catBuckets {
		meta := categoryDefs[catID]
		apps := make([]CleanAppGroup, 0, len(appMap))
		var catBytes int64
		catCount := 0
		catSudo := false

		for _, grp := range appMap {
			// Sort file paths inside each app group by descending size.
			sort.Slice(grp.Items, func(i, j int) bool {
				return grp.Items[i].SizeBytes > grp.Items[j].SizeBytes
			})
			catBytes += grp.TotalBytes
			catCount += grp.ItemCount
			if grp.RequiresSudo {
				catSudo = true
			}
			apps = append(apps, *grp)
		}

		// Sort app groups inside each category by descending size.
		sort.Slice(apps, func(i, j int) bool {
			if apps[i].TotalBytes != apps[j].TotalBytes {
				return apps[i].TotalBytes > apps[j].TotalBytes
			}
			return apps[i].NameEN < apps[j].NameEN
		})

		risk := meta.Risk
		if catSudo && catID == "system" {
			risk = "admin"
		}

		categories = append(categories, UnifiedCategory{
			ID:           meta.ID,
			NameZH:       meta.NameZH,
			NameEN:       meta.NameEN,
			DescZH:       meta.DescZH,
			DescEN:       meta.DescEN,
			Risk:         risk,
			TotalBytes:   catBytes,
			ItemCount:    catCount,
			RequiresSudo: catSudo,
			Apps:         apps,
		})
	}

	// Sort categories by descending total bytes.
	sort.Slice(categories, func(i, j int) bool {
		if categories[i].TotalBytes != categories[j].TotalBytes {
			return categories[i].TotalBytes > categories[j].TotalBytes
		}
		return categories[i].ID < categories[j].ID
	})

	return categories, totalBytes, totalItems
}

func classifySingleItem(item CleanItem) (catID, appKey, nameZH, nameEN, bundlePath, badge string) {
	// 1. Installers always go into "installer" grouped by source folder.
	if item.Source == "installer" {
		src := item.SourceLabel
		if src == "" {
			src = "Downloads"
		}
		zh := translateSourceLabel(src)
		return "installer", "inst-" + strings.ToLower(src), zh, src, "", ""
	}

	// 2. Project build artifacts always go into "dev" grouped by project name.
	if item.Source == "purge" {
		proj := item.ProjectName
		if proj == "" {
			proj = filepath.Base(filepath.Dir(item.Path))
		}
		b := ">7天可重建"
		if item.Recent {
			b = "7天内活跃"
		}
		return "dev", "proj-" + strings.ToLower(proj), "项目 · " + proj, "Project · " + proj, item.ProjectPath, b
	}

	lowerPath := strings.ToLower(item.Path)
	lowerSection := strings.ToLower(item.Section)

	// 3. Explicit known app signatures (AI -> Browser -> Comm -> Dev -> Apps).
	for _, sig := range knownAppSignatures {
		for _, tok := range sig.tokens {
			if strings.Contains(lowerPath, tok) {
				bp := findInstalledAppBundle(sig.appNames)
				return sig.category, strings.ToLower(sig.nameEN), sig.nameZH, sig.nameEN, bp, ""
			}
		}
	}

	// 4. Trash, system logs, Darwin temp, firmware, Time Machine, leftovers -> system
	if strings.Contains(lowerPath, "/.trash") {
		return "system", "trash", "废纸篓", "Trash", "", ""
	}
	if strings.Contains(lowerPath, "/library/logs") || strings.Contains(lowerPath, "/var/log") || strings.Contains(lowerPath, "diagnosticreports") {
		return "system", "logs", "系统与应用日志", "System & App Logs", "", ""
	}
	if strings.Contains(lowerPath, "/var/folders/") || strings.Contains(lowerPath, "/private/var/") ||
		strings.HasPrefix(lowerPath, "/library/") || strings.Contains(lowerSection, "system") ||
		strings.Contains(lowerSection, "time machine") || strings.Contains(lowerSection, "firmware") ||
		strings.Contains(lowerSection, "apple silicon") {
		return "system", "sys-core", "macOS 系统缓存与服务", "macOS System Caches", "", ""
	}
	if strings.Contains(lowerSection, "leftover") || strings.Contains(lowerPath, "saved application state") {
		appName := inferAppLabelFromPath(item.Path)
		return "system", "leftover-" + strings.ToLower(appName), "已卸载残留 · " + appName, "Leftover · " + appName, "", ""
	}

	// 5. Section fallbacks when path wasn't in knownAppSignatures
	if strings.Contains(lowerSection, "browser") {
		appName := inferAppLabelFromPath(item.Path)
		if appName == "" {
			appName = "其他浏览器缓存"
		}
		return "browser", "browser-" + strings.ToLower(appName), appName, appName, "", ""
	}
	if strings.Contains(lowerSection, "developer") || strings.Contains(lowerSection, "virtualization") {
		appName := inferAppLabelFromPath(item.Path)
		if appName == "" {
			return "dev", "dev-misc", "其他开发工具缓存", "Other Dev Caches", "", ""
		}
		return "dev", "dev-" + strings.ToLower(appName), appName, appName, "", ""
	}

	// 6. Named application caches under ~/Library/Caches/<Name> or Application Support
	if strings.Contains(lowerPath, "/library/caches/") || strings.Contains(lowerPath, "/library/application support/") ||
		strings.Contains(lowerSection, "app cache") || strings.Contains(lowerSection, "office") || strings.Contains(lowerSection, "utilities") {
		appName := inferAppLabelFromPath(item.Path)
		if appName != "" && appName != "Caches" && appName != "Application Support" {
			bp := findInstalledAppBundle([]string{appName + ".app"})
			return "apps", "app-" + strings.ToLower(appName), appName, appName, bp, ""
		}
	}

	// 7. Fallback -> other
	label := inferAppLabelFromPath(item.Path)
	if label == "" {
		return "other", "other-misc", "零散临时文件", "Misc Temporary Files", "", ""
	}
	return "other", "other-" + strings.ToLower(label), label, label, "", ""
}

func translateSourceLabel(src string) string {
	switch strings.ToLower(src) {
	case "downloads":
		return "下载目录"
	case "desktop":
		return "桌面"
	case "documents":
		return "文稿"
	case "homebrew":
		return "Homebrew 缓存"
	case "icloud":
		return "iCloud 下载"
	case "mail":
		return "邮件附件"
	case "telegram":
		return "Telegram 下载"
	default:
		return src
	}
}

func isNoiseCacheSegment(seg string) bool {
	s := strings.TrimSpace(strings.ToLower(seg))
	if s == "" || s == "." || s == ".." {
		return true
	}
	switch s {
	case "cache", "caches", "cache_data", "code cache", "gpucache", "dawngraphitecache",
		"dawnwebglcache", "dawncache", "shadercache", "grshadercache", "blob_storage",
		"service worker", "scriptcache", "default", "profile 1", "js", "wasm", "data",
		"index", "tmp", "temp", "logs", "log", "crashpad", "pending", "completed",
		"application support", "containers", "group containers", "library", "users",
		"var", "private", "folders", ".cache", ".local", "share", "state", "config", ".config":
		return true
	}
	// Chromium disk cache files: data_0..data_9, f_00012a, index-dir
	if strings.HasPrefix(s, "data_") || strings.HasPrefix(s, "f_") || s == "index-dir" {
		return true
	}
	// Pure hex hashes (>=16 chars, e.g. SHA-256 / SHA-1 / MD5) or UUIDs
	compact := strings.ReplaceAll(s, "-", "")
	if len(compact) >= 16 {
		allHex := true
		for _, ch := range compact {
			if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
				allHex = false
				break
			}
		}
		if allHex {
			return true
		}
	}
	return false
}

func inferAppLabelFromPath(p string) string {
	cleaned := filepath.Clean(p)
	parts := strings.Split(cleaned, string(filepath.Separator))

	// 1. Prefer the segment immediately following well-known container/cache anchors.
	for i := 0; i < len(parts)-1; i++ {
		switch parts[i] {
		case "Caches", "Application Support", "Containers", "Group Containers", ".cache", "Developer":
			for j := i + 1; j < len(parts); j++ {
				if !isNoiseCacheSegment(parts[j]) {
					return humanizeBundleSegment(parts[j])
				}
			}
		}
	}

	// 2. Otherwise walk upward from leaf skipping hash/cache noise (and skipping /Users/<user>).
	for i := len(parts) - 1; i >= 0; i-- {
		seg := parts[i]
		if i <= 2 && len(parts) > 2 && parts[1] == "Users" {
			break
		}
		if !isNoiseCacheSegment(seg) {
			return humanizeBundleSegment(seg)
		}
	}
	return ""
}

func humanizeBundleSegment(seg string) string {
	s := strings.TrimSpace(seg)
	s = strings.TrimSuffix(s, ".savedState")
	s = strings.TrimSuffix(s, ".ShipIt")
	if strings.Contains(s, ".") {
		parts := strings.Split(s, ".")
		if len(parts) >= 3 && (parts[0] == "com" || parts[0] == "org" || parts[0] == "net" || parts[0] == "io" || parts[0] == "app") {
			candidate := parts[len(parts)-1]
			if strings.EqualFold(candidate, "macos") || strings.EqualFold(candidate, "desktop") || strings.EqualFold(candidate, "app") {
				candidate = parts[len(parts)-2]
			}
			if len(candidate) > 1 {
				return strings.ToUpper(candidate[:1]) + candidate[1:]
			}
		}
	}
	return s
}

func findInstalledAppBundle(names []string) string {
	if len(names) == 0 {
		return ""
	}
	home, _ := os.UserHomeDir()
	roots := []string{"/Applications", "/System/Applications"}
	if home != "" {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		for _, root := range roots {
			cand := filepath.Join(root, name)
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				return cand
			}
		}
	}
	return ""
}
