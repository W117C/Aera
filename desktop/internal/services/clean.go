package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/aera-app/aera/desktop/internal/runner"
	"github.com/tw93/mole/pkg/analyzecore"
)

// CleanItem is one concrete reclaimable candidate discovered by Mole's clean, purge, or installer engines.
type CleanItem struct {
	ID              string `json:"id"`
	Source          string `json:"source"` // "clean" | "purge" | "installer"
	Section         string `json:"section"`
	Path            string `json:"path"`
	SizeBytes       int64  `json:"size_bytes"`
	SizeKnown       bool   `json:"size_known"`
	Count           int    `json:"count"`
	CoveredBy       string `json:"covered_by,omitempty"`
	RequiresSudo    bool   `json:"requires_sudo"`
	DefaultSelected bool   `json:"default_selected"`
	ProjectPath     string `json:"project_path,omitempty"`
	ProjectName     string `json:"project_name,omitempty"`
	ArtifactName    string `json:"artifact_name,omitempty"`
	SourceLabel     string `json:"source_label,omitempty"`
	Recent          bool   `json:"recent,omitempty"`
	AgeLabel        string `json:"age_label,omitempty"`
}

// CleanScanResult is the unified 3-tier scan result merging Caches + Project Artifacts + Installers.
type CleanScanResult struct {
	Categories     []UnifiedCategory `json:"categories"`
	TotalBytes     int64             `json:"total_bytes"`
	TotalItems     int               `json:"total_items"`
	CategoryCount  int               `json:"category_count"`
	Partial        bool              `json:"partial"`
	SystemIncluded bool              `json:"system_included"`
	DurationMs     int64             `json:"duration_ms"`
}

// CleanExecuteResult summarizes an execution across clean + purge + installer engines.
type CleanExecuteResult struct {
	FreedBytes     int64    `json:"freed_bytes"`
	ItemsCleaned   int      `json:"items_cleaned"`
	Categories     int      `json:"categories"`
	SystemIncluded bool     `json:"system_included"`
	MoveToTrash    bool     `json:"move_to_trash"`
	DryRun         bool     `json:"dry_run"`
	ExcludedCount  int      `json:"excluded_count"`
	SkippedRunning int      `json:"skipped_running"`
	RunningApps    []string `json:"running_apps,omitempty"`
	BlockedSafe    int      `json:"blocked_safe"`
	BlockedReasons []string `json:"blocked_reasons,omitempty"`
	FailedCount    int      `json:"failed_count"`
	DurationMs     int64    `json:"duration_ms"`
}

// CleanProgressEvent streams live section scan progress to the UI.
type CleanProgressEvent struct {
	Phase   string `json:"phase"`            // "scan" | "execute"
	Source  string `json:"source,omitempty"` // "clean" | "purge" | "installer"
	Index   int    `json:"index"`
	Section string `json:"section"`
	Done    bool   `json:"done,omitempty"`
}

// CleanService orchestrates Mole's clean, purge, and installer bridges into one unified 8-category tree.
type CleanService struct {
	hub      *Hub
	runner   *runner.Runner
	mu       sync.RWMutex
	lastScan *CleanScanResult
	lastRaw  []CleanItem

	// Optional hooks for deterministic unit testing (nil uses real macOS/Mole implementations).
	homeDir     string
	trashFn     func(paths []string, sizes map[string]int64) analyzecore.TrashResult
	sudoFn      func(ctx context.Context, reason string) (bool, error)
	procSnapFn  func() string
	whitelistFn func() []string
	bridgeRunFn func(ctx context.Context, opts runner.RunOptions) error
}

func NewCleanService(hub *Hub, r *runner.Runner) *CleanService {
	return &CleanService{
		hub:    hub,
		runner: r,
	}
}

func (s *CleanService) LastScan() *CleanScanResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastScan
}

