package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/audit"
	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/tw93/mole/pkg/analyzecore"
)

// StartupItem represents a macOS background resident / login item / LaunchAgent / LaunchDaemon
// with live process RAM/CPU telemetry, zombie detection, and reversible governance controls.
type StartupItem struct {
	ID            string  `json:"id"`
	Label         string  `json:"label"`
	DisplayName   string  `json:"display_name"`
	AppName       string  `json:"app_name"`
	AppPath       string  `json:"app_path,omitempty"`
	IconDataURL   string  `json:"icon_data_url,omitempty"`
	Scope         string  `json:"scope"` // "user_agent" | "system_agent" | "system_daemon" | "btm_agent"
	PlistPath     string  `json:"plist_path,omitempty"`
	Executable    string  `json:"executable,omitempty"`
	CommandLine   string  `json:"command_line,omitempty"`
	Trigger       string  `json:"trigger"` // "keep_alive" | "run_at_load" | "periodic" | "background"
	TriggerLabel  string  `json:"trigger_label"`
	StartInterval int     `json:"start_interval,omitempty"`
	Enabled       bool    `json:"enabled"`
	Running       bool    `json:"running"`
	PID           int     `json:"pid,omitempty"`
	ProcessCount  int     `json:"process_count,omitempty"`
	MemoryBytes   int64   `json:"memory_bytes"`
	CPUPercent    float64 `json:"cpu_percent"`
	IsZombie      bool    `json:"is_zombie"`
	ZombieReason  string  `json:"zombie_reason,omitempty"`
	RequiresSudo  bool    `json:"requires_sudo"`
	CanToggle     bool    `json:"can_toggle"`
	CanTrash      bool    `json:"can_trash"`
	IsAeraSelf    bool    `json:"is_aera_self,omitempty"`
}

// StartupScanResult summarizes all discovered third-party startup & background resident items.
type StartupScanResult struct {
	Items            []StartupItem `json:"items"`
	TotalCount       int           `json:"total_count"`
	RunningCount     int           `json:"running_count"`
	EnabledCount     int           `json:"enabled_count"`
	ZombieCount      int           `json:"zombie_count"`
	TotalMemoryBytes int64         `json:"total_memory_bytes"`
	DurationMs       int64         `json:"duration_ms"`
}

