package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type launchPlist struct {
	Label            string   `json:"Label"`
	Program          string   `json:"Program"`
	ProgramArguments []string `json:"ProgramArguments"`
	KeepAlive        any      `json:"KeepAlive"`
	StartInterval    int      `json:"StartInterval"`
	RunAtLoad        bool     `json:"RunAtLoad"`
}

// A missing parent can be a dangling link to an unmounted drive.
func MissingLocalTarget(path string) bool {
	if !filepath.IsAbs(path) || strings.HasPrefix(strings.ToLower(filepath.Clean(path)), "/volumes/") {
		return false
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return false
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if err == nil {
			return info.IsDir()
		}
		if !os.IsNotExist(err) || dir == "/" {
			return false
		}
	}
}

func (p launchPlist) executable() string {
	if p.Program == "" && len(p.ProgramArguments) > 0 {
		return p.ProgramArguments[0]
	}
	return p.Program
}

func (p launchPlist) missingTargetRisk(loaded map[string]bool) (bool, string) {
	switch {
	case loaded[p.Label]:
		return false, "系统仍加载此自启项，建议保留并核对程序路径。"
	case loaded == nil || p.Label == "":
		return false, "无法确认自启项是否仍在加载，请稍后重新扫描。"
	case !MissingLocalTarget(p.executable()):
		return false, "目标可能位于外接磁盘或链接中，请检查路径后重新扫描。"
	default:
		return true, "未找到自启项指向的程序。"
	}
}

// ScanPersistence inspects LaunchAgents, LaunchDaemons, third-party HAL audio drivers,
// and orphan pkgutil receipts strictly read-only.
func ScanPersistence(ctx context.Context, homeDir string) []PersistenceItem {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}

	var items []PersistenceItem
	seq := 0

	// 1. User & System LaunchAgents / LaunchDaemons
	launchDirs := []struct {
		dir      string
		kind     string
		needSudo bool
	}{
		{filepath.Join(homeDir, "Library", "LaunchAgents"), "launch_agent", false},
		{"/Library/LaunchAgents", "launch_agent", true},
		{"/Library/LaunchDaemons", "launch_daemon", true},
	}

	loadedLabels := listLoadedLaunchLabels(ctx)

	for _, ld := range launchDirs {
		entries, err := os.ReadDir(ld.dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			name := ent.Name()
			if ent.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(name, ".plist") || strings.HasPrefix(strings.ToLower(name), "com.apple.") {
				continue
			}
			fullPath := filepath.Join(ld.dir, name)
			parsed, err := parseLaunchPlist(ctx, fullPath)
			if err != nil {
				continue
			}
			label := parsed.Label
			if label == "" {
				label = strings.TrimSuffix(name, ".plist")
			}
			exe := parsed.executable()
			missing := false
			if exe != "" && strings.HasPrefix(exe, "/") {
				if _, statErr := os.Lstat(exe); os.IsNotExist(statErr) {
					missing = true
				}
			}

			keepAlive := isTruthyKeepAlive(parsed.KeepAlive)
			var sizeBytes int64
			if info, err := os.Stat(fullPath); err == nil {
				sizeBytes = info.Size()
			}

			risk := "常规登录自启项"
			safe := false
			if missing {
				safe, risk = parsed.missingTargetRisk(loadedLabels)
			} else if keepAlive && parsed.StartInterval > 0 {
				risk = fmt.Sprintf("常驻保活 + 每 %ds 周期拉起（警惕静默复活）", parsed.StartInterval)
			} else if keepAlive {
				risk = "常驻保活（退出后会被 launchd 自动拉起）"
			} else if parsed.StartInterval > 0 {
				risk = fmt.Sprintf("周期定时拉起（间隔 %ds）", parsed.StartInterval)
			}

			seq++
			items = append(items, PersistenceItem{
				ID:            fmt.Sprintf("persist-%d", seq),
				Kind:          ld.kind,
				SafeToClean:   safe && !ld.needSudo,
				Label:         label,
				Path:          fullPath,
				Executable:    exe,
				BinaryMissing: missing,
				KeepAlive:     keepAlive,
				StartInterval: parsed.StartInterval,
				RunAtLoad:     parsed.RunAtLoad,
				Loaded:        loadedLabels[label],
				RequiresSudo:  ld.needSudo,
				SizeBytes:     sizeBytes,
				RiskNote:      risk,
			})
		}
	}

	// 2. Third-party HAL virtual audio drivers (/Library/Audio/Plug-Ins/HAL)
	halDir := "/Library/Audio/Plug-Ins/HAL"
	if entries, err := os.ReadDir(halDir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if !strings.HasSuffix(name, ".driver") || strings.HasPrefix(name, "Apple") {
				continue
			}
			fullPath := filepath.Join(halDir, name)
			sz := quickMeasureDir(fullPath, 800).sizeBytes
			seq++
			items = append(items, PersistenceItem{
				ID:           fmt.Sprintf("hal-%d", seq),
				Kind:         "hal_driver",
				Label:        strings.TrimSuffix(name, ".driver"),
				Path:         fullPath,
				RequiresSudo: true,
				SizeBytes:    sz,
				RiskNote:     "第三方虚拟声卡 / 音频 HAL 驱动插件",
			})
		}
	}

	// 3. Orphan non-Apple pkgutil receipts (quick bounded probe)
	for _, receipt := range scanOrphanPkgReceipts(ctx) {
		seq++
		receipt.ID = fmt.Sprintf("pkg-%d", seq)
		items = append(items, receipt)
	}

	// Sort: binary_missing first, then keep_alive/periodic, then HAL, then pkg receipts
	sort.Slice(items, func(i, j int) bool {
		if items[i].BinaryMissing != items[j].BinaryMissing {
			return items[i].BinaryMissing
		}
		if items[i].KeepAlive != items[j].KeepAlive {
			return items[i].KeepAlive
		}
		return strings.ToLower(items[i].Label) < strings.ToLower(items[j].Label)
	})

	return items
}

