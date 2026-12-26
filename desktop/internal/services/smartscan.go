package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/tw93/mole/pkg/analyzecore"
	"github.com/tw93/mole/pkg/statuscore"
)

// SmartScanProgress reports high-level stage updates during a Home Smart Scan.
type SmartScanProgress struct {
	Stage   string `json:"stage"` // "status" | "clean" | "disk" | "done"
	Percent int    `json:"percent"`
	Detail  string `json:"detail"`
}

// SmartScanResult aggregates Home Smart Scan findings across Health, Clean, and Disk.
type SmartScanResult struct {
	CompletedAt  string                  `json:"completed_at"`
	DurationMs   int64                   `json:"duration_ms"`
	ScanStatus   string                  `json:"scan_status"`
	Status       statuscore.StreamUpdate `json:"status"`
	Clean        CleanScanResult         `json:"clean"`
	DiskOverview analyzecore.ScanOutput  `json:"disk_overview"`
	CleanError   string                  `json:"clean_error,omitempty"`
	DiskError    string                  `json:"disk_error,omitempty"`
}

func (r SmartScanResult) outcome() string {
	disk := r.DiskOverview
	diskComplete := r.DiskError == "" && disk.ScanStatus == "complete"
	if r.CleanError != "" || (r.Clean.Partial && r.Clean.TotalItems == 0 && !diskComplete) {
		if r.DiskError == "" {
			for _, entry := range disk.Entries {
				if entry.ScanStatus == "complete" || entry.ScanStatus == "partial" {
					return "partial"
				}
			}
		}
		return "failed"
	}
	if r.Clean.Partial || !diskComplete || r.Status.Error != "" {
		return "partial"
	}
	return "complete"
}

// SmartScanService orchestrates a safe read-only machine checkup for Aera's Home screen.
type SmartScanService struct {
	hub     *Hub
	status  *StatusService
	clean   *CleanService
	analyze *AnalyzeService
}

func NewSmartScanService(hub *Hub, st *StatusService, cl *CleanService, an *AnalyzeService) *SmartScanService {
	return &SmartScanService{
		hub:     hub,
		status:  st,
		clean:   cl,
		analyze: an,
	}
}

