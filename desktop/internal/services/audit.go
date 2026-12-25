package services

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/audit"
	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/tw93/mole/pkg/analyzecore"
)

// AuditService exposes Aera's Layer 2 Deep Audit Workbench with in-memory result caching.
type AuditService struct {
	hub        *Hub
	mu         sync.RWMutex
	lastResult *audit.FullAuditSnapshot
}

func NewAuditService(hub *Hub) *AuditService {
	return &AuditService{hub: hub}
}

// GetCached returns the last completed deep audit snapshot (0ms instant re-entry), or nil if none.
func (s *AuditService) GetCached() *audit.FullAuditSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.lastResult == nil {
		return nil
	}
	cp := *s.lastResult
	return &cp
}

func (s *AuditService) invalidateCache() {
	s.mu.Lock()
	s.lastResult = nil
	s.mu.Unlock()
}

// RunFullAudit executes all 4 read-only audit engines concurrently.
func (s *AuditService) RunFullAudit(parent context.Context) (audit.FullAuditSnapshot, error) {
	ctx, done := s.hub.StartTask(parent, "audit")
	defer done()

	start := time.Now()
	home, _ := os.UserHomeDir()
	s.hub.Log("audit", "info", "开始 Layer 2 深度残留审计（只读模式，全部项默认不勾选）")

	// Phase 1: fast concurrent scan of hooks, persistence, and global CLIs
	var (
		wgPhase1    sync.WaitGroup
		persistence []audit.PersistenceItem
		hooks       []audit.HookEntry
		globalCLIs  []audit.GlobalCLITool
	)

	wgPhase1.Add(3)
	go func() {
		defer wgPhase1.Done()
		persistence = audit.ScanPersistence(ctx, home)
	}()
	go func() {
		defer wgPhase1.Done()
		hooks = audit.ScanAIHooks(home)
	}()
	go func() {
		defer wgPhase1.Done()
		globalCLIs = audit.ScanGlobalCLIs(ctx, home)
	}()
	wgPhase1.Wait()

	// Phase 2: build ActiveUniverse ONCE and share across both bundle & orphan engines (zero duplicate app scan!)
	universe := audit.BuildActiveUniverse(ctx, home, nil, hooks, persistence, globalCLIs)

	var (
		wgPhase2 sync.WaitGroup
		bundles  []audit.AppLeftoverBundle
		orphans  []audit.OrphanCandidate
	)
	wgPhase2.Add(2)
	go func() {
		defer wgPhase2.Done()
		bundles = audit.ScanLeftoverBundles(ctx, home, universe, persistence, hooks)
	}()
	go func() {
		defer wgPhase2.Done()
		orphans = audit.ScanOrphansWithUniverse(home, universe)
	}()
	wgPhase2.Wait()

	if err := ctx.Err(); err != nil {
		return audit.FullAuditSnapshot{}, err
	}

	snap := audit.FullAuditSnapshot{
		Bundles:     bundles,
		KeptItems:   universe.KeptEntries(),
		Orphans:     orphans,
		Persistence: persistence,
		Hooks:       hooks,
		GlobalCLIs:  globalCLIs,
		DurationMs:  time.Since(start).Milliseconds(),
	}
	s.mu.Lock()
	cp := snap
	s.lastResult = &cp
	s.mu.Unlock()
	go debug.FreeOSMemory()

	s.hub.Log("audit", "success", fmt.Sprintf("深度审计完成（%dms）：应用残留组 %d、点目录 %d、自启/驱动 %d、AI 钩子 %d、全局 CLI %d",
		snap.DurationMs, len(bundles), len(orphans), len(persistence), len(hooks), len(globalCLIs)))
	return snap, nil
}

