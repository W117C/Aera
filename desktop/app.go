package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/audit"
	"github.com/aera-app/aera/desktop/internal/hwdetail"
	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/aera-app/aera/desktop/internal/prefs"
	"github.com/aera-app/aera/desktop/internal/runner"
	"github.com/aera-app/aera/desktop/internal/services"
	"github.com/tw93/mole/pkg/analyzecore"
	"github.com/tw93/mole/pkg/statuscore"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// AppInfo summarizes static runtime metadata displayed in Settings / About.
type AppInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Arch      string `json:"arch"`
	MoleRoot  string `json:"mole_root"`
	PrefsPath string `json:"prefs_path"`
	License   string `json:"license"`
}

// App is the top-level Wails service bound to the React frontend.
type App struct {
	ctx       context.Context
	hub       *services.Hub
	runner    *runner.Runner
	prefs     *prefs.Store
	status    *services.StatusService
	analyze   *services.AnalyzeService
	clean     *services.CleanService
	uninstall *services.UninstallService
	startupSvc *services.StartupService
	slim      *services.SlimService
	optimize  *services.OptimizeService
	auditSvc  *services.AuditService
	smartScan *services.SmartScanService
	history      *services.HistoryService
	whitelist    *services.WhitelistService
	initErr      error
	shutdownOnce sync.Once
}

// NewApp constructs Aera's backend services.
func NewApp() *App {
	hub := services.NewHub(nil)
	prefStore := prefs.NewStore("")
	r, err := runner.NewAuto()
	if err != nil {
		hub.Log("core", "error", fmt.Sprintf("Failed to locate Mole core engine: %v", err))
		r = &runner.Runner{}
	}

	st := services.NewStatusService(hub)
	an := services.NewAnalyzeService(hub)
	cl := services.NewCleanService(hub, r)
	un := services.NewUninstallService(hub, r)
	su := services.NewStartupService(hub)
	sl := services.NewSlimService(hub, r)
	op := services.NewOptimizeService(hub, r)
	au := services.NewAuditService(hub)
	ss := services.NewSmartScanService(hub, st, cl, an)
	hi := services.NewHistoryService(r)
	wl := services.NewWhitelistService("")

	return &App{
		hub:       hub,
		runner:    r,
		prefs:     prefStore,
		status:    st,
		analyze:   an,
		clean:     cl,
		uninstall: un,
		startupSvc: su,
		slim:      sl,
		optimize:  op,
		auditSvc:  au,
		smartScan: ss,
		history:   hi,
		whitelist: wl,
		initErr:   err,
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.hub.SetEmitter(func(eventName string, data ...any) {
		wailsRuntime.EventsEmit(ctx, eventName, data...)
	})
	a.hub.Log("core", "info", "Aera 已就绪（内核路径："+a.runner.MoleRoot+"）")
	a.status.Start(ctx)
}

func (a *App) domReady(ctx context.Context) {
	macos.EnableNativeFrostedGlass()
	p := a.prefs.Load()
	if p.MenuBarEnabled {
		if err := macos.SyncMenuBarHelper(true); err != nil {
			a.hub.Log("core", "warn", "启动独立顶栏助手失败："+err.Error())
		}
	}
	if p.WatchdogEnabled {
		if err := macos.SyncWatchdogAgent(true, p.WatchdogIntervalHours, p.WatchdogMinFreeGB); err != nil {
			a.hub.Log("core", "warn", "同步定时巡检任务失败："+err.Error())
		}
	}
}

// beginShutdown tears down in-flight scans and child process groups immediately and idempotently.
// Called from both OnBeforeClose (before WKWebView teardown) and OnShutdown so Cmd+Q never hangs.
func (a *App) beginShutdown() {
	a.shutdownOnce.Do(func() {
		// 1. Silence Wails JS event emission immediately so background scans never deadlock a closing WebView.
		a.hub.SetEmitter(nil)
		// 2. Stop telemetry loop and cancel every active scan context (SmartScan, Clean, Analyze, Audit).
		a.status.Stop()
		a.hub.CancelAll()
		// 3. Kill all active shell bridge process groups immediately (no orphan find/du/bash subshells).
		if a.runner != nil {
			a.runner.KillAllImmediate()
		}
		// 4. Non-blocking sudo timestamp revocation (no-op unless sudo was actually used).
		go macos.RevokeSudoSession()
		// 5. Hard failsafe: if WKWebView stalls tearing down an in-flight IPC promise, still exit cleanly.
		time.AfterFunc(900*time.Millisecond, func() {
			os.Exit(0)
		})
	})
}

func (a *App) shutdown(ctx context.Context) {
	// NOTE: Intentionally keep standalone AeraMenu.app helper alive if enabled (process split!)
	a.beginShutdown()
}

// ConsumeLaunchRoute returns a one-shot target route passed by AeraMenu (e.g. "clean").
func (a *App) ConsumeLaunchRoute() string {
	return macos.ConsumeLaunchRoute()
}

// TestWatchdogNow runs the zero-resident watchdog check once immediately and returns its summary.
func (a *App) TestWatchdogNow() (string, error) {
	p := a.prefs.Load()
	return macos.RunWatchdogCheckNow(p.WatchdogMinFreeGB)
}

// --- App Metadata & System Integration ---

func (a *App) GetAppInfo() AppInfo {
	return AppInfo{
		Name:      "Aera",
		Version:   "0.1.0",
		Arch:      runtime.GOARCH,
		MoleRoot:  a.runner.MoleRoot,
		PrefsPath: a.prefs.Path(),
		License:   "GPL-3.0",
	}
}

func (a *App) CheckFullDiskAccess() macos.FDAStatus {
	return macos.CheckFullDiskAccess()
}

func (a *App) OpenFullDiskAccessSettings() error {
	return macos.OpenFullDiskAccessSettings()
}

func (a *App) RevealInFinder(path string) error {
	return macos.RevealInFinder(path)
}

func (a *App) OpenPath(path string) error {
	return macos.OpenPath(path)
}

func (a *App) OpenTrash() error {
	return macos.OpenTrash()
}

func (a *App) GetFileIcon(path string) string {
	return macos.FileIconDataURL(path, 64)
}

func (a *App) GetHomeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

// SelectDirectory opens a native macOS folder chooser dialog (NSOpenPanel).
func (a *App) SelectDirectory(title string) (string, error) {
	if title == "" {
		title = "选择目录"
	}
	home, _ := os.UserHomeDir()
	return wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:                title,
		DefaultDirectory:     home,
		CanCreateDirectories: false,
	})
}

