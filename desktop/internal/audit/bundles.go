package audit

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

// ActiveUniverse captures every live ownership signal on the machine (installed apps,
// running processes, CLI managers, Homebrew, active hooks/skills/plugins, and user keep-list)
// so uninstalled leftovers are cleanly separated from active tools.
type ActiveUniverse struct {
	inv             installedInventory
	runningProcs    map[string]bool
	referencedPaths []string
	keepKeys        map[string]bool
	keptEntries     []AuditKeepEntry
}

// Non-Apple Preferences / Library names that belong to macOS / frameworks / generic tooling
// and should never be surfaced as standalone uninstalled app leftovers.
var ignoredSecondaryLibraryNames = map[string]bool{
	"aera": true, "contextstoreagent": true, "tokenbucketratelimiter": true, "minilauncher": true,
	"pbs": true, "loginwindow": true, "nsglobaldomain": true, "mobilemeaccounts": true,
	"com.github.electron": true, "com.tencent.tds.bugly": true, "com.google.chrome.for.testing": true,
	"com.google.keystone.agent": true, "com.google.keystone": true,
	"com.notion.desktop.installer.notiondesktopinstaller": true,
	"cn.wps.kaccessbase": true, "apple": true, "org.cups.printingprefs": true,
}

// BuildActiveUniverse collects all active ownership signals strictly read-only.
// When extraAppDirs is non-empty (unit tests), host-wide probes (mdfind, ps, Homebrew) are skipped for determinism.
func BuildActiveUniverse(
	ctx context.Context,
	homeDir string,
	extraAppDirs []string,
	hooks []HookEntry,
	persistence []PersistenceItem,
	globalCLIs []GlobalCLITool,
) *ActiveUniverse {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}

	appDirs := []string{"/Applications", "/System/Applications", filepath.Join(homeDir, "Applications")}
	sandboxed := len(extraAppDirs) > 0
	if sandboxed {
		appDirs = extraAppDirs
	}

	inv := collectInstalledInventory(homeDir, appDirs, !sandboxed)

	// Supplement with Spotlight-indexed .app bundles outside standard folders (real host only)
	if !sandboxed {
		for _, appPath := range discoverExtraSpotlightApps(ctx, homeDir) {
			meta := readBundleMetaFast(appPath)
			inv.addAppOwner(filepath.Base(appPath), meta)
		}
	}

	// Register installed Global CLIs (npm -g, pnpm -g, uv tool, ~/.local/bin) as active owners
	for _, cli := range globalCLIs {
		base := cli.Name
		if idx := strings.LastIndex(base, "/"); idx >= 0 {
			base = base[idx+1:]
		}
		inv.addCLIOwner(base, cli.Name+" ("+cli.Manager+")")
	}

	// Register Homebrew Cellar & Caskroom formulae/casks (real host only)
	if !sandboxed {
		for _, brewDir := range []string{"/opt/homebrew/Cellar", "/opt/homebrew/Caskroom", "/usr/local/Cellar", "/usr/local/Caskroom"} {
			if entries, err := os.ReadDir(brewDir); err == nil {
				for _, e := range entries {
					if !strings.HasPrefix(e.Name(), ".") {
						inv.addCLIOwner(e.Name(), e.Name()+" (Homebrew)")
					}
				}
			}
		}
	}

	// Register active AI agent plugins & skills directories
	for _, skillRoot := range []string{
		filepath.Join(homeDir, ".agents", "skills"),
		filepath.Join(homeDir, ".gemini", "config", "plugins"),
		filepath.Join(homeDir, ".claude", "plugins"),
		filepath.Join(homeDir, ".codex", "skills"),
	} {
		if entries, err := os.ReadDir(skillRoot); err == nil {
			for _, e := range entries {
				if !strings.HasPrefix(e.Name(), ".") {
					inv.addCLIOwner(e.Name(), e.Name()+" (Plugin/Skill)")
				}
			}
		}
	}

	running := make(map[string]bool)
	if !sandboxed {
		running = collectRunningProcesses(ctx)
	}

	kept := LoadKeepList(homeDir)
	keepKeys := make(map[string]bool, len(kept))
	for _, k := range kept {
		keepKeys[k.Key] = true
	}

	return &ActiveUniverse{
		inv:             inv,
		runningProcs:    running,
		referencedPaths: ExtractActiveReferencedPaths(hooks, persistence),
		keepKeys:        keepKeys,
		keptEntries:     kept,
	}
}