// StartupActionResult reports the outcome of toggling or trashing a startup item.
type StartupActionResult struct {
	OK      bool   `json:"ok"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
	Message string `json:"message"`
}

// StartupService inspects and governs macOS LaunchAgents, LaunchDaemons, and running BTM agents.
type StartupService struct {
	hub *Hub
}

func NewStartupService(hub *Hub) *StartupService {
	return &StartupService{hub: hub}
}

type rawLaunchPlist struct {
	Label                       string   `json:"Label"`
	Program                     string   `json:"Program"`
	ProgramArguments            []string `json:"ProgramArguments"`
	KeepAlive                   any      `json:"KeepAlive"`
	StartInterval               int      `json:"StartInterval"`
	RunAtLoad                   bool     `json:"RunAtLoad"`
	Disabled                    *bool    `json:"Disabled"`
	AssociatedBundleIdentifiers any      `json:"AssociatedBundleIdentifiers"`
}

type procMetric struct {
	pid  int
	ppid int
	rss  int64
	cpu  float64
	args string
}

type launchJobInfo struct {
	pid int
}

func (p rawLaunchPlist) target(name string) (string, string) {
	label := strings.TrimSpace(p.Label)
	if label == "" {
		label = strings.TrimSuffix(name, ".plist")
	}
	exe := strings.TrimSpace(p.Program)
	if exe == "" && len(p.ProgramArguments) > 0 {
		exe = strings.TrimSpace(p.ProgramArguments[0])
	}
	return label, exe
}

func missingStartupReason(label, exe string, jobs map[string]launchJobInfo) string {
	if _, loaded := jobs[label]; jobs == nil || loaded {
		return ""
	}
	if exe == "" {
		return "空壳配置文件（无有效启动程序）"
	}
	if audit.MissingLocalTarget(exe) {
		return "目标程序已卸载或路径缺失"
	}
	return ""
}

// Scan discovers user/system LaunchAgents, LaunchDaemons, and active third-party background agents,
// combining them with live process-tree memory/CPU metrics and launchd disabled-override state.
func (s *StartupService) Scan(parent context.Context) (StartupScanResult, error) {
	ctx, done := s.hub.StartTask(parent, "startup")
	defer done()

	start := time.Now()
	home, _ := os.UserHomeDir()
	uid := strconv.Itoa(os.Getuid())

	var (
		wg          sync.WaitGroup
		jobs        map[string]launchJobInfo
		userDis     map[string]bool
		sysDis      map[string]bool
		procs       map[int]procMetric
		childrenMap map[int][]int
		appIndex    map[string]installedAppRef
	)

	wg.Add(5)
	go func() {
		defer wg.Done()
		jobs = collectLaunchctlJobs(ctx)
	}()
	go func() {
		defer wg.Done()
		userDis = collectDisabledOverrides(ctx, "gui/"+uid)
	}()
	go func() {
		defer wg.Done()
		sysDis = collectDisabledOverrides(ctx, "system")
	}()
	go func() {
		defer wg.Done()
		procs, childrenMap = collectProcessTreeMetrics(ctx)
	}()
	go func() {
		defer wg.Done()
		appIndex = indexInstalledAppsForStartup(home)
	}()
	wg.Wait()

	items := s.scanFromDirs(ctx, []startupDirSpec{
		{dir: filepath.Join(home, "Library", "LaunchAgents"), scope: "user_agent", needSudo: false},
		{dir: "/Library/LaunchAgents", scope: "system_agent", needSudo: true},
		{dir: "/Library/LaunchDaemons", scope: "system_daemon", needSudo: true},
	}, jobs, userDis, sysDis, procs, childrenMap, appIndex)

	seenLabels := make(map[string]bool, len(items))
	for _, it := range items {
		seenLabels[it.Label] = true
	}

	// Include live third-party macOS SMAppService / BTM background agents from launchctl list
	// that do not have a loose plist in ~/Library/LaunchAgents or /Library/LaunchDaemons.
	for label, job := range jobs {
		if job.pid <= 0 || seenLabels[label] || shouldSkipSystemLabel(label) {
			continue
		}
		pm, ok := procs[job.pid]
		if !ok {
			continue
		}
		exe := firstArgToken(pm.args)
		memBytes, cpuPct, pCount := aggregateTreeMetrics(job.pid, procs, childrenMap)
		appName, appPath := resolveOwnerApp(label, exe, nil, appIndex)
		displayName := friendlyStartupName(label, appName)
		isAera := strings.HasPrefix(strings.ToLower(label), "io.aera.")
		disabled := userDis[label]

		items = append(items, StartupItem{
			ID:           "btm:" + label,
			Label:        label,
			DisplayName:  displayName,
			AppName:      appName,
			AppPath:      appPath,
			Scope:        "btm_agent",
			Executable:   exe,
			CommandLine:  pm.args,
			Trigger:      "background",
			TriggerLabel: "后台驻留（系统托管）",
			Enabled:      !disabled,
			Running:      true,
			PID:          job.pid,
			ProcessCount: pCount,
			MemoryBytes:  memBytes,
			CPUPercent:   cpuPct,
			RequiresSudo: false,
			CanToggle:    !isAera,
			CanTrash:     false,
			IsAeraSelf:   isAera,
		})
	}

	// Resolve real macOS app icons concurrently (bounded worker pool).
	var iconWg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range items {
		iconTarget := items[i].AppPath
		if iconTarget == "" && items[i].Executable != "" && strings.HasPrefix(items[i].Executable, "/") {
			if _, err := os.Stat(items[i].Executable); err == nil {
				iconTarget = items[i].Executable
			}
		}
		if iconTarget == "" {
			continue
		}
		iconWg.Add(1)
		go func(idx int, target string) {
			defer iconWg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			items[idx].IconDataURL = macos.FileIconDataURL(target, 48)
		}(i, iconTarget)
	}
	iconWg.Wait()

	// Sort: Zombies first (actionable dead entries), then running by RAM desc, then enabled, then label.
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsZombie != items[j].IsZombie {
			return items[i].IsZombie
		}
		if items[i].Running != items[j].Running {
			return items[i].Running
		}
		if items[i].MemoryBytes != items[j].MemoryBytes {
			return items[i].MemoryBytes > items[j].MemoryBytes
		}
		if items[i].Enabled != items[j].Enabled {
			return items[i].Enabled
		}
		return strings.ToLower(items[i].DisplayName) < strings.ToLower(items[j].DisplayName)
	})

	res := StartupScanResult{
		Items:      items,
		TotalCount: len(items),
		DurationMs: time.Since(start).Milliseconds(),
	}
	for _, it := range items {
		if it.Running {
			res.RunningCount++
			res.TotalMemoryBytes += it.MemoryBytes
		}
		if it.Enabled && !it.IsZombie {
			res.EnabledCount++
		}
		if it.IsZombie {
			res.ZombieCount++
		}
	}

	s.hub.Log("startup", "info", fmt.Sprintf("后台驻留扫描完成：共 %d 项（运行中 %d，僵尸 %d，耗时 %dms）",
		res.TotalCount, res.RunningCount, res.ZombieCount, res.DurationMs))
	return res, nil
}

type startupDirSpec struct {
	dir      string
	scope    string
	needSudo bool
}

func (s *StartupService) scanFromDirs(
	ctx context.Context,
	specs []startupDirSpec,
	jobs map[string]launchJobInfo,
	userDis map[string]bool,
	sysDis map[string]bool,
	procs map[int]procMetric,
	childrenMap map[int][]int,
	appIndex map[string]installedAppRef,
) []StartupItem {
	items := make([]StartupItem, 0, 24)

	for _, sp := range specs {
		entries, err := os.ReadDir(sp.dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			name := ent.Name()
			if !strings.HasSuffix(name, ".plist") || shouldSkipSystemLabel(strings.TrimSuffix(name, ".plist")) {
				continue
			}
			fullPath := filepath.Join(sp.dir, name)
			parsed, parseErr := readLaunchPlistJSON(ctx, fullPath)

			label, exe := parsed.target(name)
			if shouldSkipSystemLabel(label) {
				continue
			}

			cmdLine := strings.Join(parsed.ProgramArguments, " ")

			// Determine live PID / process-tree RAM & CPU
			pid := 0
			if job, ok := jobs[label]; ok && job.pid > 0 {
				pid = job.pid
			} else if sp.scope == "system_daemon" && exe != "" {
				// System daemons run in root's launchd domain (not listed in user `launchctl list`),
				// so match them directly from the global process table by exact executable path.
				pid = findPIDByExecutable(exe, procs)
			}

			var memBytes int64
			var cpuPct float64
			var pCount int
			if pid > 0 {
				memBytes, cpuPct, pCount = aggregateTreeMetrics(pid, procs, childrenMap)
			}

			zombieReason := ""
			if parseErr == nil && pid == 0 && ent.Type().IsRegular() {
				zombieReason = missingStartupReason(label, exe, jobs)
			}
			isZombie := zombieReason != ""

			// Effective enabled state: check launchd override map first, then plist Disabled key.
			disabled := false
			if sp.scope == "system_daemon" {
				if v, has := sysDis[label]; has {
					disabled = v
				} else if parseErr == nil && parsed.Disabled != nil && *parsed.Disabled {
					disabled = true
				}
			} else {
				if v, has := userDis[label]; has {
					disabled = v
				} else if parseErr == nil && parsed.Disabled != nil && *parsed.Disabled {
					disabled = true
				}
			}

			keepAlive := parseErr == nil && isTruthyAny(parsed.KeepAlive)
			trigger, triggerLabel := classifyTrigger(keepAlive, parseErr == nil && parsed.RunAtLoad, parsed.StartInterval, isZombie)

			assocBundles := extractAssociatedBundles(parsed.AssociatedBundleIdentifiers)
			appName, appPath := resolveOwnerApp(label, exe, assocBundles, appIndex)
			displayName := friendlyStartupName(label, appName)
			isAera := strings.HasPrefix(strings.ToLower(label), "io.aera.")

			items = append(items, StartupItem{
				ID:            sp.scope + ":" + label,
				Label:         label,
				DisplayName:   displayName,
				AppName:       appName,
				AppPath:       appPath,
				Scope:         sp.scope,
				PlistPath:     fullPath,
				Executable:    exe,
				CommandLine:   cmdLine,
				Trigger:       trigger,
				TriggerLabel:  triggerLabel,
				StartInterval: parsed.StartInterval,
				Enabled:       !disabled && !isZombie,
				Running:       pid > 0,
				PID:           pid,
				ProcessCount:  pCount,
				MemoryBytes:   memBytes,
				CPUPercent:    cpuPct,
				IsZombie:      isZombie,
				ZombieReason:  zombieReason,
				RequiresSudo:  sp.needSudo,
				CanToggle:     parseErr == nil && !isZombie && !isAera,
				CanTrash:      isZombie && !sp.needSudo,
				IsAeraSelf:    isAera,
			})
		}
	}

	return items
}

// Toggle reversibly disables or re-enables a startup / background resident item without deleting its plist.
func (s *StartupService) Toggle(parent context.Context, item StartupItem, enable bool) (StartupActionResult, error) {
	if item.Label == "" || shouldSkipSystemLabel(item.Label) {
		return StartupActionResult{}, fmt.Errorf("拒绝修改系统受保护服务")
	}
	if item.IsAeraSelf {
		return StartupActionResult{}, fmt.Errorf("请在「设置 → 系统与安全」中管理 Aera 自身任务")
	}

	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	uid := strconv.Itoa(os.Getuid())

	if item.RequiresSudo {
		ok, err := macos.EnsureSudoSession(ctx, fmt.Sprintf("Aera 需要管理员权限以%s系统级后台项「%s」。", actionVerb(enable), item.DisplayName))
		if err != nil {
			return StartupActionResult{}, err
		}
		if !ok {
			return StartupActionResult{OK: false, Label: item.Label, Enabled: item.Enabled, Message: "已取消管理员授权"}, nil
		}
		domain := "system"
		if item.Scope == "system_agent" {
			domain = "gui/" + uid
		}
		if enable {
			_ = exec.CommandContext(ctx, "/usr/bin/sudo", "-n", "/bin/launchctl", "enable", domain+"/"+item.Label).Run()
			if item.PlistPath != "" {
				_ = exec.CommandContext(ctx, "/usr/bin/sudo", "-n", "/bin/launchctl", "bootstrap", domain, item.PlistPath).Run()
			}
			s.hub.Log("startup", "success", fmt.Sprintf("已恢复系统级后台项：%s", item.Label))
			return StartupActionResult{OK: true, Label: item.Label, Enabled: true, Message: "已恢复启动"}, nil
		}
		_ = exec.CommandContext(ctx, "/usr/bin/sudo", "-n", "/bin/launchctl", "disable", domain+"/"+item.Label).Run()
		if item.PlistPath != "" {
			_ = exec.CommandContext(ctx, "/usr/bin/sudo", "-n", "/bin/launchctl", "bootout", domain, item.PlistPath).Run()
		}
		_ = exec.CommandContext(ctx, "/usr/bin/sudo", "-n", "/bin/launchctl", "kill", "SIGTERM", domain+"/"+item.Label).Run()
		s.hub.Log("startup", "success", fmt.Sprintf("已暂停系统级后台项：%s", item.Label))
		return StartupActionResult{OK: true, Label: item.Label, Enabled: false, Message: "已安全暂停（可随时恢复）"}, nil
	}

	// User-scoped LaunchAgent or running BTM agent (zero sudo!)
	domain := "gui/" + uid
	if enable {
		_ = exec.CommandContext(ctx, "/bin/launchctl", "enable", domain+"/"+item.Label).Run()
		if item.PlistPath != "" {
			_ = exec.CommandContext(ctx, "/bin/launchctl", "bootstrap", domain, item.PlistPath).Run()
		}
		s.hub.Log("startup", "success", fmt.Sprintf("已恢复后台项：%s", item.Label))
		return StartupActionResult{OK: true, Label: item.Label, Enabled: true, Message: "已恢复启动"}, nil
	}

	_ = exec.CommandContext(ctx, "/bin/launchctl", "disable", domain+"/"+item.Label).Run()
	if item.PlistPath != "" {
		_ = exec.CommandContext(ctx, "/bin/launchctl", "bootout", domain, item.PlistPath).Run()
	}
	_ = exec.CommandContext(ctx, "/bin/launchctl", "kill", "SIGTERM", domain+"/"+item.Label).Run()
	s.hub.Log("startup", "success", fmt.Sprintf("已暂停后台项：%s（配置文件保留，可随时重新开启）", item.Label))
	return StartupActionResult{OK: true, Label: item.Label, Enabled: false, Message: "已安全暂停（可随时恢复）"}, nil
}

// TrashZombie moves a dead user-level LaunchAgent plist safely into the macOS Finder Trash.
func (s *StartupService) TrashZombie(parent context.Context, item StartupItem) (StartupActionResult, error) {
	home, _ := os.UserHomeDir()
	userAgentsDir := filepath.Clean(filepath.Join(home, "Library", "LaunchAgents"))
	cleanPath := filepath.Clean(item.PlistPath)
	if home == "" || !item.IsZombie || item.RequiresSudo || filepath.Dir(cleanPath) != userAgentsDir || !strings.HasSuffix(cleanPath, ".plist") {
		return StartupActionResult{}, fmt.Errorf("仅支持将用户级僵尸自启项移入废纸篓")
	}

	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	info, err := os.Lstat(cleanPath)
	if err != nil || !info.Mode().IsRegular() {
		return StartupActionResult{}, fmt.Errorf("无法核实自启配置，请重新扫描")
	}
	parsed, err := readLaunchPlistJSON(ctx, cleanPath)
	label, exe := parsed.target(filepath.Base(cleanPath))
	if err != nil || label != item.Label || exe != item.Executable || shouldSkipSystemLabel(label) ||
		missingStartupReason(label, exe, collectLaunchctlJobs(ctx)) == "" || ctx.Err() != nil {
		return StartupActionResult{}, fmt.Errorf("自启项状态已变化或无法核实，请重新扫描")
	}
	res := analyzecore.TrashPaths([]string{cleanPath}, map[string]int64{cleanPath: info.Size()})
	if len(res.RemovedPaths) == 0 {
		reason := res.Failed[cleanPath]
		if reason == "" {
			reason = "移入废纸篓失败"
		}
		return StartupActionResult{OK: false, Label: item.Label, Message: reason}, fmt.Errorf("%s", reason)
	}
	s.hub.Log("startup", "success", fmt.Sprintf("已将僵尸自启项移入废纸篓：%s", filepath.Base(cleanPath)))
	return StartupActionResult{OK: true, Label: item.Label, Enabled: false, Message: "已移入废纸篓（可随时放回原处）"}, nil
}

// OpenLoginItemsSettings opens macOS System Settings -> General -> Login Items & Extensions.
func (s *StartupService) OpenLoginItemsSettings() error {
	return exec.Command("/usr/bin/open", "x-apple.systempreferences:com.apple.LoginItems-Settings.extension").Start()
}

// --- Helpers ---

func actionVerb(enable bool) string {
	if enable {
		return "恢复"
	}
	return "暂停"
}

func shouldSkipSystemLabel(label string) bool {
	low := strings.ToLower(strings.TrimSpace(label))
	if low == "" {
		return true
	}
	if strings.HasPrefix(low, "com.apple.") ||
		strings.HasPrefix(low, "application.") ||
		strings.HasPrefix(low, "com.openssh.") ||
		strings.HasPrefix(low, "org.macosforge.") {
		return true
	}
	return false
}

func readLaunchPlistJSON(ctx context.Context, path string) (rawLaunchPlist, error) {
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(tctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", path).Output()
	if err != nil {
		return rawLaunchPlist{}, err
	}
	var lp rawLaunchPlist
	if err := json.Unmarshal(out, &lp); err != nil {
		return rawLaunchPlist{}, err
	}
	return lp, nil
}

func isTruthyAny(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case map[string]any:
		return len(x) > 0
	default:
		return false
	}
}

func extractAssociatedBundles(v any) []string {
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) != "" {
			return []string{strings.TrimSpace(x)}
		}
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}

func classifyTrigger(keepAlive, runAtLoad bool, interval int, isZombie bool) (string, string) {
	if isZombie {
		return "zombie", "无效僵尸项"
	}
	if keepAlive {
		return "keep_alive", "常驻保活"
	}
	if interval > 0 {
		return "periodic", formatIntervalCN(interval)
	}
	if runAtLoad {
		return "run_at_load", "开机自启"
	}
	return "background", "按需唤醒"
}

func formatIntervalCN(sec int) string {
	if sec < 60 {
		return fmt.Sprintf("每 %d 秒唤醒", sec)
	}
	if sec < 3600 {
		return fmt.Sprintf("每 %d 分钟唤醒", sec/60)
	}
	if sec%3600 == 0 {
		return fmt.Sprintf("每 %d 小时唤醒", sec/3600)
	}
	return fmt.Sprintf("每 %.1f 小时唤醒", float64(sec)/3600.0)
}

func collectLaunchctlJobs(ctx context.Context) map[string]launchJobInfo {
	out := make(map[string]launchJobInfo)
	tctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(tctx, "/bin/launchctl", "list").Output()
	if err != nil || len(raw) == 0 {
		return nil
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[2] == "Label" {
			continue
		}
		pid := 0
		if fields[0] != "-" {
			pid, _ = strconv.Atoi(fields[0])
		}
		out[strings.Join(fields[2:], " ")] = launchJobInfo{pid: pid}
	}
	return out
}

var disabledLineRe = regexp.MustCompile(`"([^"]+)"\s*=>\s*(\w+)`)