func parseLaunchPlist(ctx context.Context, path string) (launchPlist, error) {
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(tctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", path).Output()
	if err != nil {
		return launchPlist{}, err
	}
	var lp launchPlist
	if err := json.Unmarshal(out, &lp); err != nil {
		return launchPlist{}, err
	}
	return lp, nil
}

func isTruthyKeepAlive(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case map[string]any:
		return len(x) > 0
	default:
		return false
	}
}

func listLoadedLaunchLabels(ctx context.Context) map[string]bool {
	out := make(map[string]bool)
	tctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(tctx, "/bin/launchctl", "list").Output()
	if err != nil || len(raw) == 0 {
		return nil
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[2] != "Label" {
			out[strings.Join(fields[2:], " ")] = true
		}
	}
	return out
}

func scanOrphanPkgReceipts(ctx context.Context) []PersistenceItem {
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(tctx, "/usr/sbin/pkgutil", "--pkgs").Output()
	if err != nil {
		return nil
	}

	var orphans []PersistenceItem
	checked := 0
	for _, pkgID := range strings.Split(string(raw), "\n") {
		pkgID = strings.TrimSpace(pkgID)
		if pkgID == "" || strings.HasPrefix(pkgID, "com.apple.") || strings.HasPrefix(pkgID, "com.Apple.") {
			continue
		}
		checked++
		if checked > 45 {
			break
		}
		infoCtx, icancel := context.WithTimeout(ctx, 1200*time.Millisecond)
		infoOut, err := exec.CommandContext(infoCtx, "/usr/sbin/pkgutil", "--pkg-info", pkgID).Output()
		icancel()
		if err != nil {
			continue
		}
		var volume, loc string
		for _, ln := range strings.Split(string(infoOut), "\n") {
			if strings.HasPrefix(ln, "volume:") {
				volume = strings.TrimSpace(strings.TrimPrefix(ln, "volume:"))
			} else if strings.HasPrefix(ln, "location:") {
				loc = strings.TrimSpace(strings.TrimPrefix(ln, "location:"))
			}
		}
		if loc == "" || loc == "/" || loc == "usr" || loc == "usr/local" || loc == "Applications" {
			continue
		}
		target := filepath.Join(volume, loc)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			orphans = append(orphans, PersistenceItem{
				Kind:          "pkg_receipt",
				Label:         pkgID,
				Path:          target,
				BinaryMissing: true,
				RequiresSudo:  true,
				RiskNote:      "安装目标路径已不存在，残留 pkgutil 安装收据",
			})
		}
	}
	return orphans
}