// MatchActiveOwner returns a human-readable active owner label if rawName/fullPath belongs to
// an installed app, running process, CLI/Homebrew package, or active hook/LaunchAgent.
func (u *ActiveUniverse) MatchActiveOwner(rawName, fullPath string) string {
	if u == nil {
		return ""
	}
	if len(u.keepKeys) > 0 {
		if key, _, _ := canonicalizeEntity(rawName); u.IsKept(key) {
			return "已标记为仍在使用"
		}
	}
	if fullPath != "" && isReferencedByActivePath(fullPath, u.referencedPaths) {
		return "活跃钩子 / 自启项"
	}

	clean := strings.ToLower(strings.TrimSpace(rawName))
	clean = strings.TrimPrefix(clean, ".")
	clean = strings.TrimSuffix(clean, ".plist")
	clean = strings.TrimSuffix(clean, ".savedstate")
	if clean == "" {
		return ""
	}

	// 1. Exact bundle ID match (always authoritative)
	if owner, ok := u.inv.bundleIDs[clean]; ok {
		return owner
	}
	// 2. Prefix match for helper/sub-service bundle IDs (e.g. cn.trae.app.helper -> cn.trae.app),
	// while keeping distinct sibling products separate (cn.trae.solo.app does NOT start with cn.trae.app.)
	prod := lookupKnownProduct(clean)
	for bid, owner := range u.inv.bundleIDs {
		if strings.HasPrefix(clean, bid+".") && (prod == nil || lookupProductByID(bid) == prod) {
			return owner
		}
	}

	// 3. If this item explicitly matches a known distinct product in our catalog (e.g. "cn.trae.solo.app" -> TRAE SOLO,
	// "com.citrolabs.egoupdater" -> EgoUpdater, "qoder" -> Qoder), verify whether THAT product itself is installed!
	if prod != nil {
		if owner := u.matchKnownProductInstalled(prod); owner != "" {
			return owner
		}
		// Known uninstalled product — do NOT let a sibling app (like Trae CN) steal ownership!
		return ""
	}

	// 4. Running process match (exact normalized process basename)
	norm := normalizeToken(clean)
	if len(norm) >= 4 && u.runningProcs[norm] {
		return rawName + " (运行中)"
	}

	// 5. General inventory lookup (apps + CLIs + Homebrew + aliases)
	// For reverse-DNS bundle IDs not matched above, avoid loose generic substring stealing
	if looksLikeReverseDNS(clean) {
		if owner, ok := u.inv.exactTokens[norm]; ok {
			return owner
		}
		parts := strings.Split(clean, ".")
		// Check vendor segment (e.g. com.openai.sky.dive -> "openai" matches installed ChatGPT's alias)
		if len(parts) >= 2 && len(parts[1]) >= 4 && !genericMatchTokens[parts[1]] {
			if owner, ok := u.inv.exactTokens[normalizeToken(parts[1])]; ok {
				return owner
			}
		}
		if last := parts[len(parts)-1]; len(last) >= 4 && !genericMatchTokens[last] {
			if owner, ok := u.inv.exactTokens[normalizeToken(last)]; ok {
				return owner
			}
		}
		return ""
	}

	return findOwnerMatch(clean, norm, u.inv)
}

func (u *ActiveUniverse) matchKnownProductInstalled(prod *ProductSignature) string {
	// Match the most specific catalog entry, so Qoder CN cannot claim Qoder.
	for bid, owner := range u.inv.bundleIDs {
		if lookupProductByID(bid) == prod {
			return owner
		}
	}
	// Check exact normalized alias against installed app names / CLIs
	for _, alias := range prod.FolderAliases {
		an := normalizeToken(alias)
		if an == "" {
			continue
		}
		if owner, ok := u.inv.exactTokens[an]; ok {
			return owner
		}
		if len(an) >= 4 && u.runningProcs[an] {
			return prod.DisplayName + " (运行中)"
		}
	}
	return ""
}