func (s *SmartScanService) Run(parent context.Context) (SmartScanResult, error) {
	ctx, done := s.hub.StartTask(parent, "smartscan")
	defer done()

	start := time.Now()
	s.hub.Log("smartscan", "info", "开始全盘安全体检（只读）")

	var (
		progMu        sync.Mutex
		lastPct       = 8
		cleanSections = 0
		cleanDone     = false
		purgeDone     = false
		instDone      = false
		diskRatio     = 0.0
		lastDetail    = "正在检测系统健康与硬件状态"
		lastStage     = "status"
	)

	emitProgress := func(stage string, minPct int, detail string) {
		progMu.Lock()
		// Weighted real progress:
		//  - status:     0..15%
		//  - clean:     15..68% (sections up to 35% + purge 9% + installer 9%)
		//  - disk:      0..27%  (completed/total)
		cleanScore := 0.0
		if cleanDone {
			cleanScore = 35.0
		} else if cleanSections > 0 {
			cleanScore = float64(cleanSections) * 3.2
			if cleanScore > 32.0 {
				cleanScore = 32.0
			}
		}
		if purgeDone {
			cleanScore += 9.0
		}
		if instDone {
			cleanScore += 9.0
		}
		computed := 15 + int(cleanScore+diskRatio*27.0)
		if minPct > computed {
			computed = minPct
		}
		if computed > 96 && stage != "done" {
			computed = 96
		}
		if computed < lastPct {
			computed = lastPct
		}
		if detail != "" {
			lastDetail = detail
		}
		if stage != "" {
			lastStage = stage
		}
		changed := computed != lastPct || detail != ""
		lastPct = computed
		p := SmartScanProgress{
			Stage:   lastStage,
			Percent: lastPct,
			Detail:  lastDetail,
		}
		progMu.Unlock()
		if changed {
			s.hub.Emit("aera:smartscan:progress", p)
		}
	}

	s.hub.Emit("aera:smartscan:progress", SmartScanProgress{
		Stage:   "status",
		Percent: 8,
		Detail:  "正在检测系统健康与硬件状态",
	})

	// Subscribe to real sub-progress events so percentage ticks smoothly instead of sticking at 30%!
	unsub := s.hub.AddListener(func(eventName string, data ...any) {
		if len(data) == 0 {
			return
		}
		switch eventName {
		case "aera:clean:progress":
			if ev, ok := data[0].(CleanProgressEvent); ok {
				progMu.Lock()
				switch ev.Source {
				case "clean":
					if ev.Done {
						cleanDone = true
					} else {
						cleanSections++
					}
				case "purge":
					if ev.Done {
						purgeDone = true
					}
				case "installer":
					if ev.Done {
						instDone = true
					}
				}
				progMu.Unlock()
				detail := "正在扫描缓存、产物与安装包"
				if ev.Section != "" {
					detail = "正在扫描：" + ev.Section
				} else if ev.Source == "purge" && ev.Done {
					detail = "项目产物扫描完成，继续检查缓存"
				} else if ev.Source == "installer" && ev.Done {
					detail = "安装包检测完成，继续检查缓存"
				}
				emitProgress("clean", 0, detail)
			}
		case "aera:analyze:progress":
			if ev, ok := data[0].(analyzecore.ScanProgress); ok && ev.Total > 0 {
				progMu.Lock()
				r := float64(ev.Completed) / float64(ev.Total)
				if r > 1 {
					r = 1
				}
				if r > diskRatio {
					diskRatio = r
				}
				progMu.Unlock()
				emitProgress("disk", 0, fmt.Sprintf("正在测算主存储空间（%d/%d）", ev.Completed, ev.Total))
			}
		}
	})
	defer unsub()

	// Gentle heartbeat ticker during long shell sections so progress never looks frozen
	hbDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(900 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-hbDone:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				progMu.Lock()
				if lastPct < 92 {
					lastPct++
					p := SmartScanProgress{Stage: lastStage, Percent: lastPct, Detail: lastDetail}
					progMu.Unlock()
					s.hub.Emit("aera:smartscan:progress", p)
				} else {
					progMu.Unlock()
				}
			}
		}
	}()
	defer close(hbDone)

	var (
		res SmartScanResult
		mu  sync.Mutex
		wg  sync.WaitGroup
	)

	// 1. Live telemetry snapshot (instant if stream is already warm).
	if snap, err := s.status.Latest(); err == nil {
		res.Status = snap
	}
	emitProgress("clean", 16, "正在扫描系统缓存、项目产物与安装包")

	// 2. Run Clean dry-run scan and Disk overview concurrently.
	wg.Add(2)
	go func() {
		defer wg.Done()
		cleanRes, err := s.clean.Scan(ctx, false)
		mu.Lock()
		if err != nil {
			res.CleanError = err.Error()
		} else {
			res.Clean = cleanRes
		}
		mu.Unlock()
		progMu.Lock()
		cleanDone = true
		purgeDone = true
		instDone = true
		progMu.Unlock()
		emitProgress("disk", 70, "正在汇总存储分布")
	}()

	go func() {
		defer wg.Done()
		diskRes, err := s.analyze.ScanOverview(ctx, true)
		mu.Lock()
		if err != nil {
			res.DiskError = err.Error()
		} else {
			res.DiskOverview = diskRes
		}
		mu.Unlock()
		progMu.Lock()
		diskRatio = 1.0
		progMu.Unlock()
		emitProgress("clean", 0, "正在汇总体检结果")
	}()

	wg.Wait()
	if err := ctx.Err(); err != nil {
		return SmartScanResult{}, err
	}

	if snap, err := s.status.Latest(); err == nil {
		res.Status = snap
	}
	if err := ctx.Err(); err != nil {
		return SmartScanResult{}, err
	}

	res.CompletedAt = time.Now().Format(time.RFC3339)
	res.DurationMs = time.Since(start).Milliseconds()
	res.ScanStatus = res.outcome()

	level, message := "success", "体检完成"
	switch res.ScanStatus {
	case "partial":
		level, message = "warn", "部分扫描未完成"
	case "failed":
		level, message = "error", "扫描失败"
	}
	s.hub.Emit("aera:smartscan:progress", SmartScanProgress{
		Stage:   "done",
		Percent: 100,
		Detail:  message,
	})
	s.hub.Log("smartscan", level, fmt.Sprintf("%s（%dms）", message, res.DurationMs))
	return res, nil
}