// Scan concurrently runs Mole's clean dry-run, purge dry-run, and installer discovery
// without deleting anything, then builds the sorted 3-tier tree (0 B items hidden).
func (s *CleanService) Scan(parent context.Context, includeSystem bool) (CleanScanResult, error) {
	ctx, done := s.hub.StartTask(parent, "clean")
	defer done()

	start := time.Now()
	s.hub.Log("clean", "info", "开始统一只读扫描（系统缓存 + 项目产物 + 安装包）")

	cleanArgs := []string{"scan"}
	authorizedSystem := false
	if includeSystem {
		ok, err := macos.EnsureSudoSession(ctx, "Aera 需要管理员权限以预览系统级缓存和孤立系统服务。")
		if err != nil {
			s.hub.Log("clean", "warn", fmt.Sprintf("管理员授权异常: %v，将仅扫描用户级项目", err))
		} else if ok {
			authorizedSystem = true
			cleanArgs = append(cleanArgs, "--include-system")
		} else {
			s.hub.Log("clean", "warn", "已取消管理员授权，跳过系统级扫描")
		}
	}

	var (
		mu             sync.Mutex
		allItems       []CleanItem
		cleanPartial   bool
		systemIncluded bool
		cleanErr       error
		wg             sync.WaitGroup
	)

	// 1. Mole Clean dry-run scan
	wg.Add(1)
	go func() {
		defer wg.Done()
		var localItems []CleanItem
		var summary struct {
			Partial        bool `json:"partial"`
			SystemIncluded bool `json:"system_included"`
		}
		err := s.runner.Run(ctx, runner.RunOptions{
			TaskID:  "clean-scan",
			Module:  "clean",
			Script:  "clean_bridge.sh",
			Args:    cleanArgs,
			Timeout: 6 * time.Minute,
			OnLog:   s.hub.AppendLog,
			OnEvent: func(ev runner.BridgeEvent) {
				switch ev.Type {
				case "section":
					var sec struct {
						Index int    `json:"index"`
						Name  string `json:"name"`
					}
					if json.Unmarshal(ev.Data, &sec) == nil {
						s.hub.Emit("aera:clean:progress", CleanProgressEvent{
							Phase:   "scan",
							Source:  "clean",
							Index:   sec.Index,
							Section: sec.Name,
						})
					}
				case "item":
					var item CleanItem
					if json.Unmarshal(ev.Data, &item) == nil {
						item.Source = "clean"
						// System sudo items default unchecked per Stage 1 approved rule.
						if item.RequiresSudo {
							item.DefaultSelected = false
						}
						localItems = append(localItems, item)
					}
				case "summary":
					_ = json.Unmarshal(ev.Data, &summary)
				}
			},
		})
		mu.Lock()
		cleanErr = err
		cleanPartial = summary.Partial
		systemIncluded = summary.SystemIncluded
		allItems = append(allItems, localItems...)
		mu.Unlock()
		s.hub.Emit("aera:clean:progress", CleanProgressEvent{
			Phase:  "scan",
			Source: "clean",
			Done:   true,
		})
	}()

	// 2. Mole Purge dry-run scan (Project build artifacts)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer s.hub.Emit("aera:clean:progress", CleanProgressEvent{
			Phase:  "scan",
			Source: "purge",
			Done:   true,
		})
		var localItems []CleanItem
		err := s.runner.Run(ctx, runner.RunOptions{
			TaskID:  "purge-scan",
			Module:  "purge",
			Script:  "purge_bridge.sh",
			Args:    []string{"scan"},
			Timeout: 3 * time.Minute,
			OnLog:   s.hub.AppendLog,
			OnEvent: func(ev runner.BridgeEvent) {
				if ev.Type == "item" {
					var item CleanItem
					if json.Unmarshal(ev.Data, &item) == nil {
						item.Source = "purge"
						localItems = append(localItems, item)
					}
				}
			},
		})
		if err != nil {
			s.hub.Log("purge", "warn", fmt.Sprintf("项目产物扫描跳过: %v", err))
			return
		}
		mu.Lock()
		allItems = append(allItems, localItems...)
		mu.Unlock()
	}()

	// 3. Mole Installer scan (.dmg / .pkg / .iso / .xip / installer .zip)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer s.hub.Emit("aera:clean:progress", CleanProgressEvent{
			Phase:  "scan",
			Source: "installer",
			Done:   true,
		})
		var localItems []CleanItem
		err := s.runner.Run(ctx, runner.RunOptions{
			TaskID:  "installer-scan",
			Module:  "installer",
			Script:  "installer_bridge.sh",
			Args:    []string{"scan"},
			Timeout: 2 * time.Minute,
			OnLog:   s.hub.AppendLog,
			OnEvent: func(ev runner.BridgeEvent) {
				if ev.Type == "item" {
					var item CleanItem
					if json.Unmarshal(ev.Data, &item) == nil {
						item.Source = "installer"
						item.DefaultSelected = false // Installers default unchecked per approved rule.
						localItems = append(localItems, item)
					}
				}
			},
		})
		if err != nil {
			s.hub.Log("installer", "warn", fmt.Sprintf("安装包扫描跳过: %v", err))
			return
		}
		mu.Lock()
		allItems = append(allItems, localItems...)
		mu.Unlock()
	}()

	wg.Wait()
	if err := ctx.Err(); err != nil {
		return CleanScanResult{}, err
	}
	if cleanErr != nil && len(allItems) == 0 {
		s.hub.Log("clean", "error", fmt.Sprintf("扫描失败: %v", cleanErr))
		return CleanScanResult{}, cleanErr
	}

	categories, totalBytes, totalItems := ClassifyUnifiedItems(allItems, true)
	result := CleanScanResult{
		Categories:     categories,
		TotalBytes:     totalBytes,
		TotalItems:     totalItems,
		CategoryCount:  len(categories),
		Partial:        cleanPartial,
		SystemIncluded: systemIncluded || authorizedSystem,
		DurationMs:     time.Since(start).Milliseconds(),
	}

	s.mu.Lock()
	cp := result
	s.lastScan = &cp
	s.lastRaw = append([]CleanItem(nil), allItems...)
	s.mu.Unlock()

	s.hub.Log("clean", "success", fmt.Sprintf("扫描完成（%dms）：%d 个分类，%d 项可释放", result.DurationMs, len(categories), totalItems))
	return result, nil
}

