package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/aera-app/aera/desktop/internal/runner"
)

type OptimizeTask struct {
	Action          string `json:"action"`
	Name            string `json:"name"`
	NameZH          string `json:"name_zh"`
	WhitelistName   string `json:"whitelist_name"`
	Description     string `json:"description"`
	DescZH          string `json:"desc_zh"`
	Recommendation  string `json:"recommendation"` // "recommended" | "optional" | "caution"
	AdviceZH        string `json:"advice_zh"`
	AdviceEN        string `json:"advice_en"`
	RequiresSudo    bool   `json:"requires_sudo"`
	Whitelisted     bool   `json:"whitelisted"`
	DefaultSelected bool   `json:"default_selected"`
}

type OptimizeTaskResult struct {
	Action  string `json:"action"`
	Name    string `json:"name"`
	NameZH  string `json:"name_zh"`
	Outcome string `json:"outcome"` // applied | unchanged | skipped | unavailable | attention | failed
	Detail  string `json:"detail"`
}

type OptimizeScanResult struct {
	Tasks      []OptimizeTask `json:"tasks"`
	DurationMs int64          `json:"duration_ms"`
}

type OptimizeExecuteResult struct {
	Results    []OptimizeTaskResult `json:"results"`
	Applied    int                  `json:"applied"`
	Unchanged  int                  `json:"unchanged"`
	Skipped    int                  `json:"skipped"`
	Attention  int                  `json:"attention"`
	Failed     int                  `json:"failed"`
	DurationMs int64                `json:"duration_ms"`
}

type optMeta struct {
	nameZH   string
	descZH   string
	rec      string // "recommended" | "optional" | "caution"
	adviceZH string
	adviceEN string
}