// --- Preferences ---

func (a *App) GetPreferences() prefs.Preferences {
	return a.prefs.Load()
}

func (a *App) SavePreferences(p prefs.Preferences) (prefs.Preferences, error) {
	saved, err := a.prefs.Save(p)
	if err == nil {
		if herr := macos.SyncMenuBarHelper(saved.MenuBarEnabled); herr != nil {
			a.hub.Log("core", "warn", "顶栏助手切换提示："+herr.Error())
		}
		if werr := macos.SyncWatchdogAgent(saved.WatchdogEnabled, saved.WatchdogIntervalHours, saved.WatchdogMinFreeGB); werr != nil {
			a.hub.Log("core", "warn", "定时巡检配置提示："+werr.Error())
		}
		a.hub.Log("core", "info", fmt.Sprintf("已保存设置（天气=%s，顶栏=%v，定时巡检=%v）", saved.WeatherMode, saved.MenuBarEnabled, saved.WatchdogEnabled))
	}
	return saved, err
}

// --- Live Logs & Task Control ---

func (a *App) GetRecentLogs() []runner.LogEntry {
	return a.hub.RecentLogs()
}

func (a *App) ClearLogs() {
	a.hub.ClearLogs()
}

func (a *App) CancelTask(module string) bool {
	return a.hub.CancelTask(module)
}

// --- Status Monitor (In-process Go) ---

func (a *App) GetLatestStatus() (statuscore.StreamUpdate, error) {
	return a.status.Latest()
}

func (a *App) SetStatusMode(mode string) {
	a.status.SetMode(mode)
}

func (a *App) GetProcessDetails(sortBy string, limit int) ([]statuscore.ProcessInfo, error) {
	return a.status.GetProcessDetails(a.ctx, sortBy, limit)
}