func collectDisabledOverrides(ctx context.Context, domain string) map[string]bool {
	out := make(map[string]bool)
	tctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(tctx, "/bin/launchctl", "print-disabled", domain).Output()
	if err != nil {
		return out
	}
	return parseDisabledOverridesOutput(string(raw))
}

func parseDisabledOverridesOutput(text string) map[string]bool {
	out := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		m := disabledLineRe.FindStringSubmatch(line)
		if len(m) != 3 {
			continue
		}
		val := strings.ToLower(m[2])
		if val == "disabled" || val == "true" {
			out[m[1]] = true
		} else if val == "enabled" || val == "false" {
			out[m[1]] = false
		}
	}
	return out
}

func collectProcessTreeMetrics(ctx context.Context) (map[int]procMetric, map[int][]int) {
	procs := make(map[int]procMetric, 256)
	children := make(map[int][]int, 128)

	tctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(tctx, "/bin/ps", "-axo", "pid=,ppid=,rss=,%cpu=,args=").Output()
	if err != nil {
		return procs, children
	}

	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		rssKB, err3 := strconv.ParseInt(fields[2], 10, 64)
		cpuVal, _ := strconv.ParseFloat(fields[3], 64)
		if err1 != nil || err2 != nil || err3 != nil || pid <= 0 {
			continue
		}
		args := strings.Join(fields[4:], " ")
		procs[pid] = procMetric{
			pid:  pid,
			ppid: ppid,
			rss:  rssKB * 1024,
			cpu:  cpuVal,
			args: args,
		}
		children[ppid] = append(children[ppid], pid)
	}
	return procs, children
}

