package services

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/tw93/mole/pkg/analyzecore"
)

type cachedScan struct {
	output analyzecore.ScanOutput
	at     time.Time
}

// AnalyzeService exposes Mole's concurrent APFS-aware disk analyzer directly in-process
// with bounded LRU caching so navigating back/overview is instantaneous.
type AnalyzeService struct {
	hub           *Hub
	mu            sync.RWMutex
	overviewCache *cachedScan
	dirCache      map[string]cachedScan
}

func NewAnalyzeService(hub *Hub) *AnalyzeService {
	return &AnalyzeService{
		hub:      hub,
		dirCache: make(map[string]cachedScan),
	}
}

// InvalidateCache clears cached scans (called after TrashPaths).
func (s *AnalyzeService) InvalidateCache() {
	s.mu.Lock()
	s.overviewCache = nil
	s.dirCache = make(map[string]cachedScan)
	s.mu.Unlock()
}

// ScanOverview measures Home, Library, Applications, System Library, Insights, and external volumes.
func (s *AnalyzeService) ScanOverview(parent context.Context, force bool) (analyzecore.ScanOutput, error) {
	if !force {
		s.mu.RLock()
		if s.overviewCache != nil && time.Since(s.overviewCache.at) < 5*time.Minute {
			out := s.overviewCache.output
			s.mu.RUnlock()
			return out, nil
		}
		s.mu.RUnlock()
	}

	ctx, done := s.hub.StartTask(parent, "analyze")
	defer done()

	s.hub.Log("analyze", "info", "开始扫描全盘空间分布")
	out, err := analyzecore.ScanOverview(ctx, func(p analyzecore.ScanProgress) {
		s.hub.Emit("aera:analyze:progress", p)
	})
	if err != nil {
		s.hub.Log("analyze", "warn", fmt.Sprintf("空间概览扫描已中断：%v", err))
		return analyzecore.ScanOutput{}, err
	}
	s.mu.Lock()
	s.overviewCache = &cachedScan{output: out, at: time.Now()}
	s.mu.Unlock()
	go debug.FreeOSMemory()

	s.hub.Log("analyze", "success", fmt.Sprintf("空间概览扫描完成（%dms，%d 项）", out.DurationMs, len(out.Entries)))
	return out, nil
}

// ScanDirectory scans a specific directory with live progress events and 5-min LRU caching.
func (s *AnalyzeService) ScanDirectory(parent context.Context, targetPath string, force bool) (analyzecore.ScanOutput, error) {
	cleanPath := filepath.Clean(targetPath)
	if !force {
		s.mu.RLock()
		if hit, ok := s.dirCache[cleanPath]; ok && time.Since(hit.at) < 5*time.Minute {
			s.mu.RUnlock()
			return hit.output, nil
		}
		s.mu.RUnlock()
	}

	ctx, done := s.hub.StartTask(parent, "analyze")
	defer done()

	s.hub.Log("analyze", "info", fmt.Sprintf("正在分析目录：%s", cleanPath))
	out, err := analyzecore.ScanDirectory(ctx, cleanPath, func(p analyzecore.ScanProgress) {
		s.hub.Emit("aera:analyze:progress", p)
	})
	if err != nil {
		s.hub.Log("analyze", "warn", fmt.Sprintf("目录分析已停止（%s）：%v", cleanPath, err))
		return analyzecore.ScanOutput{}, err
	}

	s.mu.Lock()
	// Bound cache size to 12 directories to keep Go heap tiny
	if len(s.dirCache) >= 12 {
		var oldestKey string
		var oldestAt time.Time
		for k, v := range s.dirCache {
			if oldestKey == "" || v.at.Before(oldestAt) {
				oldestKey = k
				oldestAt = v.at
			}
		}
		delete(s.dirCache, oldestKey)
	}
	s.dirCache[cleanPath] = cachedScan{output: out, at: time.Now()}
	s.mu.Unlock()
	go debug.FreeOSMemory()

	s.hub.Log("analyze", "success", fmt.Sprintf("目录分析完成：%s（%d 个文件，%dms）", out.Path, out.TotalFiles, out.DurationMs))
	return out, nil
}

// TrashPaths moves selected items safely to the macOS Trash with full operations.log auditing.
func (s *AnalyzeService) TrashPaths(paths []string, sizes map[string]int64) analyzecore.TrashResult {
	s.InvalidateCache()
	s.hub.Log("analyze", "info", fmt.Sprintf("正在将 %d 个项目移入废纸篓", len(paths)))
	res := analyzecore.TrashPaths(paths, sizes)
	if len(res.Failed) > 0 {
		s.hub.Log("analyze", "warn", fmt.Sprintf("已移入废纸篓 %d 项，%d 项失败", len(res.RemovedPaths), len(res.Failed)))
	} else {
		s.hub.Log("analyze", "success", fmt.Sprintf("已安全移入废纸篓 %d 项", len(res.RemovedPaths)))
	}
	return res
}

// ListVolumes returns mounted writable local volumes under /Volumes.
func (s *AnalyzeService) ListVolumes() []analyzecore.Entry {
	return analyzecore.ListMountedVolumes()
}