func (a *App) GetHardwareDetail(includeNetGeo bool) hwdetail.HardwareDetail {
	// Strictly local hardware telemetry; public IP is only fetched when user clicks LookupPublicIP().
	return hwdetail.Default().Collect(false)
}

// LookupPublicIP performs an explicit opt-in HTTPS-only public IP / Geo / ISP lookup via ipwho.is.
func (a *App) LookupPublicIP() hwdetail.HardwareDetail {
	return hwdetail.Default().LookupPublicIP(a.ctx)
}

// --- Smart Scan ---

func (a *App) RunSmartScan() (services.SmartScanResult, error) {
	return a.smartScan.Run(a.ctx)
}

// --- Deep Clean ---

func (a *App) ScanClean(includeSystem bool) (services.CleanScanResult, error) {
	return a.clean.Scan(a.ctx, includeSystem)
}

func (a *App) GetLastCleanScan() *services.CleanScanResult {
	return a.clean.LastScan()
}

func (a *App) PrecheckCleanSelection(selectedIDs []string) services.CleanPrecheckResult {
	return a.clean.PrecheckSelection(selectedIDs)
}

func (a *App) ExecuteClean(selectedIDs []string, includeSystem bool, moveToTrash bool, dryRun bool) (services.CleanExecuteResult, error) {
	return a.clean.Execute(a.ctx, selectedIDs, includeSystem, moveToTrash, dryRun)
}

// --- P2: Apps (Uninstaller, App Slim, System Optimize) ---

func (a *App) ListInstalledApps() ([]services.UninstallApp, error) {
	return a.uninstall.ListApps(a.ctx, false)
}

func (a *App) RefreshInstalledApps() ([]services.UninstallApp, error) {
	return a.uninstall.ListApps(a.ctx, true)
}

func (a *App) InspectAppForUninstall(appPath, bundleID, appName string) (services.UninstallInspectResult, error) {
	return a.uninstall.InspectApp(a.ctx, appPath, bundleID, appName)
}

func (a *App) ExecuteUninstall(req services.UninstallExecuteRequest) (services.UninstallExecuteResult, error) {
	return a.uninstall.Execute(a.ctx, req)
}

func (a *App) ScanStartupItems() (services.StartupScanResult, error) {
	return a.startupSvc.Scan(a.ctx)
}

func (a *App) ToggleStartupItem(item services.StartupItem, enable bool) (services.StartupActionResult, error) {
	return a.startupSvc.Toggle(a.ctx, item, enable)
}

func (a *App) TrashZombieStartupItem(item services.StartupItem) (services.StartupActionResult, error) {
	return a.startupSvc.TrashZombie(a.ctx, item)
}

func (a *App) OpenLoginItemsSettings() error {
	return a.startupSvc.OpenLoginItemsSettings()
}

func (a *App) ScanSlimApps() (services.SlimScanResult, error) {
	return a.slim.Scan(a.ctx)
}

func (a *App) ExecuteSlimApps(paths []string, dryRun bool) (services.SlimExecuteResult, error) {
	return a.slim.Execute(a.ctx, paths, dryRun)
}

func (a *App) ListOptimizeTasks() (services.OptimizeScanResult, error) {
	return a.optimize.ListTasks(a.ctx)
}

func (a *App) ExecuteOptimizeTasks(actions []string, includeSudo bool, dryRun bool) (services.OptimizeExecuteResult, error) {
	return a.optimize.Execute(a.ctx, actions, includeSudo, dryRun)
}

// --- P3: Layer 2 Deep Audit Workbench (100% unchecked by default) ---

func (a *App) RunDeepAudit() (audit.FullAuditSnapshot, error) {
	return a.auditSvc.RunFullAudit(a.ctx)
}

func (a *App) GetCachedDeepAudit() *audit.FullAuditSnapshot {
	return a.auditSvc.GetCached()
}

func (a *App) CleanAuditBundles(bundles []audit.AppLeftoverBundle) (audit.BundleCleanResult, error) {
	return a.auditSvc.CleanAuditBundles(a.ctx, bundles)
}

func (a *App) KeepAuditEntity(key, displayName string) ([]audit.AuditKeepEntry, error) {
	return a.auditSvc.KeepAuditEntity(key, displayName)
}

