package audit

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Hard-protected home dotfiles & directories that Aera never surfaces as orphan cleanup targets.
var protectedHomeEntries = map[string]bool{
	".ssh": true, ".gnupg": true, ".gitconfig": true, ".gitignore": true, ".git-credentials": true,
	".zshrc": true, ".zprofile": true, ".zshenv": true, ".zlogin": true, ".zsh_history": true, ".zsh_sessions": true,
	".bashrc": true, ".bash_profile": true, ".bash_history": true, ".bash_sessions": true,
	".profile": true, ".inputrc": true, ".tcshrc": true,
	".config": true, ".local": true, ".cache": true, ".trash": true, ".cfusertextencoding": true,
	".ds_store": true, ".localized": true, ".cups": true, ".lesshst": true, ".viminfo": true, ".thumbnails": true,
	".aws": true, ".kube": true, ".gcloud": true, ".azure": true, ".docker": true,
	".npm": true, ".npmrc": true, ".pnpm-store": true, ".yarn": true, ".yarnrc": true, ".bun": true,
	".cargo": true, ".rustup": true, ".go": true, ".nvm": true, ".pyenv": true, ".rbenv": true,
	".volta": true, ".asdf": true, ".mise": true, ".rtx": true, ".sdkman": true, ".homebrew": true,
	".oh-my-zsh": true, ".gradle": true, ".m2": true, ".ivy2": true, ".sbt": true, ".swiftpm": true,
	".android": true, ".cocoapods": true, ".colima": true, ".orbstack": true, ".lima": true,
	".conda": true, ".jupyter": true, ".ipython": true, ".matplotlib": true, ".huggingface": true, ".torch": true,
	".ollama": true, ".vim": true, ".tmux": true, ".vscode": true, ".vscode-insiders": true,
	".agents": true,
	".python_history": true, ".node_repl_history": true, ".sqlite_history": true,
	".netrc": true, ".hushlogin": true, ".xauthority": true,
}

// macOS built-in, Apple system daemon & runtime Application Support directories
// that must never be flagged as uninstalled third-party leftovers.
var protectedAppSupportEntries = map[string]bool{
	"apple": true, "addressbook": true, "aera": true, "animoji": true, "appexit": true,
	"askpermission": true, "automator": true, "bird": true, "books": true,
	"caches": true, "calendar": true, "callhistorydb": true, "callhistorytransactions": true,
	"cef": true, "chromium": true, "clouddocs": true, "cloudkit": true, "contacts": true,
	"controlcenter": true, "coredata": true, "coreduet": true, "coreimage": true, "crashreporter": true,
	"default.store": true, "default.store-shm": true, "default.store-wal": true,
	"differentialprivacy": true, "diskimages": true, "dock": true, "electron": true,
	"facetime": true, "familycircled": true, "fileprovider": true, "finder": true, "fontregistry": true,
	"freeform": true, "gnpdatastore": true, "go": true, "google": true, "helpd": true,
	"home": true, "homeenergyd": true, "icdd": true, "icloud": true, "identityservicesd": true,
	"imagent": true, "intelligenceflow": true, "itunes": true, "journal": true,
	"keyboardservices": true, "knowledge": true, "lifecycle": true, "locationaccessstored": true,
	"mail": true, "menubar": true, "messages": true, "microsoft": true, "migration": true,
	"mobilesync": true, "mozilla": true, "music": true, "networkserviceproxy": true,
	"notes": true, "notificationcenter": true, "passkit": true, "passwords": true,
	"photos": true, "pip": true, "podcasts": true, "preview": true, "privatecloudcompute": true,
	"proapps": true, "quick look": true, "reminders": true, "safari": true, "screentime": true,
	"script editor": true, "sesstorage": true, "shortcuts": true, "siri": true, "spotlight": true,
	"stocks": true, "syncservices": true, "tips": true, "trial": true, "tv": true,
	"ubiquity": true, "uv": true, "voicememos": true, "weather": true,
}