func aggregateTreeMetrics(rootPID int, procs map[int]procMetric, children map[int][]int) (int64, float64, int) {
	if rootPID <= 0 {
		return 0, 0, 0
	}
	visited := make(map[int]bool, 8)
	queue := []int{rootPID}
	var totalMem int64
	var totalCPU float64
	count := 0

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		if pm, ok := procs[cur]; ok {
			totalMem += pm.rss
			totalCPU += pm.cpu
			count++
		}
		for _, ch := range children[cur] {
			if !visited[ch] {
				queue = append(queue, ch)
			}
		}
	}
	return totalMem, totalCPU, count
}

func findPIDByExecutable(exe string, procs map[int]procMetric) int {
	if exe == "" {
		return 0
	}
	for pid, pm := range procs {
		if pm.args == exe || strings.HasPrefix(pm.args, exe+" ") {
			return pid
		}
	}
	return 0
}

func firstArgToken(args string) string {
	args = strings.TrimSpace(args)
	if args == "" {
		return ""
	}
	// Handle macOS paths with spaces ending inside .app/Contents/MacOS/...
	if idx := strings.Index(args, ".app/Contents/"); idx > 0 {
		rest := args[idx:]
		if sp := strings.IndexByte(rest, ' '); sp > 0 {
			return args[:idx+sp]
		}
		return args
	}
	if sp := strings.IndexByte(args, ' '); sp > 0 {
		return args[:sp]
	}
	return args
}

