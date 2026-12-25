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
	FreedBytes     int64 `json:"freed_bytes"`
	ItemsCleaned   int   `json:"items_cleaned"`
	Categories     int   `json:"categories"`
	SystemIncluded bool  `json:"system_included"`
	DryRun         bool  `json:"dry_run"`
	ExcludedCount  int   `json:"excluded_count"`
	DurationMs     int64 `json:"duration_ms"`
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

// Execute dispatches user-selected items cleanly across clean_bridge.sh, purge_bridge.sh, and installer_bridge.sh.
func (s *CleanService) Execute(parent context.Context, selectedIDs []string, includeSystem bool, dryRun bool) (CleanExecuteResult, error) {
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

	var (
		cleanSelectedCount int
		cleanExcludedPaths []string
		cleanNeedsSudo     bool
		purgePaths         []string
		installerPaths     []string
	)

	for _, item := range raw {
		isSel := selectedSet[item.ID]
		switch item.Source {
		case "purge":
			if isSel && item.Path != "" {
				purgePaths = append(purgePaths, item.Path)
			}
		case "installer":
			if isSel && item.Path != "" {
				installerPaths = append(installerPaths, item.Path)
			}
		default: // "clean"
			if isSel {
				cleanSelectedCount++
				if item.RequiresSudo {
					cleanNeedsSudo = true
				}
			} else if item.Path != "" {
				cleanExcludedPaths = append(cleanExcludedPaths, item.Path)
			}
		}
	}

	var totalFreed int64
	totalCleaned := 0
	var env []string
	if dryRun {
		env = append(env, "MOLE_DRY_RUN=1")
	}

	authorizedSystem := false

	// 1. Run clean_bridge.sh if any Mole cache items are selected.
	if cleanSelectedCount > 0 {
		args := []string{"execute"}
		if len(cleanExcludedPaths) > 0 {
			f, err := writeTempLines("aera-clean-exclude-*.txt", cleanExcludedPaths)
			if err != nil {
				return CleanExecuteResult{}, err
			}
			defer func() { _ = os.Remove(f) }()
			args = append(args, "--exclude-file", f)
		}
		if includeSystem && cleanNeedsSudo && !dryRun {
			ok, err := macos.EnsureSudoSession(ctx, "Aera 需要管理员权限以清理所选系统级缓存。")
			if err == nil && ok {
				authorizedSystem = true
				args = append(args, "--include-system")
			} else {
				s.hub.Log("clean", "warn", "未获得管理员授权，自动跳过系统级项")
			}
		}

		var summary struct {
			FreedBytes   int64 `json:"freed_bytes"`
			ItemsCleaned int   `json:"items_cleaned"`
		}
		if err := s.runner.Run(ctx, runner.RunOptions{
			TaskID:  "clean-exec",
			Module:  "clean",
			Script:  "clean_bridge.sh",
			Args:    args,
			Env:     env,
			Timeout: 10 * time.Minute,
			OnLog:   s.hub.AppendLog,
			OnEvent: func(ev runner.BridgeEvent) {
				if ev.Type == "section" {
					var sec struct {
						Index int    `json:"index"`
						Name  string `json:"name"`
					}
					if json.Unmarshal(ev.Data, &sec) == nil {
						s.hub.Emit("aera:clean:progress", CleanProgressEvent{
							Phase:   "execute",
							Index:   sec.Index,
							Section: sec.Name,
						})
					}
				} else if ev.Type == "summary" {
					_ = json.Unmarshal(ev.Data, &summary)
				}
			},
		}); err != nil {
			return CleanExecuteResult{}, err
		}
		totalFreed += summary.FreedBytes
		totalCleaned += summary.ItemsCleaned
	}

	// 2. Run purge_bridge.sh for selected project build artifacts.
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
		if err := s.runner.Run(ctx, runner.RunOptions{
			TaskID:  "purge-exec",
			Module:  "purge",
			Script:  "purge_bridge.sh",
			Args:    []string{"execute", "--paths-file", f},
			Env:     env,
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

	// 3. Run installer_bridge.sh for selected installers.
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
		if err := s.runner.Run(ctx, runner.RunOptions{
			TaskID:  "installer-exec",
			Module:  "installer",
			Script:  "installer_bridge.sh",
			Args:    []string{"execute", "--paths-file", f},
			Env:     env,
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
		DryRun:         dryRun,
		ExcludedCount:  len(cleanExcludedPaths),
		DurationMs:     time.Since(start).Milliseconds(),
	}
	s.hub.Log("clean", "success", fmt.Sprintf("清理完成（%dms）：处理 %d 项", res.DurationMs, res.ItemsCleaned))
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