func (a *App) UnkeepAuditEntity(key string) ([]audit.AuditKeepEntry, error) {
	return a.auditSvc.UnkeepAuditEntity(key)
}

func (a *App) TrashAuditPaths(paths []string, sizes map[string]int64) analyzecore.TrashResult {
	return a.auditSvc.TrashAuditPaths(paths, sizes)
}

type PersistenceRemoveResult struct {
	Removed  int      `json:"removed"`
	Warnings []string `json:"warnings,omitempty"`
}

func (a *App) RemovePersistenceItems(items []audit.PersistenceItem) (PersistenceRemoveResult, error) {
	n, warns, err := a.auditSvc.RemovePersistenceItems(a.ctx, items)
	return PersistenceRemoveResult{Removed: n, Warnings: warns}, err
}

func (a *App) PreviewHookCleanup(selected []audit.HookEntry) ([]audit.HookDiffPreview, error) {
	return a.auditSvc.PreviewHookCleanup(selected)
}

func (a *App) ApplyHookCleanup(selected []audit.HookEntry) (audit.HookApplyResult, error) {
	return a.auditSvc.ApplyHookCleanup(selected)
}

func (a *App) RollbackHookBackup(originalPath, backupPath string) error {
	return a.auditSvc.RollbackHookBackup(originalPath, backupPath)
}

func (a *App) UninstallGlobalCLI(tool audit.GlobalCLITool) (string, error) {
	return a.auditSvc.UninstallGlobalCLI(a.ctx, tool)
}

// --- Disk Lens (Analyze - In-process Go) ---

func (a *App) ScanDiskOverview() (analyzecore.ScanOutput, error) {
	return a.analyze.ScanOverview(a.ctx, false)
}

func (a *App) RefreshDiskOverview() (analyzecore.ScanOutput, error) {
	return a.analyze.ScanOverview(a.ctx, true)
}

func (a *App) ScanDirectory(targetPath string) (analyzecore.ScanOutput, error) {
	return a.analyze.ScanDirectory(a.ctx, targetPath, false)
}

func (a *App) RefreshDirectory(targetPath string) (analyzecore.ScanOutput, error) {
	return a.analyze.ScanDirectory(a.ctx, targetPath, true)
}

func (a *App) TrashDiskPaths(paths []string, sizes map[string]int64) analyzecore.TrashResult {
	return a.analyze.TrashPaths(paths, sizes)
}

func (a *App) ListMountedVolumes() []analyzecore.Entry {
	return a.analyze.ListVolumes()
}

// --- History (Shared Mole operations.log) ---

func (a *App) LoadHistory(limit int) (services.HistoryResult, error) {
	return a.history.Load(a.ctx, limit)
}

// --- Whitelist & Purge Paths (Shared ~/.config/mole/) ---

func (a *App) LoadWhitelistConfig() (services.WhitelistConfig, error) {
	return a.whitelist.Load()
}

func (a *App) SaveCleanWhitelist(patterns []string) ([]string, error) {
	res, err := a.whitelist.SaveCleanPatterns(patterns)
	if err == nil {
		a.hub.Log("whitelist", "success", fmt.Sprintf("Saved %d clean whitelist rule(s)", len(res)))
	}
	return res, err
}

func (a *App) AddCleanWhitelistPattern(pattern string) ([]string, error) {
	res, err := a.whitelist.AddCleanPattern(pattern)
	if err == nil {
		a.hub.Log("whitelist", "success", "Protected in whitelist: "+pattern)
	}
	return res, err
}

func (a *App) RemoveCleanWhitelistPattern(pattern string) ([]string, error) {
	res, err := a.whitelist.RemoveCleanPattern(pattern)
	if err == nil {
		a.hub.Log("whitelist", "info", "Removed from whitelist: "+pattern)
	}
	return res, err
}

func (a *App) SavePurgePaths(paths []string) ([]string, error) {
	res, err := a.whitelist.SavePurgePaths(paths)
	if err == nil {
		a.hub.Log("whitelist", "success", fmt.Sprintf("Saved %d custom purge scan root(s)", len(res)))
	}
	return res, err
}