// CleanAuditBundles unloads any user-level broken LaunchAgent inside the selected bundles
// and moves every footprint path to macOS Trash (100% passwordless & reversible).
func (s *AuditService) CleanAuditBundles(parent context.Context, bundles []audit.AppLeftoverBundle) (audit.BundleCleanResult, error) {
	ctx, done := s.hub.StartTask(parent, "audit-bundles")
	defer done()

	if len(bundles) == 0 {
		return audit.BundleCleanResult{}, nil
	}

	uid := os.Getuid()
	var paths []string
	sizes := make(map[string]int64)
	seen := make(map[string]bool)

	for _, b := range bundles {
		for _, fp := range b.Footprints {
			if fp.Path == "" || seen[fp.Path] {
				continue
			}
			seen[fp.Path] = true
			if fp.Kind == "launch_agent" {
				_ = exec.CommandContext(ctx, "/bin/launchctl", "bootout", fmt.Sprintf("gui/%d", uid), fp.Path).Run()
			}
			paths = append(paths, fp.Path)
			sizes[fp.Path] = fp.SizeBytes
		}
	}

	s.invalidateCache()
	s.hub.Log("audit", "info", fmt.Sprintf("正在整套清理 %d 个应用残留组（共 %d 处足迹，移入废纸篓）", len(bundles), len(paths)))
	trashRes := analyzecore.TrashPaths(paths, sizes)

	var freedBytes int64
	for _, rp := range trashRes.RemovedPaths {
		freedBytes += sizes[rp]
	}

	out := audit.BundleCleanResult{
		CleanedBundles: len(bundles),
		RemovedPaths:   trashRes.RemovedPaths,
		Failed:         trashRes.Failed,
		FreedBytes:     freedBytes,
	}
	if len(trashRes.Failed) > 0 {
		s.hub.Log("audit", "warn", fmt.Sprintf("整套清理完成：已移入废纸篓 %d 处，%d 处失败", len(trashRes.RemovedPaths), len(trashRes.Failed)))
	} else {
		s.hub.Log("audit", "success", fmt.Sprintf("整套清理完成：已将 %d 个应用共 %d 处残留移入废纸篓（随时可恢复）", len(bundles), len(trashRes.RemovedPaths)))
	}
	return out, nil
}

// KeepAuditEntity marks an audit entity as "still in use" in ~/.config/aera/audit_keep.json.
func (s *AuditService) KeepAuditEntity(key, displayName string) ([]audit.AuditKeepEntry, error) {
	home, _ := os.UserHomeDir()
	res, err := audit.AddKeepEntry(home, key, displayName)
	if err == nil {
		s.invalidateCache()
		s.hub.Log("audit", "info", fmt.Sprintf("已将「%s」标记为仍在使用（后续审计自动忽略）", displayName))
	}
	return res, err
}

// UnkeepAuditEntity restores an ignored audit entity so it will be audited again.
func (s *AuditService) UnkeepAuditEntity(key string) ([]audit.AuditKeepEntry, error) {
	home, _ := os.UserHomeDir()
	res, err := audit.RemoveKeepEntry(home, key)
	if err == nil {
		s.invalidateCache()
		s.hub.Log("audit", "info", fmt.Sprintf("已取消忽略「%s」，下次扫描将重新审计", key))
	}
	return res, err
}

// TrashAuditPaths safely moves user-confirmed orphan dirs or local_bin tools to macOS Trash.
func (s *AuditService) TrashAuditPaths(paths []string, sizes map[string]int64) analyzecore.TrashResult {
	s.invalidateCache()
	s.hub.Log("audit", "info", fmt.Sprintf("正在将 %d 个深度审计目录移入废纸篓", len(paths)))
	res := analyzecore.TrashPaths(paths, sizes)
	if len(res.Failed) > 0 {
		s.hub.Log("audit", "warn", fmt.Sprintf("已移入废纸篓 %d 项，%d 项失败", len(res.RemovedPaths), len(res.Failed)))
	} else {
		s.hub.Log("audit", "success", fmt.Sprintf("已安全移入废纸篓 %d 项（可随时恢复）", len(res.RemovedPaths)))
	}
	return res
}