type installedAppRef struct {
	name     string
	path     string
	bundleID string
}

func indexInstalledAppsForStartup(home string) map[string]installedAppRef {
	idx := make(map[string]installedAppRef, 128)
	dirs := []string{"/Applications", filepath.Join(home, "Applications")}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".app") {
				continue
			}
			appPath := filepath.Join(d, e.Name())
			appName := strings.TrimSuffix(e.Name(), ".app")
			bid := readQuickBundleID(appPath)
			ref := installedAppRef{name: appName, path: appPath, bundleID: bid}
			if bid != "" {
				idx[strings.ToLower(bid)] = ref
			}
			idx["name:"+strings.ToLower(appName)] = ref
		}
	}
	return idx
}

func readQuickBundleID(appPath string) string {
	raw, err := os.ReadFile(filepath.Join(appPath, "Contents", "Info.plist"))
	if err != nil || len(raw) == 0 || bytes.HasPrefix(raw, []byte("bplist")) {
		return ""
	}
	const keyTag = "<key>CFBundleIdentifier</key>"
	i := strings.Index(string(raw), keyTag)
	if i < 0 {
		return ""
	}
	rest := string(raw)[i+len(keyTag):]
	s := strings.Index(rest, "<string>")
	e := strings.Index(rest, "</string>")
	if s < 0 || e < 0 || e <= s+8 {
		return ""
	}
	return strings.TrimSpace(rest[s+8 : e])
}

