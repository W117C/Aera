package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/aera-app/aera/desktop/internal/runner"
)

type UninstallApp struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	BundleID      string `json:"bundle_id"`
	SizeBytes     int64  `json:"size_bytes"`
	SizeDisplay   string `json:"size_display"`
	LastUsed      string `json:"last_used"`
	LastUsedEpoch int64  `json:"last_used_epoch"`
	IconDataURL   string `json:"icon_data_url,omitempty"`
}

type UninstallLeftover struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"` // "bundle" | "leftover" | "personal" | "system"
	Path            string `json:"path"`
	SizeBytes       int64  `json:"size_bytes"`
	RequiresSudo    bool   `json:"requires_sudo"`
	DefaultSelected bool   `json:"default_selected"`
}

type UninstallInspectResult struct {
	Name        string              `json:"name"`
	Path        string              `json:"path"`
	BundleID    string              `json:"bundle_id"`
	IconDataURL string              `json:"icon_data_url,omitempty"`
	Running     bool                `json:"running"`
	BrewCask    string              `json:"brew_cask,omitempty"`
	ConfigRefs  []string            `json:"config_refs,omitempty"`
	Items       []UninstallLeftover `json:"items"`
	TotalBytes  int64               `json:"total_bytes"`
}

type UninstallExecuteRequest struct {
	AppPath      string   `json:"app_path"`
	BundleID     string   `json:"bundle_id"`
	AppName      string   `json:"app_name"`
	Paths        []string `json:"paths"`
	DeleteMode   string   `json:"delete_mode"` // "trash" | "permanent"
	BrewCask     string   `json:"brew_cask,omitempty"`
	RequiresSudo bool     `json:"requires_sudo"`
	DryRun       bool     `json:"dry_run"`
}

type UninstallExecuteResult struct {
	FreedBytes   int64    `json:"freed_bytes"`
	ItemsRemoved int      `json:"items_removed"`
	FailedCount  int      `json:"failed_count"`
	ConfigRefs   []string `json:"config_refs,omitempty"`
	DurationMs   int64    `json:"duration_ms"`
}

type UninstallService struct {
	hub       *Hub
	runner    *runner.Runner
	mu        sync.RWMutex
	cache     []UninstallApp
	cachedAt  time.Time
}

func NewUninstallService(hub *Hub, r *runner.Runner) *UninstallService {
	return &UninstallService{hub: hub, runner: r}
}

func (s *UninstallService) ListApps(parent context.Context, force bool) ([]UninstallApp, error) {
	if !force {
		s.mu.RLock()
		if len(s.cache) > 0 && time.Since(s.cachedAt) < 10*time.Minute {
			out := make([]UninstallApp, len(s.cache))
			copy(out, s.cache)
			s.mu.RUnlock()
			return out, nil
		}
		s.mu.RUnlock()
	}

	ctx, done := s.hub.StartTask(parent, "uninstall")
	defer done()

	s.hub.Log("uninstall", "info", "正在扫描已安装的应用程序列表")
	var apps []UninstallApp
	err := s.runner.Run(ctx, runner.RunOptions{
		TaskID:  "uninstall-list",
		Module:  "uninstall",
		Script:  "uninstall_bridge.sh",
		Args:    []string{"list"},
		Timeout: 2 * time.Minute,
		OnLog:   s.hub.AppendLog,
		OnEvent: func(ev runner.BridgeEvent) {
			if ev.Type == "app" {
				var a UninstallApp
				if json.Unmarshal(ev.Data, &a) == nil && a.Path != "" {
					apps = append(apps, a)
				}
			}
		},
	})
	if err != nil {
		return nil, err
	}

	// Resolve native macOS icons concurrently with bounded parallelism
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range apps {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			apps[idx].IconDataURL = macos.FileIconDataURL(apps[idx].Path, 48)
		}(i)
	}
	wg.Wait()

	sort.Slice(apps, func(i, j int) bool {
		if apps[i].SizeBytes != apps[j].SizeBytes {
			return apps[i].SizeBytes > apps[j].SizeBytes
		}
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})

	s.mu.Lock()
	s.cache = make([]UninstallApp, len(apps))
	copy(s.cache, apps)
	s.cachedAt = time.Now()
	s.mu.Unlock()

	s.hub.Log("uninstall", "success", fmt.Sprintf("发现 %d 个可卸载应用", len(apps)))
	return apps, nil
}