// RemovePersistenceItems unloads selected LaunchAgents/Daemons and moves plists/HAL drivers to Trash,
// or runs pkgutil --forget for orphan receipts, requesting admin auth only when needed.
func (s *AuditService) RemovePersistenceItems(parent context.Context, items []audit.PersistenceItem) (int, []string, error) {
	ctx, done := s.hub.StartTask(parent, "audit-persist")
	defer done()

	if len(items) == 0 {
		return 0, nil, nil
	}

	needsSudo := false
	for _, it := range items {
		if it.RequiresSudo {
			needsSudo = true
			break
		}
	}

	sudoGranted := false
	if needsSudo {
		ok, err := macos.EnsureSudoSession(ctx, "Aera 需要管理员权限以移除所选系统级自启项、音频驱动或 pkgutil 收据。")
		if err == nil && ok {
			sudoGranted = true
		} else {
			s.hub.Log("audit", "warn", "未授予管理员权限，系统级持久项将被跳过")
		}
	}

	removed := 0
	var warnings []string
	uid := os.Getuid()

	for _, it := range items {
		if it.RequiresSudo && !sudoGranted {
			warnings = append(warnings, fmt.Sprintf("%s: 需要管理员权限，已跳过", it.Label))
			continue
		}

		switch it.Kind {
		case "launch_agent":
			if !it.RequiresSudo {
				_ = exec.CommandContext(ctx, "/bin/launchctl", "bootout", fmt.Sprintf("gui/%d", uid), it.Path).Run()
				res := analyzecore.TrashPaths([]string{it.Path}, map[string]int64{it.Path: it.SizeBytes})
				if len(res.Failed) > 0 {
					warnings = append(warnings, fmt.Sprintf("%s: %v", it.Label, res.Failed[it.Path]))
				} else {
					removed++
				}
			} else {
				_ = exec.CommandContext(ctx, "sudo", "-n", "/bin/launchctl", "bootout", "system", it.Path).Run()
				if err := exec.CommandContext(ctx, "sudo", "-n", "/bin/rm", "-f", it.Path).Run(); err != nil {
					warnings = append(warnings, fmt.Sprintf("%s: %v", it.Label, err))
				} else {
					removed++
				}
			}

		case "launch_daemon":
			_ = exec.CommandContext(ctx, "sudo", "-n", "/bin/launchctl", "bootout", "system", it.Path).Run()
			if err := exec.CommandContext(ctx, "sudo", "-n", "/bin/rm", "-f", it.Path).Run(); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: %v", it.Label, err))
			} else {
				removed++
			}

		case "hal_driver":
			if !strings.HasPrefix(it.Path, "/Library/Audio/Plug-Ins/HAL/") {
				warnings = append(warnings, fmt.Sprintf("%s: 非预期 HAL 路径，已拒绝", it.Label))
				continue
			}
			if err := exec.CommandContext(ctx, "sudo", "-n", "/bin/rm", "-rf", it.Path).Run(); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: %v", it.Label, err))
			} else {
				removed++
			}

		case "pkg_receipt":
			if err := exec.CommandContext(ctx, "sudo", "-n", "/usr/sbin/pkgutil", "--forget", it.Label).Run(); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: %v", it.Label, err))
			} else {
				removed++
			}
		}
	}

	s.hub.Log("audit", "success", fmt.Sprintf("持久项处理完成：移除 %d 项，提示/跳过 %d 项", removed, len(warnings)))
	return removed, warnings, nil
}

func (s *AuditService) PreviewHookCleanup(selected []audit.HookEntry) ([]audit.HookDiffPreview, error) {
	return audit.PreviewHookCleanup(selected)
}

func (s *AuditService) ApplyHookCleanup(selected []audit.HookEntry) (audit.HookApplyResult, error) {
	res, err := audit.ApplyHookCleanup(selected)
	if err == nil {
		s.hub.Log("audit", "success", fmt.Sprintf("已清理 %d 条钩子/配置，自动生成 %d 份 .aera-bak 备份", res.RemovedCount, len(res.Backups)))
	}
	return res, err
}

func (s *AuditService) RollbackHookBackup(originalPath, backupPath string) error {
	err := audit.RollbackConfigBackup(originalPath, backupPath)
	if err == nil {
		s.hub.Log("audit", "success", "已从备份恢复配置文件: "+originalPath)
	}
	return err
}

func (s *AuditService) UninstallGlobalCLI(parent context.Context, tool audit.GlobalCLITool) (string, error) {
	ctx, done := s.hub.StartTask(parent, "audit-cli")
	defer done()

	if tool.Manager == "local_bin" {
		res := analyzecore.TrashPaths([]string{tool.Path}, map[string]int64{tool.Path: tool.SizeBytes})
		if len(res.Failed) > 0 {
			return "", fmt.Errorf("%s", res.Failed[tool.Path])
		}
		s.hub.Log("audit", "success", "已将独立 CLI 移入废纸篓: "+tool.Name)
		return "Moved to Trash", nil
	}

	s.hub.Log("audit", "info", fmt.Sprintf("正在卸载全局 CLI: %s (%s)", tool.Name, tool.UninstallCmd))
	out, err := audit.UninstallGlobalCLI(ctx, tool)
	if err != nil {
		s.hub.Log("audit", "error", fmt.Sprintf("卸载 %s 失败: %v", tool.Name, err))
		return out, err
	}
	s.hub.Log("audit", "success", "已卸载全局 CLI: "+tool.Name)
	return out, nil
}