// Generic tokens that must NOT trigger loose substring ownership matches (prevents "codex" -> "Claude Code").
var genericMatchTokens = map[string]bool{
	"code": true, "app": true, "apps": true, "mac": true, "macos": true, "desktop": true,
	"helper": true, "agent": true, "client": true, "server": true, "service": true,
	"cloud": true, "sync": true, "data": true, "core": true, "tool": true, "tools": true,
	"remote": true, "studio": true, "lite": true, "plus": true, "free": true, "open": true,
	"auto": true, "smart": true, "super": true, "fast": true, "mini": true, "home": true,
	"user": true, "system": true, "local": true, "cache": true, "config": true, "store": true,
	"handler": true, "launcher": true, "updater": true, "manager": true,
	"com": true, "org": true, "net": true, "io": true, "ai": true, "cn": true, "co": true,
	"inc": true, "ltd": true, "llc": true, "corp": true, "labs": true, "dev": true, "tech": true,
	"software": true, "browser": true, "native": true, "tencent": true, "alibaba": true, "bytedance": true,
}

// Curated aliases connecting well-known macOS apps to their alternate dotdir / Application Support names.
var knownAppAliases = map[string][]string{
	"i4tools":          {"爱思助手"},
	"antigravity":      {"gemini", "agents"},
	"wpsoffice":        {"kingsoft", "wps"},
	"wps灵犀":            {"kingsoft", "lingxi", "wpslingxibrowser"},
	"deepseekharness":  {"deepseekai", "dsh", "cairn", "cairnharness"},
	"chatgpt":          {"openai", "skydive", "skydiveagent"},
	"visualstudiocode": {"code"},
	"egolite":          {"egobrowser"},
	"claude":           {"claude3p", "claudemagpie3p", "claudecage", "claudecagedownloads"},
	"codex":            {"codegraph", "openai"},
	"blender":          {"blendermcp"},
	"piroam":           {"pi"},
	"workbuddy":        {"workbuddyai", "workbuddykeyfallback"},
	"alma":             {"almanative", "almasnapshots"},
	"flclash":          {"followclash"},
}

// Known vendor sibling families so e.g. Qoder CN and Qoder International aren't confused.
var siblingVendorFamilies = map[string][]string{
	"qoder":       {"qoder", "qoder cn", "qoder-cn", "qodersec"},
	"trae":        {"trae", "trae cn", "trae solo", "trae solo cn"},
	"cursor":      {"cursor"},
	"claude":      {"claude"},
	"codex":       {"codex"},
	"antigravity": {"antigravity"},
	"wechat":      {"wechat", "weixin", "wecom", "企业微信"},
	"feishu":      {"feishu", "lark"},
	"wps":         {"wps", "wpsoffice", "lingxi", "kingsoft"},
}

type installedInventory struct {
	exactTokens   map[string]string
	bundleIDs     map[string]string
	specificWords map[string]string
	appNames      []string
}

type appPlistMeta struct {
	BundleID    string `json:"CFBundleIdentifier"`
	BundleName  string `json:"CFBundleName"`
	DisplayName string `json:"CFBundleDisplayName"`
	Executable  string `json:"CFBundleExecutable"`
}

func (inv *installedInventory) addExact(tok, owner string) {
	n := normalizeToken(tok)
	if len(n) >= 2 && !genericMatchTokens[n] {
		if _, ok := inv.exactTokens[n]; !ok {
			inv.exactTokens[n] = owner
		}
	}
}

func (inv *installedInventory) addSpecific(word, owner string) {
	w := strings.ToLower(strings.TrimSpace(word))
	if len(w) >= 4 && !genericMatchTokens[w] {
		if _, ok := inv.specificWords[w]; !ok {
			inv.specificWords[w] = owner
		}
	}
}

func (inv *installedInventory) addCLIOwner(binName, owner string) {
	n := normalizeToken(binName)
	if len(n) >= 3 && !genericMatchTokens[n] {
		if _, exists := inv.exactTokens[n]; !exists {
			inv.exactTokens[n] = owner
		}
		if len(n) >= 5 {
			if _, exists := inv.specificWords[n]; !exists {
				inv.specificWords[n] = owner
			}
		}
	}
}