func resolveOwnerApp(label, exe string, assocBundles []string, appIndex map[string]installedAppRef) (string, string) {
	// 1. Direct enclosing .app path from executable
	if idx := strings.Index(exe, ".app/"); idx > 0 {
		appPath := exe[:idx+4]
		if _, err := os.Stat(appPath); err == nil {
			return strings.TrimSuffix(filepath.Base(appPath), ".app"), appPath
		}
	}
	// 2. AssociatedBundleIdentifiers exact match
	for _, ab := range assocBundles {
		if ref, ok := appIndex[strings.ToLower(ab)]; ok {
			return ref.name, ref.path
		}
	}
	// 3. Reverse-DNS prefix match against installed apps
	lowLabel := strings.ToLower(label)
	bestLen := 0
	var best installedAppRef
	for k, ref := range appIndex {
		if strings.HasPrefix(k, "name:") || k == "" {
			continue
		}
		if lowLabel == k || strings.HasPrefix(lowLabel, k+".") {
			if len(k) > bestLen {
				bestLen = len(k)
				best = ref
			}
		}
	}
	if bestLen > 0 {
		return best.name, best.path
	}

	// 4. Token match against app names (e.g., com.superlogical.rex.server -> Rex)
	parts := strings.Split(lowLabel, ".")
	for _, p := range parts {
		if len(p) < 3 || p == "com" || p == "org" || p == "net" || p == "app" || p == "agent" || p == "daemon" || p == "helper" || p == "updater" {
			continue
		}
		if ref, ok := appIndex["name:"+p]; ok {
			return ref.name, ref.path
		}
	}

	return guessVendorFromLabel(label), ""
}

