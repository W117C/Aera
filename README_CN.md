<div align="center">
  <h1>Aera</h1>
  <p><b>开源 macOS 系统清理、交互式空间透镜、AI 时代深度审计与零权限实时硬件监控桌面端。</b></p>
  <p><a href="README.md">English</a> · <b>简体中文</b> · <a href="NOTICE.md">代码归属与协议说明</a> · <a href="docs/UPSTREAM_MOLE_README.md">上游 Mole CLI 文档</a></p>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL_v3-blue.svg?style=flat-square" alt="GPL-3.0"></a>
  <img src="https://img.shields.io/badge/platform-macOS_12%2B_(Apple_Silicon)-black.svg?style=flat-square" alt="macOS">
  <img src="https://img.shields.io/badge/顶栏常驻-14_MB_%2F_0%25_CPU-5FB89A.svg?style=flat-square" alt="Low RAM">
</div>

> **GPL-3.0 开源社区声明**：Aera 是基于开源项目 [tw93/Mole](https://github.com/tw93/Mole) CLI 核心构建的独立开源 macOS 桌面端，与 `tw93` 或官方闭源付费桌面端 `mole.fit` **无隶属或背书关系**。关于哪些代码来自上游、哪些为我们原创，详见 [NOTICE.md](NOTICE.md)。

---

## 核心亮点

### 1. 进程拆分极低常驻架构
- **主窗口「关窗即退」（0 MB 常驻）**：点击关闭按钮直接销毁 Wails 与 WebKit 渲染进程，不偷偷挂在后台吃内存。
- **独立原生零 WebView 菜单栏助手（`AeraMenu.app`）**：纯 Go + Objective-C AppKit 实现，默认纯图标待机零轮询，收起时自动释放面板视图与 GPU 图层；Apple M3 实测活动监视器内存仅 **`14 MB`**，待机 CPU **`0.0%`**。
- **零常驻 `launchd` 定时巡检**：在设置中按需开启，由 macOS 原生 `launchd` 定时唤起 `aera-core --watchdog` 检查磁盘余量与内存压力，异常时推送系统通知并立即退出（平时 **`0 MB`**）。

| 运行形态 | 活动监视器内存（`phys_footprint`） | 待机 CPU | WebKit 子进程 |
| :--- | :--- | :--- | :--- |
| 关闭主窗口（未开顶栏助手） | **0 MB** | **0.0%** | **0 个** |
| 仅开独立菜单栏助手 `AeraMenu.app`（收起态） | **14 MB** | **0.0%** | **0 个** |
| `launchd` 定时巡检守护 | **平时 0 MB** | **0.0%** | **0 个** |

### 2. 零 `sudo` 每秒实时硬件监控（主界面 8 域详情 + 顶栏点击悬浮详情）
- **CPU**：核心温度与历史峰值、Apple Silicon 性能核 / 能效核实时频率（GHz，来自 `libIOReport` + `pmgr` DVFS 表）、分核负载柱与系统平均负载。
- **GPU**：无需 `sudo powermetrics`，直采 Apple Silicon GPU 实时使用率、温度、实时功耗（W）与频率（MHz）。
- **磁盘与 NVMe S.M.A.R.T.**：通过 macOS 原生 `NVMeSMARTLib.plugin` 直读硬盘健康度（%）、累计写入（TBW）、累计读取（TBR）、存储温度、通电时长与废纸篓大小。
- **网络与 Wi-Fi 链路**：通过 `CoreWLAN` 读取 Wi-Fi 6/5 制式、频段、信道带宽、协商速率（Mbps）、信号强度与底噪（dBm）；结合代理感知异步查询公网 IP、出口位置与运营商，支持 IPv4 / 公网 IP / 代理地址一键复制。
- **风扇与多区温控（只读）**：通过 AppleSMC 读取物理风扇 RPM、转速百分比，以及 CPU / GPU / 存储 / Wi-Fi / 电池多区温度。
- **电池与电源输入**：循环计数、满充容量（mAh）与设计容量、电池温度、电池功率，以及 AppleSMC 毫秒级刷新的整机功耗、输入电压（V）、输入电流（A）、输入功率（W）与适配器额定功率。

### 3. 清理、空间透镜、应用维护与 AI 时代深度审计
- **统一安全清理（Layer 1）**：合并系统缓存、开发构建产物（`purge`）与安装包，按 8 大语义分类三层展开，隐藏 `0 B` 项，共享 `~/.config/mole/whitelist`。
- **交互式空间透镜**：Go 并发 APFS 扫描内核 + 可拖拽宽度文件栏 + 实时联动高亮的**矩形树图（Treemap）**与**旭日图（Sunburst）**，支持路径复制、Finder 定位与安全移入废纸篓。
- **AI 时代深度审计工作台（Layer 2 · 审阅制）**：纯 Go 只读扫描、100% 默认不勾选；通过 `ActiveUniverse` + 产品目录自动聚合已卸载软件的跨位置残留（点目录 / `Application Support` / `LaunchAgents` / `pkgutil`）为 3 个可信度层级，支持「我还在用」永久忽略名单；支持 `.claude` / `.codex` / `.cursor` / `.gemini` AI 钩子精确审计与 `.aera-bak` 回滚；严格排除钥匙串与 `~/Library/CloudStorage`。
- **应用维护套件**：完整应用卸载器（含残留分级与 Brew Cask 识别）、Apple Silicon 通用包瘦身、一键安全系统优化。

---

## 安装与使用

前往 [GitHub Releases](https://github.com/W117C/Aera/releases) 下载 `Aera-0.1.0-arm64.dmg`，将 **Aera.app** 拖入「应用程序」文件夹即可。

> **首次打开说明（开源自签名版本）**  
> 开源版本未购买 Apple 商业公证签名。下载后首次打开若提示「无法验证开发者」，在终端执行一次以下命令即可：
> ```bash
> xattr -cr /Applications/Aera.app
> ```

---

## 从源码构建

前置依赖：macOS 12+（推荐 Apple Silicon）、Go 1.24+、Node 22+ / `pnpm`、[Wails v2 CLI](https://wails.io/docs/gettingstarted/installation)、Xcode Command Line Tools。

```bash
git clone https://github.com/W117C/Aera.git
cd Aera

# 运行全部单元测试
go test ./...
(cd desktop && go test ./...)

# 编译并打包自包含 Aera.app（含 AeraMenu.app、aera-core 与 Mole 核心）及 .dmg
./desktop/scripts/package_dmg.sh
```

构建产物位于：
- `desktop/build/bin/Aera.app`
- `desktop/build/dist/Aera-0.1.0-arm64.dmg`

---

## 代码归属与上游协议（GPL-3.0）

| 类别 | 对应路径 | 归属说明 |
| :--- | :--- | :--- |
| **上游原封不动** | `mole`、`bin/`、`lib/`、`install.sh`、`tests/`、`docs/`、`LICENSE` | 上游 [tw93/Mole](https://github.com/tw93/Mole)（GPL-3.0） |
| **上游抽取封装** | `pkg/analyzecore/`、`pkg/statuscore/`、`cmd/{analyze,status}/main.go` | 从上游 `cmd/{analyze,status}` 抽取为可复用 Go 库（2026 年由 W117C 调整入口，CLI 行为不变） |
| **100% 原创桌面端** | 整个 `desktop/` 目录（前端 UI、`internal/hwdetail`、`internal/audit`、`cmd/aera-menubar`、`cmd/aera-core`、桥接与打包脚本） | W117C 原创，依 GPL-3.0 协议开源 |

完整文件级说明与法定声明请参阅 [NOTICE.md](NOTICE.md)、[LICENSE](LICENSE) 与 [TRADEMARK.md](TRADEMARK.md)。

## 后续规划
- **P5 电源与温控调节**（按需限充 / 主动控风）：已列入计划，当前版本仅做只读传感器采集。
