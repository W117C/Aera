package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/aera-app/aera/desktop/internal/audit"
	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/aera-app/aera/desktop/internal/prefs"
	"github.com/aera-app/aera/desktop/internal/runner"
	"github.com/aera-app/aera/desktop/internal/services"
	"github.com/tw93/mole/pkg/statuscore"
)

type rpcRequest struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type rpcEnvelope struct {
	Type   string `json:"type"` // "res" | "event"
	ID     int64  `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Result any    `json:"result,omitempty"`
	Data   any    `json:"data,omitempty"`
	Error  string `json:"error,omitempty"`
}

type appInfoDTO struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Arch      string `json:"arch"`
	MoleRoot  string `json:"mole_root"`
	PrefsPath string `json:"prefs_path"`
	License   string `json:"license"`
}

type persistenceRemoveDTO struct {
	Removed  int      `json:"removed"`
	Warnings []string `json:"warnings,omitempty"`
}

type engine struct {
	ctx       context.Context
	cancel    context.CancelFunc
	outMu     sync.Mutex
	enc       *json.Encoder
	hub       *services.Hub
	runner    *runner.Runner
	prefs     *prefs.Store
	status    *services.StatusService
	analyze   *services.AnalyzeService
	clean     *services.CleanService
	uninstall *services.UninstallService
	slim      *services.SlimService
	optimize  *services.OptimizeService
	auditSvc  *services.AuditService
	smartScan *services.SmartScanService
	history   *services.HistoryService
	whitelist *services.WhitelistService
}

func (e *engine) write(env rpcEnvelope) {
	e.outMu.Lock()
	_ = e.enc.Encode(env)
	e.outMu.Unlock()
}

func (e *engine) respond(id int64, res any, err error) {
	env := rpcEnvelope{Type: "res", ID: id, Result: res}
	if err != nil {
		env.Error = err.Error()
		env.Result = nil
	}
	e.write(env)
}

func main() {
	// Ultra-lean Go heap ceiling (~16 MiB soft cap) so the worker stays lightweight while active.
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(16 << 20)

	watchdog := flag.Bool("watchdog", false, "Run one-shot zero-resident health/disk threshold check and exit")
	minFreeGB := flag.Int("min-free-gb", 15, "Disk free space alert threshold in GB")
	verbose := flag.Bool("verbose", false, "Print human-readable check summary")
	flag.Parse()

	if *watchdog {
		runWatchdogOnce(*minFreeGB, *verbose)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	eng := &engine{
		ctx:    ctx,
		cancel: cancel,
		enc:    json.NewEncoder(os.Stdout),
	}

	hub := services.NewHub(func(eventName string, data ...any) {
		var payload any
		if len(data) == 1 {
			payload = data[0]
		} else if len(data) > 1 {
			payload = data
		}
		eng.write(rpcEnvelope{
			Type: "event",
			Name: eventName,
			Data: payload,
		})
	})

	prefStore := prefs.NewStore("")
	r, err := runner.NewAuto()
	if err != nil {
		hub.Log("core", "error", fmt.Sprintf("未找到 Mole 核心引擎：%v", err))
		r = &runner.Runner{}
	}

	st := services.NewStatusService(hub)
	an := services.NewAnalyzeService(hub)
	cl := services.NewCleanService(hub, r)
	un := services.NewUninstallService(hub, r)
	sl := services.NewSlimService(hub, r)
	op := services.NewOptimizeService(hub, r)
	au := services.NewAuditService(hub)
	ss := services.NewSmartScanService(hub, st, cl, an)
	hi := services.NewHistoryService(r)
	wl := services.NewWhitelistService("")

	eng.hub = hub
	eng.runner = r
	eng.prefs = prefStore
	eng.status = st
	eng.analyze = an
	eng.clean = cl
	eng.uninstall = un
	eng.slim = sl
	eng.optimize = op
	eng.auditSvc = au
	eng.smartScan = ss
	eng.history = hi
	eng.whitelist = wl

	st.Start(ctx)
	hub.Log("core", "info", "Aera 原生引擎已就绪（内核路径："+r.MoleRoot+"）")

	scanner := bufio.NewScanner(os.Stdin)
	// Allow large payloads (e.g. Clean/Audit bundle arrays up to 16 MB)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	var wg sync.WaitGroup
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		if req.Method == "Shutdown" {
			eng.status.Stop()
			macos.RevokeSudoSession()
			eng.respond(req.ID, true, nil)
			cancel()
			break
		}

		wg.Add(1)
		go func(r rpcRequest) {
			defer wg.Done()
			res, callErr := eng.dispatch(r.Method, r.Params)
			eng.respond(r.ID, res, callErr)
		}(req)
	}

	eng.status.Stop()
	macos.RevokeSudoSession()
	cancel()
	wg.Wait()
}

func (e *engine) dispatch(method string, raw json.RawMessage) (any, error) {
	switch method {
	case "GetAppInfo":
		return appInfoDTO{
			Name:      "Aera",
			Version:   "0.2.0-native",
			Arch:      runtime.GOARCH,
			MoleRoot:  e.runner.MoleRoot,
			PrefsPath: e.prefs.Path(),
			License:   "GPL-3.0",
		}, nil

	case "GetHomeDir":
		h, _ := os.UserHomeDir()
		return h, nil

	case "GetPreferences":
		return e.prefs.Load(), nil

	case "SavePreferences":
		var p prefs.Preferences
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		return e.prefs.Save(p)

	case "CheckFullDiskAccess":
		return macos.CheckFullDiskAccess(), nil

	case "GetRecentLogs":
		return e.hub.RecentLogs(), nil

	case "ClearLogs":
		e.hub.ClearLogs()
		return true, nil

	case "CancelTask":
		var arg struct {
			Key string `json:"key"`
		}
		_ = json.Unmarshal(raw, &arg)
		return e.hub.CancelTask(arg.Key), nil

	// --- Status ---
	case "GetLatestStatus":
		return e.status.Latest()

	case "SetStatusMode":
		var arg struct {
			Mode string `json:"mode"`
		}
		_ = json.Unmarshal(raw, &arg)
		e.status.SetMode(arg.Mode)
		return true, nil

	case "GetProcessDetails":
		var arg struct {
			SortBy string `json:"sort_by"`
			Limit  int    `json:"limit"`
		}
		_ = json.Unmarshal(raw, &arg)
		return e.status.GetProcessDetails(e.ctx, arg.SortBy, arg.Limit)

	// --- Smart Scan ---
	case "RunSmartScan":
		return e.smartScan.Run(e.ctx)

	// --- Clean ---
	case "ScanClean":
		var arg struct {
			IncludeSystem bool `json:"include_system"`
		}
		_ = json.Unmarshal(raw, &arg)
		return e.clean.Scan(e.ctx, arg.IncludeSystem)

	case "GetLastCleanScan":
		return e.clean.LastScan(), nil

	case "ExecuteClean":
		var arg struct {
			SelectedIDs   []string `json:"selected_ids"`
			IncludeSystem bool     `json:"include_system"`
			MoveToTrash   *bool    `json:"move_to_trash"`
			DryRun        bool     `json:"dry_run"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		moveToTrash := true
		if arg.MoveToTrash != nil {
			moveToTrash = *arg.MoveToTrash
		}
		return e.clean.Execute(e.ctx, arg.SelectedIDs, arg.IncludeSystem, moveToTrash, arg.DryRun)

	// --- Apps: Uninstall, Slim, Optimize ---
	case "ListInstalledApps":
		return e.uninstall.ListApps(e.ctx, false)

	case "RefreshInstalledApps":
		return e.uninstall.ListApps(e.ctx, true)

	case "InspectAppForUninstall":
		var arg struct {
			AppPath  string `json:"app_path"`
			BundleID string `json:"bundle_id"`
			AppName  string `json:"app_name"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.uninstall.InspectApp(e.ctx, arg.AppPath, arg.BundleID, arg.AppName)

	case "ExecuteUninstall":
		var req services.UninstallExecuteRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, err
		}
		return e.uninstall.Execute(e.ctx, req)

	case "ScanSlimApps":
		return e.slim.Scan(e.ctx)

	case "ExecuteSlimApps":
		var arg struct {
			Paths  []string `json:"paths"`
			DryRun bool     `json:"dry_run"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.slim.Execute(e.ctx, arg.Paths, arg.DryRun)

	case "ListOptimizeTasks":
		return e.optimize.ListTasks(e.ctx)

	case "ExecuteOptimizeTasks":
		var arg struct {
			Actions     []string `json:"actions"`
			IncludeSudo bool     `json:"include_sudo"`
			DryRun      bool     `json:"dry_run"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.optimize.Execute(e.ctx, arg.Actions, arg.IncludeSudo, arg.DryRun)

	// --- Deep Audit v2 ---
	case "RunDeepAudit":
		return e.auditSvc.RunFullAudit(e.ctx)

	case "GetCachedDeepAudit":
		return e.auditSvc.GetCached(), nil

	case "CleanAuditBundles":
		var arg struct {
			Bundles []audit.AppLeftoverBundle `json:"bundles"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.auditSvc.CleanAuditBundles(e.ctx, arg.Bundles)

	case "KeepAuditEntity":
		var arg struct {
			Key         string `json:"key"`
			DisplayName string `json:"display_name"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.auditSvc.KeepAuditEntity(arg.Key, arg.DisplayName)

	case "UnkeepAuditEntity":
		var arg struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.auditSvc.UnkeepAuditEntity(arg.Key)

	case "TrashAuditPaths":
		var arg struct {
			Paths []string         `json:"paths"`
			Sizes map[string]int64 `json:"sizes"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.auditSvc.TrashAuditPaths(arg.Paths, arg.Sizes), nil

	case "RemovePersistenceItems":
		var arg struct {
			Items []audit.PersistenceItem `json:"items"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		n, warns, err := e.auditSvc.RemovePersistenceItems(e.ctx, arg.Items)
		return persistenceRemoveDTO{Removed: n, Warnings: warns}, err

	case "PreviewHookCleanup":
		var arg struct {
			Selected []audit.HookEntry `json:"selected"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.auditSvc.PreviewHookCleanup(arg.Selected)

	case "ApplyHookCleanup":
		var arg struct {
			Selected []audit.HookEntry `json:"selected"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.auditSvc.ApplyHookCleanup(arg.Selected)

	case "RollbackHookBackup":
		var arg struct {
			OriginalPath string `json:"original_path"`
			BackupPath   string `json:"backup_path"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return true, e.auditSvc.RollbackHookBackup(arg.OriginalPath, arg.BackupPath)

	case "UninstallGlobalCLI":
		var tool audit.GlobalCLITool
		if err := json.Unmarshal(raw, &tool); err != nil {
			return nil, err
		}
		return e.auditSvc.UninstallGlobalCLI(e.ctx, tool)

	// --- Space Lens (Analyze) ---
	case "ScanDiskOverview":
		return e.analyze.ScanOverview(e.ctx, false)

	case "RefreshDiskOverview":
		return e.analyze.ScanOverview(e.ctx, true)

	case "ScanDirectory":
		var arg struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.analyze.ScanDirectory(e.ctx, arg.Path, false)

	case "RefreshDirectory":
		var arg struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.analyze.ScanDirectory(e.ctx, arg.Path, true)

	case "TrashDiskPaths":
		var arg struct {
			Paths []string         `json:"paths"`
			Sizes map[string]int64 `json:"sizes"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		return e.analyze.TrashPaths(arg.Paths, arg.Sizes), nil

	case "ListMountedVolumes":
		return e.analyze.ListVolumes(), nil

	// --- History & Whitelist ---
	case "LoadHistory":
		var arg struct {
			Limit int `json:"limit"`
		}
		_ = json.Unmarshal(raw, &arg)
		return e.history.Load(e.ctx, arg.Limit)

	case "LoadWhitelistConfig":
		return e.whitelist.Load()

	case "SaveCleanWhitelist":
		var arg struct {
			Patterns []string `json:"patterns"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		res, err := e.whitelist.SaveCleanPatterns(arg.Patterns)
		if err == nil {
			e.hub.Log("whitelist", "success", fmt.Sprintf("已保存 %d 条清理白名单规则", len(res)))
		}
		return res, err

	case "AddCleanWhitelistPattern":
		var arg struct {
			Pattern string `json:"pattern"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		res, err := e.whitelist.AddCleanPattern(arg.Pattern)
		if err == nil {
			e.hub.Log("whitelist", "success", "已加入清理白名单："+arg.Pattern)
		}
		return res, err

	case "RemoveCleanWhitelistPattern":
		var arg struct {
			Pattern string `json:"pattern"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		res, err := e.whitelist.RemoveCleanPattern(arg.Pattern)
		if err == nil {
			e.hub.Log("whitelist", "info", "已移除白名单规则："+arg.Pattern)
		}
		return res, err

	case "SavePurgePaths":
		var arg struct {
			Paths []string `json:"paths"`
		}
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
		res, err := e.whitelist.SavePurgePaths(arg.Paths)
		if err != nil {
			return nil, err
		}
		e.hub.Log("whitelist", "success", fmt.Sprintf("已更新 %d 个项目扫描目录", len(res)))
		return res, nil

	default:
		return nil, fmt.Errorf("unknown RPC method: %s", method)
	}
}

// runWatchdogOnce runs a single ~120ms hardware/disk threshold check triggered by macOS launchd,
// sends a native notification only if a threshold is breached, and exits immediately (0 MB idle).
func runWatchdogOnce(minFreeGB int, verbose bool) {
	if minFreeGB < 5 {
		minFreeGB = 15
	}
	upd, err := statuscore.CollectOnce()
	if err != nil {
		if verbose {
			fmt.Printf("巡检失败：%v\n", err)
		}
		return
	}
	snap := upd.Snapshot

	var alerts []string
	var freeGB float64
	for _, d := range snap.Disks {
		if d.Mount == "/" || !d.External {
			if d.Total > d.Used {
				freeGB = float64(d.Total-d.Used) / 1e9
			}
			break
		}
	}
	if freeGB > 0 && freeGB < float64(minFreeGB) {
		alerts = append(alerts, fmt.Sprintf("磁盘剩余空间仅 %.1f GB（低于 %d GB 阈值）", freeGB, minFreeGB))
	}
	if snap.Memory.Pressure == "critical" {
		alerts = append(alerts, fmt.Sprintf("内存压力告急（%.0f%%）", snap.Memory.UsedPercent))
	}
	if snap.HealthScore > 0 && snap.HealthScore < 60 {
		alerts = append(alerts, fmt.Sprintf("系统健康分偏低（%d/100）", snap.HealthScore))
	}

	if len(alerts) > 0 {
		body := strings.Join(alerts, "；") + "，建议打开 Aera 清理。"
		sendMacOSNotification("Aera 静默健康提醒", body)
		if verbose {
			fmt.Println("已触发提醒：" + body)
		}
		return
	}

	if verbose {
		fmt.Printf("状态良好（健康分 %d/100 · 磁盘可用 %.1f GB · 内存 %.0f%%），无需提醒\n",
			snap.HealthScore, freeGB, snap.Memory.UsedPercent)
	}
}

func sendMacOSNotification(title, body string) {
	esc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		return strings.ReplaceAll(s, `"`, `\"`)
	}
	script := fmt.Sprintf(`display notification "%s" with title "%s"`, esc(body), esc(title))
	_ = exec.Command("/usr/bin/osascript", "-e", script).Run()
}
