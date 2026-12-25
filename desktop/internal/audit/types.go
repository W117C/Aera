package audit

// OrphanCandidate represents a $HOME dotdir or ~/Library/Application Support directory
// discovered by Layer 2 read-only audit (surfaced in Expert View).
type OrphanCandidate struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`   // "dotdir" | "app_support"
	Status      string   `json:"status"` // "orphaned" | "empty" | "sibling" | "active"
	SafeToClean bool     `json:"safe_to_clean"`
	Advice      string   `json:"advice"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	SizeBytes   int64    `json:"size_bytes"`
	FileCount   int      `json:"file_count"`
	ModTime     string   `json:"mod_time"`
	Evidence    string   `json:"evidence"`
	SiblingNote string   `json:"sibling_note,omitempty"`
	TopChildren []string `json:"top_children,omitempty"`
}

// PersistenceItem represents a LaunchAgent, LaunchDaemon, HAL audio driver, or orphan pkgutil receipt.
type PersistenceItem struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"` // "launch_agent" | "launch_daemon" | "hal_driver" | "pkg_receipt"
	SafeToClean   bool   `json:"safe_to_clean"`
	Label         string `json:"label"`
	Path          string `json:"path"`
	Executable    string `json:"executable,omitempty"`
	BinaryMissing bool   `json:"binary_missing"`
	KeepAlive     bool   `json:"keep_alive"`
	StartInterval int    `json:"start_interval,omitempty"`
	RunAtLoad     bool   `json:"run_at_load"`
	Loaded        bool   `json:"loaded"`
	RequiresSudo  bool   `json:"requires_sudo"`
	SizeBytes     int64  `json:"size_bytes"`
	RiskNote      string `json:"risk_note"`
}

// HookEntry represents a discovered AI Agent hook, statusLine override, MCP server, or dead shell rc line.
type HookEntry struct {
	ID          string `json:"id"`
	SafeToClean bool   `json:"safe_to_clean"`
	Tool        string `json:"tool"` // "Claude" | "Codex" | "Cursor" | "Gemini" | "Shell"
	SourceFile  string `json:"source_file"`
	Section     string `json:"section"`  // "hooks" | "statusLine" | "mcpServers" | "shell_rc"
	KeyPath     string `json:"key_path"` // JSON key path or line number
	Command     string `json:"command"`
	TargetBin   string `json:"target_bin,omitempty"`
	Status      string `json:"status"` // "dead" | "external" | "active"
	Reason      string `json:"reason"`
	LineNumber  int    `json:"line_number,omitempty"`
}

// HookDiffPreview summarizes exact before/after text for user review before patching a config file.
type HookDiffPreview struct {
	SourceFile string `json:"source_file"`
	Before     string `json:"before"`
	After      string `json:"after"`
	Removed    int    `json:"removed"`
}

// HookApplyResult records created backups so the user can 1-click rollback any edit.
type HookApplyResult struct {
	UpdatedFiles []string          `json:"updated_files"`
	Backups      map[string]string `json:"backups"` // originalPath -> backupPath
	RemovedCount int               `json:"removed_count"`
}

// GlobalCLITool represents a globally installed npm/pnpm/uv/local-bin CLI tool and any linked dotdir.
type GlobalCLITool struct {
	ID           string `json:"id"`
	Manager      string `json:"manager"` // "npm" | "pnpm" | "uv" | "local_bin"
	Name         string `json:"name"`
	Version      string `json:"version,omitempty"`
	Path         string `json:"path"`
	SizeBytes    int64  `json:"size_bytes"`
	LinkedDotdir string `json:"linked_dotdir,omitempty"`
	LinkedBytes  int64  `json:"linked_bytes,omitempty"`
	UninstallCmd string `json:"uninstall_cmd"`
}

// BundleFootprint represents one discovered leftover path or broken user LaunchAgent belonging to an entity.
type BundleFootprint struct {
	Kind       string `json:"kind"` // "dotdir" | "app_support" | "preferences" | "caches" | "logs" | "http_storage" | "saved_state" | "webkit" | "containers" | "launch_agent"
	Path       string `json:"path"`
	Label      string `json:"label,omitempty"`
	Executable string `json:"executable,omitempty"`
	SizeBytes  int64  `json:"size_bytes"`
	FileCount  int    `json:"file_count"`
	ModTime    string `json:"mod_time"`
}

// AppLeftoverBundle groups all scattered footprints of one uninstalled app or unknown tool into a single reviewable card.
type AppLeftoverBundle struct {
	ID            string            `json:"id"`
	CanonicalKey  string            `json:"canonical_key"`
	DisplayName   string            `json:"display_name"`
	Tier          string            `json:"tier"`       // "confirmed" | "uninstalled_app" | "review"
	Confidence    string            `json:"confidence"` // "high" | "medium" | "low"
	Score         int               `json:"score"`
	SummaryBadge  string            `json:"summary_badge"`
	Advice        string            `json:"advice"`
	EvidenceTags  []string          `json:"evidence_tags"`
	TotalBytes    int64             `json:"total_bytes"`
	FileCount     int               `json:"file_count"`
	LatestModTime string            `json:"latest_mod_time"`
	SiblingNote   string            `json:"sibling_note,omitempty"`
	TopChildren   []string          `json:"top_children,omitempty"`
	Footprints    []BundleFootprint `json:"footprints"`
	RequiresSudo  bool              `json:"requires_sudo"`
}

// AuditKeepEntry records an entity the user explicitly marked "still in use / ignore".
type AuditKeepEntry struct {
	Key         string `json:"key"`
	DisplayName string `json:"display_name"`
	AddedAt     string `json:"added_at"`
}

// BundleCleanResult summarizes moving one or more AppLeftoverBundles to Trash.
type BundleCleanResult struct {
	CleanedBundles int               `json:"cleaned_bundles"`
	RemovedPaths   []string          `json:"removed_paths"`
	Failed         map[string]string `json:"failed,omitempty"`
	FreedBytes     int64             `json:"freed_bytes"`
}

// FullAuditSnapshot aggregates all Layer 2 audit engines (strictly read-only).
type FullAuditSnapshot struct {
	Bundles     []AppLeftoverBundle `json:"bundles"`
	KeptItems   []AuditKeepEntry    `json:"kept_items"`
	Orphans     []OrphanCandidate   `json:"orphans"`
	Persistence []PersistenceItem   `json:"persistence"`
	Hooks       []HookEntry         `json:"hooks"`
	GlobalCLIs  []GlobalCLITool     `json:"global_clis"`
	DurationMs  int64               `json:"duration_ms"`
}
