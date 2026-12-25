package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/aera-app/aera/desktop/internal/runner"
)

type SlimCandidate struct {
	Name             string `json:"name"`
	Path             string `json:"path"`
	ReclaimableBytes int64  `json:"reclaimable_bytes"`
	TeamID           string `json:"team_id,omitempty"`
	Running          bool   `json:"running"`
	IconDataURL      string `json:"icon_data_url,omitempty"`
}

type SlimScanResult struct {
	Supported  bool            `json:"supported"`
	Apps       []SlimCandidate `json:"apps"`
	TotalBytes int64           `json:"total_bytes"`
	DurationMs int64           `json:"duration_ms"`
}

type SlimFailure struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type SlimExecuteResult struct {
	SlimmedCount int           `json:"slimmed_count"`
	FreedBytes   int64         `json:"freed_bytes"`
	FailedCount  int           `json:"failed_count"`
	Failed       []SlimFailure `json:"failed,omitempty"`
	DurationMs   int64         `json:"duration_ms"`
}

type SlimService struct {
	hub    *Hub
	runner *runner.Runner
}

func NewSlimService(hub *Hub, r *runner.Runner) *SlimService {
	return &SlimService{hub: hub, runner: r}
}

func (s *SlimService) Scan(parent context.Context) (SlimScanResult, error) {
	ctx, done := s.hub.StartTask(parent, "slim")
	defer done()

	start := time.Now()
	s.hub.Log("slim", "info", "正在扫描可瘦身的通用二进制应用（Intel x86_64 切片）")

	res := SlimScanResult{
		Supported: true,
		Apps:      make([]SlimCandidate, 0),
	}

	err := s.runner.Run(ctx, runner.RunOptions{
		TaskID:  "slim-scan",
		Module:  "slim",
		Script:  "slim_bridge.sh",
		Args:    []string{"scan"},
		Timeout: 3 * time.Minute,
		OnLog:   s.hub.AppendLog,
		OnEvent: func(ev runner.BridgeEvent) {
			switch ev.Type {
			case "app":
				var c SlimCandidate
				if json.Unmarshal(ev.Data, &c) == nil && c.Path != "" {
					res.Apps = append(res.Apps, c)
					res.TotalBytes += c.ReclaimableBytes
				}
			case "summary":
				var sum struct {
					Supported bool `json:"supported"`
				}
				if json.Unmarshal(ev.Data, &sum) == nil {
					res.Supported = sum.Supported
				}
			}
		},
	})
	if err != nil {
		return SlimScanResult{}, err
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range res.Apps {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res.Apps[idx].IconDataURL = macos.FileIconDataURL(res.Apps[idx].Path, 48)
		}(i)
	}
	wg.Wait()

	sort.Slice(res.Apps, func(i, j int) bool {
		return res.Apps[i].ReclaimableBytes > res.Apps[j].ReclaimableBytes
	})

	res.DurationMs = time.Since(start).Milliseconds()
	s.hub.Log("slim", "success", fmt.Sprintf("瘦身扫描完成：发现 %d 个通用应用", len(res.Apps)))
	return res, nil
}

func (s *SlimService) Execute(parent context.Context, paths []string, dryRun bool) (SlimExecuteResult, error) {
	ctx, done := s.hub.StartTask(parent, "slim")
	defer done()

	start := time.Now()
	if len(paths) == 0 {
		return SlimExecuteResult{}, nil
	}

	pathsFile, err := writeTempLines("aera-slim-paths-*.txt", paths)
	if err != nil {
		return SlimExecuteResult{}, err
	}
	defer func() { _ = os.Remove(pathsFile) }()

	var env []string
	if dryRun {
		env = append(env, "MOLE_DRY_RUN=1")
	}

	var res SlimExecuteResult
	err = s.runner.Run(ctx, runner.RunOptions{
		TaskID:  "slim-exec",
		Module:  "slim",
		Script:  "slim_bridge.sh",
		Args:    []string{"execute", "--paths-file", pathsFile},
		Env:     env,
		Timeout: 10 * time.Minute,
		OnLog:   s.hub.AppendLog,
		OnEvent: func(ev runner.BridgeEvent) {
			switch ev.Type {
			case "progress":
				var p struct {
					Name string `json:"name"`
				}
				if json.Unmarshal(ev.Data, &p) == nil {
					s.hub.Emit("aera:slim:progress", p)
				}
			case "summary":
				_ = json.Unmarshal(ev.Data, &res)
			}
		},
	})
	if err != nil {
		return SlimExecuteResult{}, err
	}
	res.DurationMs = time.Since(start).Milliseconds()
	s.hub.Log("slim", "success", fmt.Sprintf("应用瘦身完成：成功 %d 个，失败 %d 个", res.SlimmedCount, res.FailedCount))
	return res, nil
}