func guessVendorFromLabel(label string) string {
	parts := strings.Split(label, ".")
	if len(parts) >= 2 {
		if strings.EqualFold(parts[0], "com") || strings.EqualFold(parts[0], "io") || strings.EqualFold(parts[0], "org") || strings.EqualFold(parts[0], "ai") || strings.EqualFold(parts[0], "sh") || strings.EqualFold(parts[0], "cn") || strings.EqualFold(parts[0], "me") {
			return titleWord(parts[1])
		}
	}
	return titleWord(parts[0])
}

func friendlyStartupName(label, appName string) string {
	low := strings.ToLower(label)
	switch {
	case strings.Contains(low, "googleupdater"):
		return "Google 自动更新服务"
	case strings.Contains(low, "moleapp.systemhelper"):
		return "Mole 系统辅助服务"
	case strings.Contains(low, "cumora"):
		return "Cumora 后台守护进程"
	case strings.Contains(low, "openai.sky"):
		return "OpenAI 后台代理"
	case strings.Contains(low, "rex.server"):
		return "Rex 后台服务"
	case strings.Contains(low, "citrolabs"):
		return "Citro Labs 残留更新器"
	case strings.Contains(low, "aera.watchdog"):
		return "Aera 定时巡检"
	}
	// Strip trailing 64-hex hash suffixes (common on SMAppService agents like com.foo.bar.<sha256>)
	parts := strings.Split(label, ".")
	for len(parts) > 2 && len(parts[len(parts)-1]) >= 24 {
		parts = parts[:len(parts)-1]
	}
	tail := parts[len(parts)-1]
	if appName != "" && !strings.EqualFold(appName, tail) {
		return appName + " · " + titleWord(tail)
	}
	if appName != "" {
		return appName
	}
	return strings.Join(parts, ".")
}

func titleWord(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