func (u *ActiveUniverse) IsKept(canonicalKey string) bool {
	if u == nil {
		return false
	}
	return u.keepKeys[strings.ToLower(strings.TrimSpace(canonicalKey))]
}

func (u *ActiveUniverse) KeptEntries() []AuditKeepEntry {
	if u == nil {
		return nil
	}
	return u.keptEntries
}

type rawBundleCollector struct {
	canonicalKey string
	displayName  string
	prod         *ProductSignature
	footprints   []BundleFootprint
	topChildren  []string
	reviewReason string
	hasSensitive bool
	hasBrokenLA  bool
	latestMod    time.Time
	seenPaths    map[string]bool
}

// ScanLeftoverBundles harvests scattered footprints across $HOME/.* and ~/Library/*,
// correlates them with broken user LaunchAgents, groups them by product/entity,
// and classifies each bundle into Tier 1 (confirmed), Tier 2 (uninstalled_app), or Tier 3 (review).
func ScanLeftoverBundles(
	ctx context.Context,
	homeDir string,
	universe *ActiveUniverse,
	persistence []PersistenceItem,
	hooks []HookEntry,
) []AppLeftoverBundle {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir == "" {
		return nil
	}

	groups := make(map[string]*rawBundleCollector)

	ensureGroup := func(rawName string) *rawBundleCollector {
		key, disp, prod := canonicalizeEntity(rawName)
		g, ok := groups[key]
		if !ok {
			g = &rawBundleCollector{
				canonicalKey: key,
				displayName:  disp,
				prod:         prod,
				seenPaths:    make(map[string]bool),
			}
			groups[key] = g
		}
		if prod != nil && g.prod == nil {
			g.prod = prod
			g.displayName = prod.DisplayName
		}
		return g
	}

	addDirFootprint := func(kind, name, fullPath string) {
		if universe.MatchActiveOwner(name, fullPath) != "" {
			return
		}
		g := ensureGroup(name)
		if g.seenPaths[fullPath] {
			return
		}
		g.seenPaths[fullPath] = true

		m := quickMeasureDir(fullPath, 2500)
		if m.reviewReason != "" {
			g.reviewReason = m.reviewReason
		}
		if looksSensitiveConfigDir(m.topChildren) {
			g.hasSensitive = true
		}
		for _, c := range m.topChildren {
			if len(g.topChildren) < 5 {
				g.topChildren = appendUniqueStr(g.topChildren, c)
			}
		}
		if m.modTime.After(g.latestMod) {
			g.latestMod = m.modTime
		}

		g.footprints = append(g.footprints, BundleFootprint{
			Kind:      kind,
			Path:      fullPath,
			SizeBytes: m.sizeBytes,
			FileCount: m.fileCount,
			ModTime:   formatModDate(m.modTime),
		})
	}

	addFileFootprint := func(kind, name, fullPath string) {
		if universe.MatchActiveOwner(name, fullPath) != "" {
			return
		}
		info, err := os.Lstat(fullPath)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			return
		}
		g := ensureGroup(name)
		if g.seenPaths[fullPath] {
			return
		}
		g.seenPaths[fullPath] = true
		if info.ModTime().After(g.latestMod) {
			g.latestMod = info.ModTime()
		}
		g.footprints = append(g.footprints, BundleFootprint{
			Kind:      kind,
			Path:      fullPath,
			SizeBytes: info.Size(),
			FileCount: 1,
			ModTime:   formatModDate(info.ModTime()),
		})
	}

	// 1. Primary source A: $HOME/.* directories
	if entries, err := os.ReadDir(homeDir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if !strings.HasPrefix(name, ".") || name == "." || name == ".." || !ent.IsDir() {
				continue
			}
			if protectedHomeEntries[strings.ToLower(name)] {
				continue
			}
			fullPath := filepath.Join(homeDir, name)
			if info, err := os.Lstat(fullPath); err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			addDirFootprint("dotdir", name, fullPath)
		}
	}

	// 2. Primary source B: ~/Library/Application Support/*
	appSupportDir := filepath.Join(homeDir, "Library", "Application Support")
	if entries, err := os.ReadDir(appSupportDir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			lower := strings.ToLower(name)
			if strings.HasPrefix(name, ".") || strings.HasPrefix(lower, "com.apple.") || protectedAppSupportEntries[lower] || !ent.IsDir() {
				continue
			}
			fullPath := filepath.Join(appSupportDir, name)
			if info, err := os.Lstat(fullPath); err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			addDirFootprint("app_support", name, fullPath)
		}
	}

	// 3. Primary source C: Broken user-level LaunchAgents (100% dead & passwordless)
	for _, p := range persistence {
		if !p.SafeToClean || !p.BinaryMissing || p.RequiresSudo || p.Kind != "launch_agent" || universe.MatchActiveOwner(p.Label, p.Path) != "" {
			continue
		}
		g := ensureGroup(p.Label)
		if g.seenPaths[p.Path] {
			continue
		}
		g.seenPaths[p.Path] = true
		g.hasBrokenLA = true
		var modTime time.Time
		if info, err := os.Stat(p.Path); err == nil {
			modTime = info.ModTime()
			if modTime.After(g.latestMod) {
				g.latestMod = modTime
			}
		}
		g.footprints = append(g.footprints, BundleFootprint{
			Kind:       "launch_agent",
			Path:       p.Path,
			Label:      p.Label,
			Executable: p.Executable,
			SizeBytes:  p.SizeBytes,
			FileCount:  1,
			ModTime:    formatModDate(modTime),
		})
	}

	// 4. Secondary Library sources: correlate with existing entities, known catalog products,
	// or large (>=256 KB) orphaned Containers / Caches / SavedState / HTTPStorages.
	libDir := filepath.Join(homeDir, "Library")
	secondaryDirs := []struct {
		kind  string
		dir   string
		files bool // true for Preferences/*.plist
	}{
		{"preferences", filepath.Join(libDir, "Preferences"), true},
		{"saved_state", filepath.Join(libDir, "Saved Application State"), false},
		{"http_storage", filepath.Join(libDir, "HTTPStorages"), false},
		{"logs", filepath.Join(libDir, "Logs"), false},
		{"webkit", filepath.Join(libDir, "WebKit"), false},
		{"caches", filepath.Join(libDir, "Caches"), false},
		{"containers", filepath.Join(libDir, "Containers"), false},
	}

	for _, sec := range secondaryDirs {
		entries, err := os.ReadDir(sec.dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			name := ent.Name()
			if isSkippableSecondaryName(name, sec.files) {
				continue
			}
			fullPath := filepath.Join(sec.dir, name)
			if universe.MatchActiveOwner(name, fullPath) != "" {
				continue
			}

			key, _, prod := canonicalizeEntity(name)
			_, alreadyGrouped := groups[key]

			if sec.files {
				if ent.IsDir() {
					continue
				}
				// Only attach Preferences plists that match a discovered entity or a known catalog product
				if alreadyGrouped || prod != nil {
					addFileFootprint(sec.kind, name, fullPath)
				}
				continue
			}

			if !ent.IsDir() {
				continue
			}
			if info, err := os.Lstat(fullPath); err != nil || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if alreadyGrouped || prod != nil {
				addDirFootprint(sec.kind, name, fullPath)
				continue
			}
			// Standalone secondary dir (no dotdir/AppSupport/catalog hit): only surface substantial (>=256KB)
			// reverse-DNS orphaned Containers / SavedState / HTTPStorages / Caches
			if (sec.kind == "containers" || sec.kind == "saved_state" || sec.kind == "http_storage" || sec.kind == "caches") && looksLikeReverseDNS(strings.ToLower(name)) {
				if quickMeasureDir(fullPath, 800).sizeBytes >= 256*1024 {
					addDirFootprint(sec.kind, name, fullPath)
				}
			}
		}
	}

	// 5. Score & classify every collected entity into Tier 1 / Tier 2 / Tier 3
	var bundles []AppLeftoverBundle
	seq := 0
	for _, g := range groups {
		if len(g.footprints) == 0 || universe.IsKept(g.canonicalKey) {
			continue
		}
		b := finalizeBundle(g, universe)
		seq++
		b.ID = fmt.Sprintf("bundle-%d", seq)
		bundles = append(bundles, b)
	}

	tierRank := map[string]int{"confirmed": 0, "uninstalled_app": 1, "review": 2}
	sort.Slice(bundles, func(i, j int) bool {
		if tierRank[bundles[i].Tier] != tierRank[bundles[j].Tier] {
			return tierRank[bundles[i].Tier] < tierRank[bundles[j].Tier]
		}
		if bundles[i].Score != bundles[j].Score {
			return bundles[i].Score > bundles[j].Score
		}
		if bundles[i].TotalBytes != bundles[j].TotalBytes {
			return bundles[i].TotalBytes > bundles[j].TotalBytes
		}
		return strings.ToLower(bundles[i].DisplayName) < strings.ToLower(bundles[j].DisplayName)
	})

	_ = ctx
	_ = hooks
	return bundles
}

