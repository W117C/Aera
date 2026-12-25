package audit

import "strings"

// ProductSignature defines a known macOS desktop/AI product so scattered footprints
// (dotdirs, Application Support, Preferences plists, Caches, HTTPStorages, LaunchAgents)
// can be grouped cleanly under one human-readable product card when the app is uninstalled.
type ProductSignature struct {
	CanonicalKey     string
	DisplayName      string
	BundleIDPrefixes []string // lowercase reverse-DNS prefixes or exact IDs
	FolderAliases    []string // lowercase folder/dotdir names (stripped of leading dot)
	SiblingFamily    string   // optional vendor family for sibling awareness (e.g. "trae", "qoder")
	IsDesktopApp     bool     // true if primarily a macOS desktop app (higher confidence when uninstalled)
}

var knownProductCatalog = []ProductSignature{
	{
		CanonicalKey:     "qoder",
		DisplayName:      "Qoder",
		BundleIDPrefixes: []string{"com.qoder.", "com.alibaba.qoder", "ai.qoder."},
		FolderAliases:    []string{"qoder", "qoder-cli", "qodercli", "qodersec"},
		SiblingFamily:    "qoder",
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "qoder-cn",
		DisplayName:      "Qoder CN",
		BundleIDPrefixes: []string{"com.qoder.cn", "cn.qoder."},
		FolderAliases:    []string{"qoder cn", "qoder-cn"},
		SiblingFamily:    "qoder",
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "obsidian",
		DisplayName:      "Obsidian",
		BundleIDPrefixes: []string{"md.obsidian"},
		FolderAliases:    []string{"obsidian"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "trae-solo",
		DisplayName:      "TRAE SOLO",
		BundleIDPrefixes: []string{"cn.trae.solo", "com.trae.solo"},
		FolderAliases:    []string{"trae solo", "trae-solo", "trae solo cn", "trae-solo-cn"},
		SiblingFamily:    "trae",
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "trae-cn",
		DisplayName:      "Trae CN",
		BundleIDPrefixes: []string{"cn.trae.app"},
		FolderAliases:    []string{"trae cn", "trae-cn"},
		SiblingFamily:    "trae",
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "firefox",
		DisplayName:      "Firefox",
		BundleIDPrefixes: []string{"org.mozilla.firefox"},
		FolderAliases:    []string{"firefox"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "microsoft-edge",
		DisplayName:      "Microsoft Edge",
		BundleIDPrefixes: []string{"com.microsoft.edgemac"},
		FolderAliases:    []string{"microsoft edge", "microsoftedge"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "hatch",
		DisplayName:      "Hatch",
		BundleIDPrefixes: []string{"com.hatch.", "app.hatch.", "io.hatch."},
		FolderAliases:    []string{"hatch"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "tmeet",
		DisplayName:      "TMeet",
		BundleIDPrefixes: []string{"com.tmeet.", "com.tencent.tmeet"},
		FolderAliases:    []string{"tmeet"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "cherrystudio",
		DisplayName:      "Cherry Studio",
		BundleIDPrefixes: []string{"com.cherryai.cherrystudio", "com.kangfenmao.cherrystudio"},
		FolderAliases:    []string{"cherry studio", "cherrystudio", "cherry-studio"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "webcastmate",
		DisplayName:      "抖音直播伴侣",
		BundleIDPrefixes: []string{"com.bytedance.webcastmate"},
		FolderAliases:    []string{"webcastmate", "抖音直播伴侣"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "hermes",
		DisplayName:      "Hermes",
		BundleIDPrefixes: []string{"com.hermes.", "ai.hermes."},
		FolderAliases:    []string{"hermes"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "orca",
		DisplayName:      "Orca",
		BundleIDPrefixes: []string{"com.stablyai.orca"},
		FolderAliases:    []string{"orca"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "todesktop",
		DisplayName:      "ToDesk",
		BundleIDPrefixes: []string{"com.youqu.todesk"},
		FolderAliases:    []string{"todesk"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "cleanmymac",
		DisplayName:      "CleanMyMac",
		BundleIDPrefixes: []string{"com.macpaw.cleanmymac"},
		FolderAliases:    []string{"cleanmymac", "cleanmymac x", "cleanmymac 5"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "lmstudio",
		DisplayName:      "LM Studio",
		BundleIDPrefixes: []string{"ai.elementlabs.lmstudio"},
		FolderAliases:    []string{"lmstudio", "lm studio", "lm-studio"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "cline",
		DisplayName:      "Cline",
		BundleIDPrefixes: []string{"bot.cline.", "ai.cline."},
		FolderAliases:    []string{"cline"},
		IsDesktopApp:     false,
	},
	{
		CanonicalKey:     "grok",
		DisplayName:      "Grok",
		BundleIDPrefixes: []string{"ai.x.grok"},
		FolderAliases:    []string{"grok"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "tianshu",
		DisplayName:      "Tianshu",
		BundleIDPrefixes: []string{"com.tianshu."},
		FolderAliases:    []string{"tianshu"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "workbuddy-ai-legacy",
		DisplayName:      "WorkBuddy AI（旧版）",
		BundleIDPrefixes: []string{"com.workbuddy.workbuddy-ai"},
		FolderAliases:    []string{"workbuddy-ai", "workbuddy ai"},
		SiblingFamily:    "workbuddy",
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "egoupdater",
		DisplayName:      "EgoUpdater (Citro Labs)",
		BundleIDPrefixes: []string{"com.citrolabs.egoupdater", "com.citrolabs.keystone"},
		FolderAliases:    []string{"egoupdater", "citro labs"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "manus",
		DisplayName:      "Manus",
		BundleIDPrefixes: []string{"ai.manus.", "im.manus."},
		FolderAliases:    []string{"manus"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "kimi",
		DisplayName:      "Kimi",
		BundleIDPrefixes: []string{"com.moonshot.kimi"},
		FolderAliases:    []string{"kimi"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "cursor",
		DisplayName:      "Cursor",
		BundleIDPrefixes: []string{"com.todesktop.230313mzl4w4u92", "com.cursor."},
		FolderAliases:    []string{"cursor"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "windsurf",
		DisplayName:      "Windsurf",
		BundleIDPrefixes: []string{"com.exafunction.windsurf"},
		FolderAliases:    []string{"windsurf", "codeium"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "zed",
		DisplayName:      "Zed",
		BundleIDPrefixes: []string{"dev.zed.zed"},
		FolderAliases:    []string{"zed"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "raycast",
		DisplayName:      "Raycast",
		BundleIDPrefixes: []string{"com.raycast.macos"},
		FolderAliases:    []string{"raycast"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "arc",
		DisplayName:      "Arc",
		BundleIDPrefixes: []string{"company.thebrowser.browser"},
		FolderAliases:    []string{"arc"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "warp",
		DisplayName:      "Warp",
		BundleIDPrefixes: []string{"dev.warp.warp-stable"},
		FolderAliases:    []string{"warp"},
		IsDesktopApp:     true,
	},
	{
		CanonicalKey:     "tokscale",
		DisplayName:      "tokscale",
		BundleIDPrefixes: []string{"com.tokscale."},
		FolderAliases:    []string{"tokscale"},
		IsDesktopApp:     false,
	},
	{
		CanonicalKey:     "freebuff",
		DisplayName:      "freebuff-cli",
		BundleIDPrefixes: []string{"com.freebuff."},
		FolderAliases:    []string{"freebuff", "freebuff-cli"},
		IsDesktopApp:     false,
	},
}

// lookupKnownProduct matches a raw directory/plist/bundleID name against the curated product catalog.
func lookupKnownProduct(rawName string) *ProductSignature {
	low := strings.ToLower(strings.TrimSpace(rawName))
	low = strings.TrimPrefix(low, ".")
	low = strings.TrimSuffix(low, ".plist")
	low = strings.TrimSuffix(low, ".savedstate")
	if low == "" {
		return nil
	}

	// Pass 1: exact bundle ID prefix match (longest prefix wins so "cn.trae.solo" beats "cn.trae")
	var bestBundle *ProductSignature
	bestLen := 0
	for i := range knownProductCatalog {
		p := &knownProductCatalog[i]
		for _, pref := range p.BundleIDPrefixes {
			prefClean := strings.TrimSuffix(pref, ".")
			if low == prefClean || strings.HasPrefix(low, pref) || strings.HasPrefix(low, prefClean+".") {
				if len(pref) > bestLen {
					bestBundle = p
					bestLen = len(pref)
				}
			}
		}
	}
	if bestBundle != nil {
		return bestBundle
	}

	// Pass 2: exact folder alias match (normalized or raw lowercase)
	norm := normalizeToken(low)
	for i := range knownProductCatalog {
		p := &knownProductCatalog[i]
		for _, alias := range p.FolderAliases {
			if low == alias || (norm != "" && norm == normalizeToken(alias)) {
				return p
			}
		}
	}
	return nil
}