func (inv *installedInventory) addAppOwner(rawName string, meta appPlistMeta) {
	clean := strings.TrimSuffix(rawName, ".app")
	if clean == "" {
		return
	}
	inv.appNames = append(inv.appNames, clean)
	norm := normalizeToken(clean)
	if len(norm) >= 2 {
		inv.exactTokens[norm] = clean
	}

	for _, extra := range []string{meta.BundleName, meta.DisplayName, meta.Executable} {
		if extra != "" {
			inv.addExact(extra, clean)
			inv.appNames = append(inv.appNames, extra)
		}
	}

	if aliases, ok := knownAppAliases[norm]; ok {
		for _, a := range aliases {
			inv.addExact(a, clean)
			inv.addSpecific(a, clean)
		}
	}

	if meta.BundleID != "" {
		lb := strings.ToLower(strings.TrimSpace(meta.BundleID))
		inv.bundleIDs[lb] = clean
		inv.exactTokens[normalizeToken(lb)] = clean
		parts := strings.Split(lb, ".")
		if last := parts[len(parts)-1]; len(last) >= 3 && !genericMatchTokens[last] {
			inv.addExact(last, clean)
		}
		for idx, part := range parts {
			if idx == 0 {
				continue
			}
			if len(part) >= 4 && !genericMatchTokens[part] {
				inv.addSpecific(part, clean)
			}
			for _, sub := range strings.FieldsFunc(part, func(r rune) bool { return r == '-' || r == '_' }) {
				if len(sub) >= 4 && !genericMatchTokens[sub] {
					inv.addSpecific(sub, clean)
				}
			}
		}
	}

	for _, part := range strings.FieldsFunc(strings.ToLower(clean), func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == '.'
	}) {
		if len(part) >= 4 && !genericMatchTokens[part] {
			inv.addSpecific(part, clean)
		}
	}
}

// ScanOrphans inspects $HOME/.* and ~/Library/Application Support/* strictly read-only,
// excluding Keychain, ~/Library/CloudStorage, and macOS built-in directories by design.
func ScanOrphans(homeDir string, extraAppDirs []string) []OrphanCandidate {
	return ScanOrphansWithRefs(homeDir, extraAppDirs, nil)
}

// ScanOrphansWithRefs additionally cross-checks directories referenced by live AI hooks and
// active LaunchAgents so actively used tool folders are never flagged as orphans.
func ScanOrphansWithRefs(homeDir string, extraAppDirs []string, referencedPaths []string) []OrphanCandidate {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir == "" {
		return nil
	}

	appDirs := []string{"/Applications", "/System/Applications", filepath.Join(homeDir, "Applications")}
	sandboxed := len(extraAppDirs) > 0
	if sandboxed {
		appDirs = extraAppDirs
	}
	inv := collectInstalledInventory(homeDir, appDirs, !sandboxed)
	univ := &ActiveUniverse{
		inv:             inv,
		referencedPaths: referencedPaths,
	}
	return ScanOrphansWithUniverse(homeDir, univ)
}