// A cached scan is no longer sufficient if a folder filled up or a job was reloaded.
func ValidateBundleCleanup(ctx context.Context, bundles []AppLeftoverBundle) error {
	var loaded map[string]bool
	for _, b := range bundles {
		for _, fp := range b.Footprints {
			if err := ctx.Err(); err != nil {
				return err
			}
			if fp.Kind == "launch_agent" {
				if loaded == nil {
					loaded = listLoadedLaunchLabels(ctx)
				}
				info, err := os.Lstat(fp.Path)
				if err != nil || !info.Mode().IsRegular() {
					return fmt.Errorf("无法核实自启配置 %s，请重新扫描", fp.Label)
				}
				p, err := parseLaunchPlist(ctx, fp.Path)
				safe, _ := p.missingTargetRisk(loaded)
				if err != nil || !safe || p.Label != fp.Label || p.executable() != fp.Executable {
					return fmt.Errorf("自启项 %s 的状态已变化或无法核实，请重新扫描", fp.Label)
				}
			} else if b.Tier == "confirmed" {
				m := quickMeasureDir(fp.Path, 2500)
				if m.reviewReason != "" || m.fileCount != 0 || time.Since(m.modTime) < 7*24*time.Hour {
					return fmt.Errorf("无法确认 %s 仍为空目录，请重新扫描", fp.Path)
				}
			}
		}
	}
	return ctx.Err()
}