// PrecheckSelection runs Aera's 5-gate Go safety check + live running-app guard on the
// currently selected IDs (~5ms, zero disk writes) so the confirm dialog shows exact safety status.
func (s *CleanService) PrecheckSelection(selectedIDs []string) CleanPrecheckResult {
	selectedSet := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		selectedSet[id] = true
	}

	s.mu.RLock()
	raw := append([]CleanItem(nil), s.lastRaw...)
	s.mu.RUnlock()

	var picked []CleanItem
	for _, item := range raw {
		if selectedSet[item.ID] {
			picked = append(picked, item)
		}
	}

	home, _ := os.UserHomeDir()
	wlCfg, _ := NewWhitelistService("").Load()
	procs := SnapshotRunningProcesses()
	pre, _, _ := PrecheckCleanItems(picked, home, wlCfg.CleanPatterns, procs)
	return pre
}

// Execute dispatches user-selected items with Aera's 5-gate safety guard using strict exact-path allowlists:
//   - dryRun=true: runs full 5-gate pre-flight validation + size tally with ZERO disk modifications.
//   - moveToTrash=true (default safe mode): moves ONLY exact validated user paths straight into macOS
//     Finder Trash (reversible "Put Back"). NEVER permanently deletes anything and NEVER invokes clean_bridge.sh.
//   - moveToTrash=false (permanent mode): passes ONLY exact validated allowlisted paths via --paths-file
//     to clean/purge/installer bridges; if admin auth is canceled, system paths are dropped and never executed.
func (s *CleanService) Execute(parent context.Context, selectedIDs []string, includeSystem bool, moveToTrash bool, dryRun bool) (CleanExecuteResult, error) {
	ctx, done := s.hub.StartTask(parent, "clean")
	defer done()

	start := time.Now()
	selectedSet := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		selectedSet[id] = true
	}

	s.mu.RLock()
	raw := append([]CleanItem(nil), s.lastRaw...)
	s.mu.RUnlock()

	var picked []CleanItem
	unselectedCount := 0
	for _, item := range raw {
		if selectedSet[item.ID] {
			picked = append(picked, item)
		} else if item.Path != "" {
			unselectedCount++
		}
	}

	home := s.homeDir
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	var wlPatterns []string
	if s.whitelistFn != nil {
		wlPatterns = s.whitelistFn()
	} else {
		wlCfg, _ := NewWhitelistService("").Load()
		wlPatterns = wlCfg.CleanPatterns
	}
	var procs string
	if s.procSnapFn != nil {
		procs = s.procSnapFn()
	} else {
		procs = SnapshotRunningProcesses()
	}

	pre, safeUserItems, safeSudoItems := PrecheckCleanItems(picked, home, wlPatterns, procs)

	if pre.SkippedRunning > 0 {
		s.hub.Log("clean", "warn", fmt.Sprintf("安全守卫已自动跳过正在运行的应用缓存（%d 项：%s）", pre.SkippedRunning, strings.Join(pre.RunningApps, "、")))
	}
	if pre.BlockedSafe > 0 {
		s.hub.Log("clean", "warn", fmt.Sprintf("安全红线已拦截 %d 项高敏路径（%s）", pre.BlockedSafe, strings.Join(pre.BlockedReasons, "；")))
	}

	// Dry-Run simulation mode: zero disk writes, return verified safety report immediately.
	if dryRun {
		dryCount := pre.SafeCount
		dryBytes := pre.SafeBytes
		if moveToTrash && len(safeSudoItems) > 0 {
			// In Trash mode, system items are never permanently deleted; reflect only trashable user items.
			dryCount = len(safeUserItems)
			dryBytes = 0
			for _, it := range safeUserItems {
				if it.SizeKnown && it.SizeBytes > 0 && it.CoveredBy == "" {
					dryBytes += it.SizeBytes
				}
			}
			s.hub.Log("clean", "warn", fmt.Sprintf("移入废纸篓模式暂不支持系统级路径，已排除 %d 项系统级缓存", len(safeSudoItems)))
		}
		verb := "预计释放"
		if moveToTrash {
			verb = "预计移入废纸篓"
		}
		s.hub.Log("clean", "info", fmt.Sprintf("模拟试跑完成：通过校验 %d 项（%s %s），跳过运行中 %d 项，护栏拦截 %d 项（未修改任何文件）",
			dryCount, verb, formatOpLogBytes(dryBytes), pre.SkippedRunning, pre.BlockedSafe))
		return CleanExecuteResult{
			FreedBytes:     dryBytes,
			ItemsCleaned:   dryCount,
			SystemIncluded: !moveToTrash && includeSystem && pre.SudoCount > 0,
			MoveToTrash:    moveToTrash,
			DryRun:         true,
			ExcludedCount:  unselectedCount + pre.WhitelistSkip,
			SkippedRunning: pre.SkippedRunning,
			RunningApps:    pre.RunningApps,
			BlockedSafe:    pre.BlockedSafe,
			BlockedReasons: pre.BlockedReasons,
			DurationMs:     time.Since(start).Milliseconds(),
		}, nil
	}

	var totalFreed int64
	totalCleaned := 0
	failedCount := 0
	authorizedSystem := false

	// SAFE DEFAULT MODE (moveToTrash=true): ONLY move exact validated user-level paths into macOS Finder Trash.
	// NEVER falls through to permanent shell deletion, even when includeSystem=true!
	if moveToTrash {
		if len(safeSudoItems) > 0 {
			s.hub.Log("clean", "warn", fmt.Sprintf("「移入废纸篓」模式不支持系统级路径，已安全跳过 %d 项系统级缓存（如需清理系统级项，请切换为「彻底删除」模式）", len(safeSudoItems)))
		}
		if len(safeUserItems) > 0 {
			s.hub.Emit("aera:clean:progress", CleanProgressEvent{
				Phase:   "execute",
				Section: fmt.Sprintf("安全移入废纸篓（%d 项）", len(safeUserItems)),
			})
			paths := make([]string, 0, len(safeUserItems))
			sizes := make(map[string]int64, len(safeUserItems))
			seen := make(map[string]bool, len(safeUserItems))
			for _, item := range safeUserItems {
				if item.Path == "" || seen[item.Path] {
					continue
				}
				seen[item.Path] = true
				paths = append(paths, item.Path)
				if item.SizeKnown && item.SizeBytes > 0 && item.CoveredBy == "" {
					sizes[item.Path] = item.SizeBytes
				}
			}

			trashImpl := s.trashFn
			if trashImpl == nil {
				trashImpl = analyzecore.TrashPaths
			}
			tr := trashImpl(paths, sizes)
			totalCleaned += len(tr.RemovedPaths)
			failedCount += len(tr.Failed)
			for _, rp := range tr.RemovedPaths {
				totalFreed += sizes[rp]
			}
			if len(tr.RemovedPaths) > 0 {
				if s.trashFn == nil {
					AppendSafeCleanOpLog("CLEAN-TRASH", len(tr.RemovedPaths), totalFreed)
				}
				s.hub.Log("clean", "success", fmt.Sprintf("已安全移入废纸篓 %d 项（约 %s，清空废纸篓后释放空间），确认无误前随时可右键放回原处",
					len(tr.RemovedPaths), formatOpLogBytes(totalFreed)))
			}
			if len(tr.Failed) > 0 {
				s.hub.Log("clean", "warn", fmt.Sprintf("有 %d 项因权限或文件已消失未能移入废纸篓", len(tr.Failed)))
			}
		}

		res := CleanExecuteResult{
			FreedBytes:     totalFreed,
			ItemsCleaned:   totalCleaned,
			SystemIncluded: false,
			MoveToTrash:    true,
			DryRun:         false,
			ExcludedCount:  unselectedCount + pre.WhitelistSkip + len(safeSudoItems),
			SkippedRunning: pre.SkippedRunning,
			RunningApps:    pre.RunningApps,
			BlockedSafe:    pre.BlockedSafe,
			BlockedReasons: pre.BlockedReasons,
			FailedCount:    failedCount,
			DurationMs:     time.Since(start).Milliseconds(),
		}
		return res, nil
	}

	// PERMANENT DELETE MODE (moveToTrash=false): Strict exact-path allowlists ONLY (--paths-file).
	var (
		cleanUserPaths []string
		cleanSudoPaths []string
		purgePaths     []string
		installerPaths []string
	)
	seenPath := make(map[string]bool, len(safeUserItems)+len(safeSudoItems))
	addUnique := func(dst *[]string, p string) {
		if p == "" || seenPath[p] {
			return
		}
		seenPath[p] = true
		*dst = append(*dst, p)
	}

	for _, item := range safeUserItems {
		switch item.Source {
		case "purge":
			addUnique(&purgePaths, item.Path)
		case "installer":
			addUnique(&installerPaths, item.Path)
		default:
			addUnique(&cleanUserPaths, item.Path)
		}
	}
	if includeSystem {
		for _, item := range safeSudoItems {
			addUnique(&cleanSudoPaths, item.Path)
		}
	}

	// Request admin authorization strictly BEFORE executing any system paths; if canceled, drop all system paths.
	if len(cleanSudoPaths) > 0 {
		sudoImpl := s.sudoFn
		if sudoImpl == nil {
			sudoImpl = macos.EnsureSudoSession
		}
		ok, err := sudoImpl(ctx, "Aera 需要管理员权限以彻底删除所选系统级缓存。")
		if err == nil && ok {
			authorizedSystem = true
		} else {
			s.hub.Log("clean", "warn", fmt.Sprintf("已取消管理员授权，本次跳过 %d 项系统级路径", len(cleanSudoPaths)))
			cleanSudoPaths = nil
		}
	}

	runBridge := s.bridgeRunFn
	if runBridge == nil {
		runBridge = s.runner.Run
	}

	// 1. Run clean_bridge.sh execute with exact --paths-file allowlist (NEVER broad perform_cleanup!).
	cleanExecPaths := make([]string, 0, len(cleanUserPaths)+len(cleanSudoPaths))
	cleanExecPaths = append(cleanExecPaths, cleanUserPaths...)
	cleanExecPaths = append(cleanExecPaths, cleanSudoPaths...)
	if len(cleanExecPaths) > 0 {
		f, err := writeTempLines("aera-clean-paths-*.txt", cleanExecPaths)
		if err != nil {
			return CleanExecuteResult{}, err
		}
		defer func() { _ = os.Remove(f) }()

		args := []string{"execute", "--paths-file", f}
		if authorizedSystem && len(cleanSudoPaths) > 0 {
			args = append(args, "--include-system")
		}

		s.hub.Emit("aera:clean:progress", CleanProgressEvent{
			Phase:   "execute",
			Section: fmt.Sprintf("精确彻底删除（%d 项）", len(cleanExecPaths)),
		})
		var summary struct {
			FreedBytes   int64 `json:"freed_bytes"`
			ItemsCleaned int   `json:"items_cleaned"`
			FailedCount  int   `json:"failed_count"`
		}
		if err := runBridge(ctx, runner.RunOptions{
			TaskID:  "clean-exec",
			Module:  "clean",
			Script:  "clean_bridge.sh",
			Args:    args,
			Timeout: 10 * time.Minute,
			OnLog:   s.hub.AppendLog,
			OnEvent: func(ev runner.BridgeEvent) {
				if ev.Type == "summary" {
					_ = json.Unmarshal(ev.Data, &summary)
				}
			},
		}); err != nil {
			return CleanExecuteResult{}, err
		}
		totalFreed += summary.FreedBytes
		totalCleaned += summary.ItemsCleaned
		failedCount += summary.FailedCount
	}

	// 2. Run purge_bridge.sh for selected project build artifacts (permanent mode only).
	if len(purgePaths) > 0 {
		f, err := writeTempLines("aera-purge-paths-*.txt", purgePaths)
		if err != nil {
			return CleanExecuteResult{}, err
		}
		defer func() { _ = os.Remove(f) }()

		s.hub.Emit("aera:clean:progress", CleanProgressEvent{Phase: "execute", Section: "清理项目构建产物"})
		var summary struct {
			FreedBytes   int64 `json:"freed_bytes"`
			ItemsCleaned int   `json:"items_cleaned"`
		}
		if err := runBridge(ctx, runner.RunOptions{
			TaskID:  "purge-exec",
			Module:  "purge",
			Script:  "purge_bridge.sh",
			Args:    []string{"execute", "--paths-file", f},
			Timeout: 6 * time.Minute,
			OnLog:   s.hub.AppendLog,
			OnEvent: func(ev runner.BridgeEvent) {
				if ev.Type == "summary" {
					_ = json.Unmarshal(ev.Data, &summary)
				}
			},
		}); err != nil {
			return CleanExecuteResult{}, err
		}
		totalFreed += summary.FreedBytes
		totalCleaned += summary.ItemsCleaned
	}

	// 3. Run installer_bridge.sh for selected installers (permanent mode only).
	if len(installerPaths) > 0 {
		f, err := writeTempLines("aera-inst-paths-*.txt", installerPaths)
		if err != nil {
			return CleanExecuteResult{}, err
		}
		defer func() { _ = os.Remove(f) }()

		s.hub.Emit("aera:clean:progress", CleanProgressEvent{Phase: "execute", Section: "清理安装包"})
		var summary struct {
			FreedBytes   int64 `json:"freed_bytes"`
			ItemsCleaned int   `json:"items_cleaned"`
		}
		if err := runBridge(ctx, runner.RunOptions{
			TaskID:  "installer-exec",
			Module:  "installer",
			Script:  "installer_bridge.sh",
			Args:    []string{"execute", "--paths-file", f},
			Timeout: 5 * time.Minute,
			OnLog:   s.hub.AppendLog,
			OnEvent: func(ev runner.BridgeEvent) {
				if ev.Type == "summary" {
					_ = json.Unmarshal(ev.Data, &summary)
				}
			},
		}); err != nil {
			return CleanExecuteResult{}, err
		}
		totalFreed += summary.FreedBytes
		totalCleaned += summary.ItemsCleaned
	}

	res := CleanExecuteResult{
		FreedBytes:     totalFreed,
		ItemsCleaned:   totalCleaned,
		SystemIncluded: authorizedSystem,
		MoveToTrash:    false,
		DryRun:         false,
		ExcludedCount:  unselectedCount + pre.WhitelistSkip,
		SkippedRunning: pre.SkippedRunning,
		RunningApps:    pre.RunningApps,
		BlockedSafe:    pre.BlockedSafe,
		BlockedReasons: pre.BlockedReasons,
		FailedCount:    failedCount,
		DurationMs:     time.Since(start).Milliseconds(),
	}
	s.hub.Log("clean", "success", fmt.Sprintf("彻底删除完成（%dms）：处理 %d 项，释放 %s", res.DurationMs, res.ItemsCleaned, formatOpLogBytes(res.FreedBytes)))
	return res, nil
}

func writeTempLines(pattern string, lines []string) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	path := f.Name()
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