var optimizeTaskMeta = map[string]optMeta{
	"cache_refresh": {
		nameZH:   "刷新访达缩略图与图标缓存",
		descZH:   "重建 QuickLook 预览缩略图与图标缓存，自动重建不丢数据",
		rec:      "recommended",
		adviceZH: "建议清理 · 免密安全",
		adviceEN: "Recommended · Safe & passwordless",
	},
	"saved_state_cleanup": {
		nameZH:   "清理 30 天前旧应用窗口状态",
		descZH:   "仅移除长期未用的窗口位置恢复缓存，不影响文档与设置",
		rec:      "recommended",
		adviceZH: "建议清理 · 免密安全",
		adviceEN: "Recommended · Safe & passwordless",
	},
	"fix_broken_configs": {
		nameZH:   "修复损坏的偏好设置文件",
		descZH:   "仅清理无法解析的损坏 .plist，保留所有正常配置",
		rec:      "recommended",
		adviceZH: "建议优化 · 免密安全",
		adviceEN: "Recommended · Safe & passwordless",
	},
	"prevent_network_dsstore": {
		nameZH:   "禁止网络与外接盘写 .DS_Store",
		descZH:   "阻止访达在 SMB/NFS 共享盘与 U 盘生成冗余隐藏文件",
		rec:      "recommended",
		adviceZH: "建议开启 · 免密安全",
		adviceEN: "Recommended · Safe & passwordless",
	},
	"legacy_overrides_audit": {
		nameZH:   "清理旧版调节工具遗留覆盖",
		descZH:   "移除遗留的 App Nap 与镜像校验禁用项，恢复系统默认安全策略",
		rec:      "recommended",
		adviceZH: "建议优化 · 免密安全",
		adviceEN: "Recommended · Safe & passwordless",
	},
	"spotlight_orphan_rules_cleanup": {
		nameZH:   "清理已卸载应用的聚焦规则",
		descZH:   "移除指向已删除软件的失效 Spotlight 搜索规则",
		rec:      "recommended",
		adviceZH: "建议清理 · 免密安全",
		adviceEN: "Recommended · Safe & passwordless",
	},
	"shared_file_list_repair": {
		nameZH:   "修复访达常用收藏与最近文稿",
		descZH:   "仅在侧边栏收藏列表损坏时修复，正常配置原样保留",
		rec:      "recommended",
		adviceZH: "建议优化 · 免密安全",
		adviceEN: "Recommended · Safe & passwordless",
	},
	"login_items_audit": {
		nameZH:   "登录项健康巡检",
		descZH:   "只读检测指向缺失程序的无效开机登录项，不修改任何数据",
		rec:      "recommended",
		adviceZH: "建议巡检 · 只读免密",
		adviceEN: "Recommended · Read-only",
	},
	"launch_agents_cleanup": {
		nameZH:   "失效自启项巡检",
		descZH:   "只读排查指向已不存在程序的 LaunchAgent 残留",
		rec:      "recommended",
		adviceZH: "建议巡检 · 只读免密",
		adviceEN: "Recommended · Read-only",
	},
	"sqlite_vacuum": {
		nameZH:   "压缩系统 SQLite 数据库",
		descZH:   "整理邮件、Safari 与信息数据库碎片（运行中的软件会自动跳过）",
		rec:      "optional",
		adviceZH: "按需决定 · 需先关闭对应应用",
		adviceEN: "Optional · Quit Mail/Safari first",
	},
	"notification_cleanup": {
		nameZH:   "清理历史系统通知缓存",
		descZH:   "清空已送达的旧通知历史记录，不影响应用内数据",
		rec:      "optional",
		adviceZH: "按需决定 · 会清空历史通知",
		adviceEN: "Optional · Clears old notifications",
	},
	"coreduet_cleanup": {
		nameZH:   "清理陈旧使用习惯统计",
		descZH:   "清理过期 CoreDuet 行为预测缓存，之后会重新学习",
		rec:      "optional",
		adviceZH: "按需决定 · 重置习惯建议",
		adviceEN: "Optional · Resets usage predictions",
	},
	"network_optimization": {
		nameZH:   "刷新 DNS 域名解析缓存",
		descZH:   "清空系统 DNS 缓存（活动 VPN 时自动跳过）",
		rec:      "optional",
		adviceZH: "按需排查 · 需管理员",
		adviceEN: "Optional · Troubleshooting (Admin)",
	},
	"spotlight_index_optimize": {
		nameZH:   "聚焦搜索索引检测与重建",
		descZH:   "仅在 Spotlight 搜索明显变慢或失灵时重建索引",
		rec:      "optional",
		adviceZH: "按需排查 · 需管理员",
		adviceEN: "Optional · Only if search is slow",
	},
	"periodic_maintenance": {
		nameZH:   "补跑系统周期维护脚本",
		descZH:   "运行逾期未执行的 macOS 日/周/月常规系统脚本",
		rec:      "optional",
		adviceZH: "按需维护 · 需管理员",
		adviceEN: "Optional · Periodic system scripts",
	},
	"disk_verify": {
		nameZH:   "APFS 主卷宗结构校验",
		descZH:   "只读检查系统主磁盘文件系统健康度",
		rec:      "optional",
		adviceZH: "按需体检 · 需管理员",
		adviceEN: "Optional · Read-only disk verify",
	},
	"quarantine_cleanup": {
		nameZH:   "清空下载来源追踪记录",
		descZH:   "清空 macOS Gatekeeper 下载历史数据库",
		rec:      "caution",
		adviceZH: "不建议常规清理 · 会丢失下载来源记录",
		adviceEN: "Not recommended routinely · Clears download history",
	},
	"network_stack_optimize": {
		nameZH:   "重置路由表与 ARP 缓存",
		descZH:   "清空底层网络路由缓存，可能导致短暂断网重连",
		rec:      "caution",
		adviceZH: "不建议常规清理 · 仅网络故障时使用",
		adviceEN: "Not recommended routinely · Troubleshooting only",
	},
	"disk_permissions_repair": {
		nameZH:   "修复用户主目录权限",
		descZH:   "修复主目录与偏好设置读写权限异常",
		rec:      "caution",
		adviceZH: "不建议常规清理 · 仅权限报错时使用",
		adviceEN: "Not recommended routinely · Only on permission errors",
	},
}

type OptimizeService struct {
	hub    *Hub
	runner *runner.Runner
}

func NewOptimizeService(hub *Hub, r *runner.Runner) *OptimizeService {
	return &OptimizeService{hub: hub, runner: r}
}