func finalizeBundle(g *rawBundleCollector, universe *ActiveUniverse) AppLeftoverBundle {
	var totalBytes int64
	totalFiles := 0
	kindSet := make(map[string]bool)
	hasDesktopDir := false
	allEmptyDirs := g.reviewReason == ""

	for _, fp := range g.footprints {
		totalBytes += fp.SizeBytes
		totalFiles += fp.FileCount
		kindSet[fp.Kind] = true
		if fp.Kind != "dotdir" {
			hasDesktopDir = true
		}
		if fp.Kind == "launch_agent" || fp.FileCount > 0 {
			allEmptyDirs = false
		}
	}

	// Sort footprints nicely: launch_agent -> app_support -> dotdir -> preferences -> others
	fpRank := map[string]int{
		"launch_agent": 0, "app_support": 1, "dotdir": 2, "preferences": 3,
		"containers": 4, "caches": 5, "http_storage": 6, "logs": 7, "webkit": 8, "saved_state": 9,
	}
	sort.Slice(g.footprints, func(i, j int) bool {
		if fpRank[g.footprints[i].Kind] != fpRank[g.footprints[j].Kind] {
			return fpRank[g.footprints[i].Kind] < fpRank[g.footprints[j].Kind]
		}
		return g.footprints[i].SizeBytes > g.footprints[j].SizeBytes
	})

	ageDays := 0
	if !g.latestMod.IsZero() {
		ageDays = int(time.Since(g.latestMod).Hours() / 24)
		if ageDays < 0 {
			ageDays = 0
		}
	}

	siblingApp := ""
	if g.prod != nil && g.prod.SiblingFamily != "" {
		siblingApp = findSiblingMatch(g.prod.SiblingFamily, universe.inv.appNames)
	} else {
		siblingApp = findSiblingMatch(normalizeToken(g.canonicalKey), universe.inv.appNames)
	}
	siblingNote := ""
	if siblingApp != "" {
		siblingNote = fmt.Sprintf("检测到同厂兄弟版仍在用：%s", siblingApp)
	}

	var evidenceTags []string
	evidenceTags = append(evidenceTags, "未找到已安装对应软件")
	if len(g.footprints) >= 2 {
		evidenceTags = append(evidenceTags, fmt.Sprintf("跨 %d 处位置残留", len(g.footprints)))
	}
	if kindSet["preferences"] {
		evidenceTags = append(evidenceTags, "含偏好设置 plist")
	}
	if g.hasBrokenLA {
		evidenceTags = append(evidenceTags, "含失效自启项")
	}
	if allEmptyDirs && totalFiles == 0 {
		evidenceTags = append(evidenceTags, "0 文件空壳")
	} else if ageDays >= 30 {
		evidenceTags = append(evidenceTags, fmt.Sprintf("已 %d 天未动", ageDays))
	}
	if g.reviewReason != "" {
		evidenceTags = append(evidenceTags, g.reviewReason)
	}
	if siblingApp != "" {
		evidenceTags = append(evidenceTags, "兄弟版在用："+siblingApp)
	}

	// --- Tier 1: Confirmed Zero-Risk Dead Items ---
	if g.hasBrokenLA && len(kindSet) == 1 && siblingApp == "" {
		return AppLeftoverBundle{
			CanonicalKey:  g.canonicalKey,
			DisplayName:   g.displayName,
			Tier:          "confirmed",
			Confidence:    "high",
			Score:         120,
			SummaryBadge:  "失效自启 · 建议一键清理",
			Advice:        "未找到目标程序，且自启项未加载。清理会将自启配置移入废纸篓。",
			EvidenceTags:  evidenceTags,
			TotalBytes:    totalBytes,
			FileCount:     totalFiles,
			LatestModTime: formatModDate(g.latestMod),
			SiblingNote:   siblingNote,
			TopChildren:   g.topChildren,
			Footprints:    g.footprints,
		}
	}

	if allEmptyDirs && totalFiles == 0 && siblingApp == "" && ageDays >= 7 && !g.latestMod.IsZero() {
		return AppLeftoverBundle{
			CanonicalKey:  g.canonicalKey,
			DisplayName:   g.displayName,
			Tier:          "confirmed",
			Confidence:    "high",
			Score:         110,
			SummaryBadge:  "空壳目录 · 建议一键清理",
			Advice:        "完全空目录（0 个文件）且无对应已安装软件，可放心免密一键移入废纸篓。",
			EvidenceTags:  evidenceTags,
			TotalBytes:    totalBytes,
			FileCount:     totalFiles,
			LatestModTime: formatModDate(g.latestMod),
			TopChildren:   g.topChildren,
			Footprints:    g.footprints,
		}
	}

	// --- Multi-Signal Evidence Scoring for Tier 2 vs Tier 3 ---
	score := 0
	if g.prod != nil {
		score += 45
	}
	if len(kindSet) >= 2 {
		score += 35
	}
	if hasDesktopDir {
		score += 25
	}
	if g.hasBrokenLA {
		score += 25
	}
	if ageDays >= 30 {
		score += 15
	}

	// Caution signals
	if g.reviewReason != "" {
		score -= 50
	}
	if siblingApp != "" {
		if g.prod != nil && len(g.prod.BundleIDPrefixes) > 0 && (kindSet["preferences"] || len(kindSet) >= 2) {
			// Distinct known sibling product (e.g. TRAE SOLO plist while Trae CN is installed)
			score -= 15
		} else {
			score -= 35
		}
	}
	if len(kindSet) == 1 && kindSet["dotdir"] && g.prod == nil && ageDays <= 7 {
		score -= 30
	}
	if len(g.footprints) == 1 && g.prod == nil && g.hasSensitive {
		score -= 20
	}
	if len(g.footprints) == 1 && g.prod == nil && ageDays <= 3 && !g.latestMod.IsZero() {
		score -= 20
	}
	if len(g.footprints) == 1 && g.prod == nil && totalBytes < 4096 {
		score -= 10
	}

	tier := "review"
	confidence := "low"
	badge := "未知工具 · 谨慎核对"
	advice := "未能确认归属的目录，建议核对内容；如仍在使用可点「我还在用」隐藏。"

	// A catalog name alone cannot establish that an app has been removed.
	hasEvidence := len(kindSet) >= 2 || g.hasBrokenLA
	if !hasEvidence && kindSet["preferences"] {
		for _, fp := range g.footprints {
			id := strings.TrimSuffix(strings.ToLower(filepath.Base(fp.Path)), ".plist")
			if lookupProductByID(id) != nil {
				hasEvidence = true
				break
			}
		}
	}
	if g.reviewReason != "" {
		badge = "需要确认 · 建议保留"
		advice = g.reviewReason + "，请核对后再决定。"
	} else if !hasEvidence && g.prod != nil && siblingApp == "" {
		badge = "仅名称匹配 · 需要确认"
		advice = "只有名称匹配，无法判断工具是否仍在使用，建议保留并核对。"
	} else if hasEvidence && score >= 35 {
		tier = "uninstalled_app"
		if score >= 75 {
			confidence = "high"
		} else {
			confidence = "medium"
		}
		if siblingApp != "" {
			badge = "已卸载兄弟版 · 建议核对"
			advice = fmt.Sprintf("检测到同厂 %s 仍在用，但此项属于已卸载的独立版本残留，确认不再需要后可整套移入废纸篓。", siblingApp)
		} else {
			badge = "已卸载 · 建议清理"
			if len(g.footprints) >= 2 {
				advice = fmt.Sprintf("未检测到已安装的 %s 应用或 CLI，共发现 %d 处关联残留，可整套免密移入废纸篓。", g.displayName, len(g.footprints))
			} else {
				advice = fmt.Sprintf("未检测到已安装的 %s 应用，属于卸载后残留数据，确认不用可移入废纸篓。", g.displayName)
			}
		}
	} else {
		if siblingApp != "" {
			badge = "兄弟版共存 · 谨慎核对"
			advice = fmt.Sprintf("检测到同厂 %s 正在使用，可能共享配置，请仔细核对后再决定。", siblingApp)
		} else if ageDays <= 7 && !g.latestMod.IsZero() {
			badge = "近期有写入 · 谨慎核对"
			advice = "近 7 天内刚被写入过，可能是小工具或扩展的活跃数据；确认在用可点「我还在用」。"
		} else if g.hasSensitive {
			badge = "含鉴权/配置 · 谨慎核对"
			advice = "目录内含令牌或配置文件，且无桌面端残留特征，确认不再使用后再清理。"
		}
	}

	return AppLeftoverBundle{
		CanonicalKey:  g.canonicalKey,
		DisplayName:   g.displayName,
		Tier:          tier,
		Confidence:    confidence,
		Score:         score,
		SummaryBadge:  badge,
		Advice:        advice,
		EvidenceTags:  evidenceTags,
		TotalBytes:    totalBytes,
		FileCount:     totalFiles,
		LatestModTime: formatModDate(g.latestMod),
		SiblingNote:   siblingNote,
		TopChildren:   g.topChildren,
		Footprints:    g.footprints,
	}
}