func (s *UninstallService) InspectApp(parent context.Context, appPath, bundleID, appName string) (UninstallInspectResult, error) {
	ctx, done := s.hub.StartTask(parent, "uninstall-inspect")
	defer done()

	res := UninstallInspectResult{
		Name:        appName,
		Path:        appPath,
		BundleID:    bundleID,
		IconDataURL: macos.FileIconDataURL(appPath, 64),
		Items:       make([]UninstallLeftover, 0),
	}

	err := s.runner.Run(ctx, runner.RunOptions{
		TaskID:  "uninstall-inspect",
		Module:  "uninstall",
		Script:  "uninstall_bridge.sh",
		Args:    []string{"inspect", "--app-path", appPath, "--bundle-id", bundleID, "--app-name", appName},
		Timeout: 90 * time.Second,
		OnLog:   s.hub.AppendLog,
		OnEvent: func(ev runner.BridgeEvent) {
			switch ev.Type {
			case "leftover":
				var item UninstallLeftover
				if json.Unmarshal(ev.Data, &item) == nil && item.Path != "" {
					res.Items = append(res.Items, item)
					res.TotalBytes += item.SizeBytes
				}
			case "meta":
				var meta struct {
					Name       string   `json:"name"`
					BundleID   string   `json:"bundle_id"`
					Running    bool     `json:"running"`
					BrewCask   string   `json:"brew_cask"`
					ConfigRefs []string `json:"config_refs"`
				}
				if json.Unmarshal(ev.Data, &meta) == nil {
					if meta.Name != "" {
						res.Name = meta.Name
					}
					if meta.BundleID != "" {
						res.BundleID = meta.BundleID
					}
					res.Running = meta.Running
					res.BrewCask = meta.BrewCask
					res.ConfigRefs = meta.ConfigRefs
				}
			}
		},
	})
	if err != nil {
		return UninstallInspectResult{}, err
	}
	return res, nil
}

func (s *UninstallService) Execute(parent context.Context, req UninstallExecuteRequest) (UninstallExecuteResult, error) {
	ctx, done := s.hub.StartTask(parent, "uninstall")
	defer done()

	start := time.Now()
	if len(req.Paths) == 0 {
		return UninstallExecuteResult{}, nil
	}

	if req.RequiresSudo && !req.DryRun {
		ok, err := macos.EnsureSudoSession(ctx, "Aera 需要管理员权限以移除所选应用或其系统级组件。")
		if err != nil || !ok {
			s.hub.Log("uninstall", "warn", "未授予管理员权限，将自动跳过需要系统权限的路径")
		}
	}

	pathsFile, err := writeTempLines("aera-uninstall-paths-*.txt", req.Paths)
	if err != nil {
		return UninstallExecuteResult{}, err
	}
	defer func() { _ = os.Remove(pathsFile) }()

	mode := req.DeleteMode
	if mode != "permanent" {
		mode = "trash"
	}
	args := []string{
		"execute",
		"--app-path", req.AppPath,
		"--bundle-id", req.BundleID,
		"--app-name", req.AppName,
		"--paths-file", pathsFile,
		"--mode", mode,
	}
	if req.BrewCask != "" {
		args = append(args, "--brew-cask", req.BrewCask)
	}
	var env []string
	if req.DryRun {
		env = append(env, "MOLE_DRY_RUN=1")
	}

	var res UninstallExecuteResult
	err = s.runner.Run(ctx, runner.RunOptions{
		TaskID:  "uninstall-exec",
		Module:  "uninstall",
		Script:  "uninstall_bridge.sh",
		Args:    args,
		Env:     env,
		Timeout: 5 * time.Minute,
		OnLog:   s.hub.AppendLog,
		OnEvent: func(ev runner.BridgeEvent) {
			if ev.Type == "summary" {
				_ = json.Unmarshal(ev.Data, &res)
			}
		},
	})
	if err != nil {
		return UninstallExecuteResult{}, err
	}
	if !req.DryRun {
		s.mu.Lock()
		s.cache = nil
		s.mu.Unlock()
	}
	res.DurationMs = time.Since(start).Milliseconds()
	s.hub.Log("uninstall", "success", fmt.Sprintf("卸载完成：%s（处理 %d 项）", req.AppName, res.ItemsRemoved))
	return res, nil
}