// ScanOrphansWithUniverse reuses an already-built ActiveUniverse (zero duplicate app scanning)
// and skips deep walking active directories, running unmatched dir measurements concurrently.
func ScanOrphansWithUniverse(homeDir string, universe *ActiveUniverse) []OrphanCandidate {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir == "" || universe == nil {
		return nil
	}

	type rawTarget struct {
		fullPath string
		name     string
		kind     string
	}
	var targets []rawTarget

	// 1. Collect $HOME/.* directories
	if entries, err := os.ReadDir(homeDir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if !strings.HasPrefix(name, ".") || name == "." || name == ".." {
				continue
			}
			lower := strings.ToLower(name)
			if protectedHomeEntries[lower] || !ent.IsDir() {
				continue
			}
			fullPath := filepath.Join(homeDir, name)
			if info, err := os.Lstat(fullPath); err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			targets = append(targets, rawTarget{fullPath: fullPath, name: name, kind: "dotdir"})
		}
	}

	// 2. Collect ~/Library/Application Support/*
	appSupportDir := filepath.Join(homeDir, "Library", "Application Support")
	if entries, err := os.ReadDir(appSupportDir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			lower := strings.ToLower(name)
			if strings.HasPrefix(name, ".") || strings.HasPrefix(lower, "com.apple.") || protectedAppSupportEntries[lower] {
				continue
			}
			if !ent.IsDir() {
				continue
			}
			fullPath := filepath.Join(appSupportDir, name)
			if info, err := os.Lstat(fullPath); err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			targets = append(targets, rawTarget{fullPath: fullPath, name: name, kind: "app_support"})
		}
	}

	results := make([]OrphanCandidate, len(targets))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, tgt := range targets {
		wg.Add(1)
		go func(idx int, t rawTarget) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			cand := evaluateOrphanDirFast(t.fullPath, t.name, t.kind, universe)
			if t.kind == "dotdir" {
				cand.ID = fmt.Sprintf("orphan-dot-%d", idx+1)
			} else {
				cand.ID = fmt.Sprintf("orphan-as-%d", idx+1)
			}
			results[idx] = cand
		}(i, tgt)
	}
	wg.Wait()

	statusRank := map[string]int{"empty": 0, "orphaned": 1, "sibling": 2, "active": 3}
	sort.Slice(results, func(i, j int) bool {
		if results[i].SafeToClean != results[j].SafeToClean {
			return results[i].SafeToClean
		}
		if statusRank[results[i].Status] != statusRank[results[j].Status] {
			return statusRank[results[i].Status] < statusRank[results[j].Status]
		}
		if results[i].SizeBytes != results[j].SizeBytes {
			return results[i].SizeBytes > results[j].SizeBytes
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	return results
}

func evaluateOrphanDirFast(fullPath, name, kind string, universe *ActiveUniverse) OrphanCandidate {
	// Fast path: check active ownership FIRST before deep-walking huge active dirs (e.g. 55GB .claude-cage)!
	if matchedOwner := universe.MatchActiveOwner(name, fullPath); matchedOwner != "" {
		var modTime time.Time
		if info, err := os.Stat(fullPath); err == nil {
			modTime = info.ModTime()
		}
		return OrphanCandidate{
			Kind:        kind,
			Status:      "active",
			SafeToClean: false,
			Advice:      "活跃工具数据，不建议清理",
			Name:        name,
			Path:        fullPath,
			ModTime:     formatModDate(modTime),
			Evidence:    "正在使用的应用/工具：" + matchedOwner,
		}
	}

	sizeBytes, fileCount, topChildren, modTime := quickMeasureDir(fullPath, 1800)
	ageDays := int(time.Since(modTime).Hours() / 24)
	lowerRaw := strings.ToLower(strings.TrimPrefix(name, "."))
	norm := normalizeToken(lowerRaw)

	status := "orphaned"
	safeToClean := false
	evidence := "未在已安装应用或 CLI 中找到对应程序"
	advice := "疑似已卸载软件残留，确认不用后可移入废纸篓"
	siblingNote := ""

	if fileCount == 0 {
		status = "empty"
		evidence = "完全空目录（0 个有效文件）且无对应已安装软件"
		if ageDays >= 7 || modTime.IsZero() {
			safeToClean = true
			advice = "建议一键清理 · 确认无用的空壳目录（移入废纸篓可恢复）"
		} else {
			advice = "近期创建的空目录，建议观察几天再清理"
		}
	} else if sib := findSiblingMatch(norm, universe.inv.appNames); sib != "" {
		status = "sibling"
		siblingNote = "检测到同厂兄弟版仍在用：" + sib
		evidence = siblingNote
		advice = "不建议盲删 · 同厂兄弟版本共存，请核对后再决定"
	} else {
		knownProd := lookupKnownProduct(name)
		hasSelfBin, hasSocket := probeDirRuntimeSignals(fullPath)
		hasSensitiveConfig := looksSensitiveConfigDir(topChildren)
		if knownProd != nil {
			advice = fmt.Sprintf("未检测到已安装的 %s，属于已卸载软件残留，确认不用可移入废纸篓", knownProd.DisplayName)
		} else if hasSelfBin {
			advice = "目录内含可执行 bin/，大概率是活跃独立工具，不建议清理"
		} else if hasSocket {
			advice = "目录内含本地通信套接字 (.sock)，可能供插件使用，不建议盲删"
		} else if ageDays <= 7 && !modTime.IsZero() {
			advice = "近 7 天内刚被修改过，大概率仍在使用，不建议清理"
		} else if hasSensitiveConfig {
			advice = "目录内含配置或登录文件，确认已卸载后再移入废纸篓"
		} else if sizeBytes >= 1024*1024 && ageDays >= 30 {
			advice = fmt.Sprintf("已 %d 天未动且找不到对应软件，确认不用可放心移入废纸篓", ageDays)
		} else if sizeBytes < 64*1024 || ageDays < 14 {
			advice = "占用很小或近期有变动，可能是小工具数据，不建议盲删"
		} else {
			advice = "未找到对应已安装软件，确认不再使用后可移入废纸篓"
		}
	}

	return OrphanCandidate{
		Kind:        kind,
		Status:      status,
		SafeToClean: safeToClean,
		Advice:      advice,
		Name:        name,
		Path:        fullPath,
		SizeBytes:   sizeBytes,
		FileCount:   fileCount,
		ModTime:     formatModDate(modTime),
		Evidence:    evidence,
		SiblingNote: siblingNote,
		TopChildren: topChildren,
	}
}

func isReferencedByActivePath(dirPath string, referencedPaths []string) bool {
	if len(referencedPaths) == 0 {
		return false
	}
	prefix := filepath.Clean(dirPath) + string(filepath.Separator)
	cleanDir := filepath.Clean(dirPath)
	for _, ref := range referencedPaths {
		cr := filepath.Clean(ref)
		if cr == cleanDir || strings.HasPrefix(cr, prefix) {
			return true
		}
	}
	return false
}

func looksSensitiveConfigDir(topChildren []string) bool {
	for _, c := range topChildren {
		l := strings.ToLower(c)
		if strings.Contains(l, "auth") || strings.Contains(l, "token") || strings.Contains(l, "secret") ||
			strings.Contains(l, "cred") || strings.Contains(l, "key") || strings.Contains(l, "session") ||
			strings.Contains(l, "config") || strings.Contains(l, "settings") {
			return true
		}
	}
	return false
}

func collectInstalledInventory(homeDir string, appDirs []string, includeHostBins bool) installedInventory {
	inv := installedInventory{
		exactTokens:   make(map[string]string),
		bundleIDs:     make(map[string]string),
		specificWords: make(map[string]string),
	}

	type appRef struct {
		name string
		path string
		meta appPlistMeta
	}
	var appRefs []appRef
	for _, dir := range appDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".app") {
				appRefs = append(appRefs, appRef{name: e.Name(), path: filepath.Join(dir, e.Name())})
			}
		}
	}

	// Read all .app Info.plist metadata concurrently (pure-Go XML parser, zero forks for XML plists!)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range appRefs {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			appRefs[idx].meta = readBundleMetaFast(appRefs[idx].path)
		}(i)
	}
	wg.Wait()

	for _, ref := range appRefs {
		inv.addAppOwner(ref.name, ref.meta)
	}

	var binDirs []string
	if includeHostBins {
		binDirs = extendedSearchBinDirs(homeDir)
	} else if homeDir != "" {
		// In sandboxed unit tests, only inspect user-scoped bin dirs inside the temp homeDir.
		for _, d := range extendedSearchBinDirs(homeDir) {
			if strings.HasPrefix(d, homeDir+string(filepath.Separator)) {
				binDirs = append(binDirs, d)
			}
		}
	}
	for _, bdir := range binDirs {
		if bdir == "/usr/bin" || bdir == "/bin" || bdir == "/usr/sbin" || bdir == "/sbin" {
			continue
		}
		entries, err := os.ReadDir(bdir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			inv.addCLIOwner(e.Name(), e.Name()+" (CLI)")
		}
	}

	return inv
}