func canonicalizeEntity(rawName string) (key string, display string, prod *ProductSignature) {
	if p := lookupKnownProduct(rawName); p != nil {
		return p.CanonicalKey, p.DisplayName, p
	}
	trimmed := strings.TrimSpace(rawName)
	trimmedNoExt := strings.TrimSuffix(trimmed, ".plist")
	trimmedNoExt = strings.TrimSuffix(trimmedNoExt, ".savedState")
	low := strings.ToLower(strings.TrimPrefix(trimmedNoExt, "."))

	if looksLikeReverseDNS(low) {
		parts := strings.Split(low, ".")
		// Pick the most descriptive non-generic segment (prefer last, fallback to penultimate)
		best := parts[len(parts)-1]
		if (genericMatchTokens[best] || len(best) < 3) && len(parts) >= 2 {
			best = parts[len(parts)-2]
		}
		return "rdns:" + low, trimmedNoExt, nil
	}

	norm := normalizeToken(low)
	if norm == "" {
		norm = low
	}
	disp := trimmedNoExt
	if strings.HasPrefix(disp, ".") {
		disp = trimmedNoExt // keep leading dot visible for unknown dotdirs like ".impeccable"
	}
	return norm, disp, nil
}

func isSkippableSecondaryName(name string, isPlistFile bool) bool {
	low := strings.ToLower(name)
	if strings.HasPrefix(low, ".") || strings.HasPrefix(low, "com.apple.") || strings.HasPrefix(low, "group.com.apple.") {
		return true
	}
	if isPlistFile && !strings.HasSuffix(low, ".plist") {
		return true
	}
	base := strings.TrimSuffix(low, ".plist")
	base = strings.TrimSuffix(base, ".savedstate")
	if base == "" || ignoredSecondaryLibraryNames[base] || protectedAppSupportEntries[base] {
		return true
	}
	// Skip purely numeric plists (e.g. "20524031221.plist")
	allDigits := true
	for _, r := range base {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	return allDigits
}

func looksLikeReverseDNS(s string) bool {
	if strings.Count(s, ".") < 2 {
		return false
	}
	for _, pref := range []string{"com.", "org.", "io.", "net.", "cn.", "ai.", "dev.", "app.", "md.", "me.", "co.", "tv.", "cc.", "gg."} {
		if strings.HasPrefix(s, pref) {
			return true
		}
	}
	return false
}

func discoverExtraSpotlightApps(ctx context.Context, homeDir string) []string {
	tctx, cancel := context.WithTimeout(ctx, 650*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(tctx, "/usr/bin/mdfind", `kMDItemContentType == "com.apple.application-bundle"`).Output()
	if err != nil {
		return nil
	}
	var extra []string
	stdHomeApps := filepath.Join(homeDir, "Applications") + "/"
	for _, line := range strings.Split(string(out), "\n") {
		p := strings.TrimSpace(line)
		if !strings.HasSuffix(p, ".app") {
			continue
		}
		if strings.HasPrefix(p, "/Applications/") || strings.HasPrefix(p, "/System/") || strings.HasPrefix(p, stdHomeApps) {
			continue
		}
		// Skip Trash, Xcode build products, node_modules, and Time Machine backups
		if strings.Contains(p, "/.Trash/") || strings.Contains(p, "/DerivedData/") ||
			strings.Contains(p, "/node_modules/") || strings.Contains(p, "/build/bin/") ||
			strings.Contains(p, "/Volumes/") {
			continue
		}
		extra = append(extra, p)
		if len(extra) >= 40 {
			break
		}
	}
	return extra
}

func collectRunningProcesses(ctx context.Context) map[string]bool {
	out := make(map[string]bool)
	tctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	raw, err := exec.CommandContext(tctx, "/bin/ps", "-eo", "comm=").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		p := strings.TrimSpace(line)
		if p == "" {
			continue
		}
		base := filepath.Base(p)
		n := normalizeToken(base)
		if len(n) >= 4 && !genericMatchTokens[n] {
			out[n] = true
		}
	}
	return out
}

func formatModDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

func appendUniqueStr(slice []string, s string) []string {
	for _, x := range slice {
		if x == s {
			return slice
		}
	}
	return append(slice, s)
}