func (s *OptimizeService) ListTasks(parent context.Context) (OptimizeScanResult, error) {
	ctx, done := s.hub.StartTask(parent, "optimize")
	defer done()

	start := time.Now()
	res := OptimizeScanResult{
		Tasks: make([]OptimizeTask, 0, 20),
	}

	err := s.runner.Run(ctx, runner.RunOptions{
		TaskID:  "optimize-scan",
		Module:  "optimize",
		Script:  "optimize_bridge.sh",
		Args:    []string{"scan"},
		Timeout: 30 * time.Second,
		OnLog:   s.hub.AppendLog,
		OnEvent: func(ev runner.BridgeEvent) {
			if ev.Type == "task" {
				var t OptimizeTask
				if json.Unmarshal(ev.Data, &t) == nil && t.Action != "" {
					if m, ok := optimizeTaskMeta[t.Action]; ok {
						t.NameZH = m.nameZH
						t.DescZH = m.descZH
						t.Recommendation = m.rec
						t.AdviceZH = m.adviceZH
						t.AdviceEN = m.adviceEN
					} else {
						t.NameZH = t.Name
						t.DescZH = t.Description
						t.Recommendation = "optional"
						t.AdviceZH = "按需决定"
						t.AdviceEN = "Optional"
					}
					// Strictly auto-select ONLY safe, passwordless, non-destructive recommended tasks.
					t.DefaultSelected = !t.Whitelisted && !t.RequiresSudo && t.Recommendation == "recommended"
					res.Tasks = append(res.Tasks, t)
				}
			}
		},
	})
	if err != nil {
		return OptimizeScanResult{}, err
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

func (s *OptimizeService) Execute(parent context.Context, actions []string, includeSudo bool, dryRun bool) (OptimizeExecuteResult, error) {
	ctx, done := s.hub.StartTask(parent, "optimize")
	defer done()

	start := time.Now()
	if len(actions) == 0 {
		return OptimizeExecuteResult{}, nil
	}

	args := []string{"execute"}
	if includeSudo && !dryRun {
		ok, err := macos.EnsureSudoSession(ctx, "Aera 需要管理员权限以执行所选系统级维护任务（本次会话仅需授权一次）。")
		if err == nil && ok {
			args = append(args, "--allow-sudo")
		} else {
			s.hub.Log("optimize", "warn", "未授予管理员权限，系统级优化项将自动跳过")
		}
	}

	actionsFile, err := writeTempLines("aera-opt-actions-*.txt", actions)
	if err != nil {
		return OptimizeExecuteResult{}, err
	}
	defer func() { _ = os.Remove(actionsFile) }()
	args = append(args, "--actions-file", actionsFile)

	var env []string
	if dryRun {
		env = append(env, "MOLE_DRY_RUN=1")
	}

	res := OptimizeExecuteResult{
		Results: make([]OptimizeTaskResult, 0, len(actions)),
	}

	err = s.runner.Run(ctx, runner.RunOptions{
		TaskID:  "optimize-exec",
		Module:  "optimize",
		Script:  "optimize_bridge.sh",
		Args:    args,
		Env:     env,
		Timeout: 6 * time.Minute,
		OnLog:   s.hub.AppendLog,
		OnEvent: func(ev runner.BridgeEvent) {
			switch ev.Type {
			case "progress":
				var p struct {
					Action string `json:"action"`
					Name   string `json:"name"`
				}
				if json.Unmarshal(ev.Data, &p) == nil {
					if m, ok := optimizeTaskMeta[p.Action]; ok {
						p.Name = m.nameZH
					}
					s.hub.Emit("aera:optimize:progress", p)
				}
			case "result":
				var r OptimizeTaskResult
				if json.Unmarshal(ev.Data, &r) == nil {
					if m, ok := optimizeTaskMeta[r.Action]; ok {
						r.NameZH = m.nameZH
					} else {
						r.NameZH = r.Name
					}
					res.Results = append(res.Results, r)
				}
			case "summary":
				var sum struct {
					Applied   int `json:"applied"`
					Unchanged int `json:"unchanged"`
					Skipped   int `json:"skipped"`
					Attention int `json:"attention"`
					Failed    int `json:"failed"`
				}
				if json.Unmarshal(ev.Data, &sum) == nil {
					res.Applied = sum.Applied
					res.Unchanged = sum.Unchanged
					res.Skipped = sum.Skipped
					res.Attention = sum.Attention
					res.Failed = sum.Failed
				}
			}
		},
	})
	if err != nil {
		return OptimizeExecuteResult{}, err
	}
	res.DurationMs = time.Since(start).Milliseconds()
	s.hub.Log("optimize", "success", fmt.Sprintf("系统优化完成：应用 %d 项，无变化 %d 项，跳过 %d 项", res.Applied, res.Unchanged, res.Skipped))
	return res, nil
}