// readBundleMetaFast parses XML Info.plist files directly in pure Go (~0.03ms, zero subprocesses)
// and only falls back to plutil for binary plists (bplist00).
func readBundleMetaFast(appPath string) appPlistMeta {
	plist := filepath.Join(appPath, "Contents", "Info.plist")
	raw, err := os.ReadFile(plist)
	if err != nil || len(raw) == 0 {
		return appPlistMeta{}
	}
	if !bytes.HasPrefix(raw, []byte("bplist")) {
		if m, ok := parseXMLPlistMeta(raw); ok {
			return m
		}
	}
	out, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", plist).Output()
	if err != nil {
		return appPlistMeta{}
	}
	var m appPlistMeta
	_ = json.Unmarshal(out, &m)
	return m
}

func parseXMLPlistMeta(raw []byte) (appPlistMeta, bool) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var m appPlistMeta
	depth := 0
	var lastKey string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict":
				depth++
			case "key":
				if depth == 1 {
					var k string
					if dec.DecodeElement(&k, &t) == nil {
						lastKey = k
					}
				}
			case "string":
				if depth == 1 && lastKey != "" {
					var v string
					if dec.DecodeElement(&v, &t) == nil {
						switch lastKey {
						case "CFBundleIdentifier":
							m.BundleID = strings.TrimSpace(v)
						case "CFBundleName":
							m.BundleName = strings.TrimSpace(v)
						case "CFBundleDisplayName":
							m.DisplayName = strings.TrimSpace(v)
						case "CFBundleExecutable":
							m.Executable = strings.TrimSpace(v)
						}
					}
					lastKey = ""
				}
			default:
				if depth == 1 {
					lastKey = ""
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dict" {
				depth--
			}
		}
	}
	return m, m.BundleID != "" || m.BundleName != "" || m.DisplayName != ""
}

func normalizeToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "com.")
	s = strings.TrimPrefix(s, "org.")
	s = strings.TrimPrefix(s, "io.")
	s = strings.TrimPrefix(s, "net.")
	s = strings.TrimSuffix(s, "-cli")
	s = strings.TrimSuffix(s, "cli")
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r >= 0x4E00 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func findOwnerMatch(lowerRaw, norm string, inv installedInventory) string {
	if owner, ok := inv.bundleIDs[lowerRaw]; ok {
		return owner
	}
	if len(norm) >= 2 {
		if owner, ok := inv.exactTokens[norm]; ok {
			return owner
		}
	}
	for _, seg := range strings.FieldsFunc(lowerRaw, func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == '.'
	}) {
		if len(seg) < 4 || genericMatchTokens[seg] {
			continue
		}
		if owner, ok := inv.exactTokens[seg]; ok {
			return owner
		}
		if owner, ok := inv.specificWords[seg]; ok {
			return owner
		}
	}
	if len(norm) >= 5 && !genericMatchTokens[norm] {
		for tok, owner := range inv.specificWords {
			if len(tok) >= 5 && (strings.Contains(norm, tok) || strings.Contains(tok, norm)) {
				return owner
			}
		}
	}
	return ""
}

func findSiblingMatch(norm string, installedNames []string) string {
	for family, aliases := range siblingVendorFamilies {
		matchesCandidate := strings.Contains(norm, family)
		if !matchesCandidate {
			for _, a := range aliases {
				if strings.Contains(norm, normalizeToken(a)) {
					matchesCandidate = true
					break
				}
			}
		}
		if !matchesCandidate {
			continue
		}
		for _, appName := range installedNames {
			appNorm := normalizeToken(appName)
			if strings.Contains(appNorm, family) {
				return appName
			}
		}
	}
	return ""
}

func quickMeasureDir(root string, maxEntries int) (int64, int, []string, time.Time) {
	var totalBytes int64
	fileCount := 0
	var topChildren []string
	var modTime time.Time

	if info, err := os.Stat(root); err == nil {
		modTime = info.ModTime()
	}
	if kids, err := os.ReadDir(root); err == nil {
		for _, k := range kids {
			if k.Name() == ".DS_Store" {
				continue
			}
			if len(topChildren) < 4 {
				topChildren = append(topChildren, k.Name())
			}
		}
	}

	visited := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		visited++
		if visited > maxEntries {
			return filepath.SkipAll
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Name() == ".DS_Store" {
			return nil
		}
		fileCount++
		if info, statErr := d.Info(); statErr == nil {
			totalBytes += info.Size()
			if info.ModTime().After(modTime) {
				modTime = info.ModTime()
			}
		}
		return nil
	})

	return totalBytes, fileCount, topChildren, modTime
}
