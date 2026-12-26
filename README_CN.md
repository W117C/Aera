<div align="center">
  <h1>Aera</h1>
  <p><b>开源 macOS AI 工具残留审计与安全可逆清理桌面端。</b></p>
  <p>专治高频尝鲜/卸载 AI IDE、Coding Agent、CLI 与 Hooks 后留下的隐蔽残留、注入钩子与后台僵尸代理。</p>
  <p><a href="README.md">English</a> · <b>简体中文</b> · <a href="NOTICE.md">代码归属与协议说明</a> · <a href="docs/UPSTREAM_MOLE_README.md">上游 Mole CLI 文档</a></p>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL_v3-blue.svg?style=flat-square" alt="GPL-3.0"></a>
  <img src="https://img.shields.io/badge/platform-macOS_12%2B_(Apple_Silicon)-black.svg?style=flat-square" alt="macOS">
  <img src="https://img.shields.io/badge/隐私-默认零联网_%2F_零遥测-5FB89A.svg?style=flat-square" alt="Zero Telemetry">
  <img src="https://img.shields.io/badge/顶栏常驻-15_MB_%2F_0%25_CPU-5FB89A.svg?style=flat-square" alt="Low RAM">
</div>

<p align="center">
  <img src="docs/media/aera-demo.gif" alt="Aera 功能演示：总览星轨、AI 工具残留审计、五重护栏清理与后台驻留治理" width="840" />
</p>

> **独立开源社区项目（GPL-3.0）**：Aera 以「AI 工具残留审计」为核心主打，底层复用开源项目 [tw93/Mole](https://github.com/tw93/Mole) CLI 核心，与 `tw93` 或闭源付费桌面端 `mole.fit` **无隶属或背书关系**。文件级代码归属见 [NOTICE.md](NOTICE.md)。

---

## 为什么做 Aera：专治 AI 时代的 macOS 残留

把一个 AI IDE 或 Agent 工具拖进废纸篓，往往只清掉冰山一角，背后经常留下：
- 家目录隐藏点目录（`~/.hermes`、`~/.qoder`、`~/.orca`、`~/.claude`、`~/.cline`、`~/.lmstudio` 等，动辄数 GB）
- 同厂多版本混淆的 `Application Support`（例如已卸载 **TRAE SOLO** 但仍在使用 **Trae CN**，或删掉 **Qoder 国际版** 但要保留 **Qoder CN**）
- 退出后反复复活的 `KeepAlive` LaunchAgent 与空壳僵尸自启配置
- 写入 `~/.claude/settings.json`、`~/.codex/hooks.json`、`~/.cursor`、`~/.gemini` 的失效 Hooks 与被接管的 `statusLine`
- 分散在 `npm`、`pnpm`、`uv`、`~/.local/bin` 的孤儿全局 CLI

Aera 将维护重心聚焦在最具辨识度的 **「AI 工具残留审计」**——让普通用户也能一眼看清哪些能放心清、哪些仍在使用，所有删除默认走废纸篓且可逆。

---

## 核心主打：AI 工具残留审计（`AI 审计`）

<p align="center">
  <img src="docs/media/ai-audit-workbench.png" alt="Aera AI 工具残留审计工作台" width="840" />
</p>

- **只读扫描 + 三层可信度分级**：
  1. **确认无用残留（Tier 1）**：长期未动的空壳目录、目标脚本已不存在的失效 AI Hook、可执行文件已缺失的死 LaunchAgent。
  2. **已卸载软件聚合包（Tier 2）**：按产品维度自动聚合跨位置的点目录 + `Application Support` + `Preferences` + `LaunchAgents` + `pkgutil` 收据；精准识别同厂兄弟版本（如保护 `Trae CN` / `Qoder CN`），并支持持久化 **「我还在用（以后忽略）」** 名单。
  3. **需要确认（Tier 3）**：含可执行程序、活跃 Socket 或被 Hook 引用的目录默认收起不勾选，防止误伤正在使用的 CLI 工具。
- **AI 钩子安全修补**：使用 POSIX 安全解析校验 Hook 命令真实存在性，移除前展示精确 JSON Diff 预览，写入前自动生成 `.aera-bak` 备份支持一键回滚。
- **全链路安全红线**：Go 独立守卫硬编码禁止触碰钥匙串、`~/Library/CloudStorage`、`~/.ssh`、`~/.aws`、`~/.gnupg`、`~/.kube`、`~/Library/Messages`、`~/Library/Mail`、浏览器登录态与 `notion.db`，并做**完整父目录软链接检测与真实路径展开**，杜绝软链接绕过。

---

## 轻量配套工具（基于上游 Mole 与原生 macOS 能力）

除核心「AI 审计」外，Aera 提供 4 项轻量、克制且严守安全边界的日常维护配套：

<table>
  <tr>
    <td width="50%">
      <img src="docs/media/safe-clean.png" alt="五重护栏可逆清理" />
      <p align="center"><b>五重护栏安全清理（<code>清理</code>）</b><br/>默认仅将你勾选的精确路径<b>移入 macOS 废纸篓</b>（随时可右键放回原处），支持<b>模拟试跑</b>；彻底删除模式强制严格 <code>--paths-file</code> 白名单，永不重跑全量黑名单删除；自动跳过正在运行应用的活跃缓存，共享 <code>~/.config/mole/whitelist</code>。</p>
    </td>
    <td width="50%">
      <img src="docs/media/background-governance.png" alt="开机自启与后台驻留治理" />
      <p align="center"><b>后台驻留治理（<code>应用 → 后台驻留</code>）</b><br/>扫描用户级/系统级 LaunchAgents、LaunchDaemons 与系统托管代理，按整棵进程树统计真实内存/CPU，红色标出空壳/缺失程序僵尸自启并支持一键移入废纸篓；用户级支持免密码可逆暂停/恢复（不删 plist）。</p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/media/home-observatory.png" alt="首页星轨总览与轻量顶栏" />
      <p align="center"><b>关窗即退主界面 + 15 MB 原生顶栏助手</b><br/>主窗口关闭即彻底销毁进程（<code>0 MB</code> 常驻）；可选独立纯 Cocoa 零 WebView 菜单栏助手 <code>AeraMenu.app</code>，实测仅占 <b>15 MB</b> 物理内存、待机 <b>0.0% CPU</b>。</p>
    </td>
    <td width="50%">
      <ul>
        <li><b>交互式空间透镜（<code>空间</code>）</b>：APFS 感知并发 Go 扫描 + 联动矩形树图 / 旭日图，支持路径复制、Finder 定位与移入废纸篓。</li>
        <li><b>应用卸载与免密优化（<code>应用</code>）</b>：全链路残留检视 + Brew Cask 识别 + 一键免密安全维护。</li>
        <li><b>零 <code>sudo</code> 实时硬件监控</b>：只读读取 AppleSMC 温度/风扇/功率轨、<code>libIOReport</code> CPU/GPU 频温功耗、NVMe S.M.A.R.T. 健康度/TBW 与 CoreWLAN Wi-Fi 链路。</li>
      </ul>
    </td>
  </tr>
</table>

---

## 隐私与网络策略（默认零联网）

**Aera 默认完全离线运行，不包含任何遥测、统计、崩溃上报或后台静默外连。**

- 启动应用、打开「系统状态」或运行独立顶栏助手 `AeraMenu.app` 时，**不会主动发起任何外部网络请求**。
- **公网 IP / 归属地改为手动点击查询（仅 HTTPS）**：仅当你在「系统状态 → 网络详情」中主动点击 **「查询公网 IP（HTTPS）」** 时，才会通过加密的 `https://ipwho.is/` 发起一次查询（自动兼容系统代理），彻底移除明文 HTTP 兜底。
- 所有扫描、审计与废纸篓操作均在你的本机完成。

---

## 常驻内存实测（Apple M3 / macOS）

| 运行形态 | 活动监视器内存（`phys_footprint`） | 待机 CPU | WebKit 子进程 |
| :--- | :--- | :--- | :--- |
| 关闭主窗口（未开顶栏助手） | **0 MB** | **0.0%** | **0 个** |
| 仅开独立菜单栏助手 `AeraMenu.app`（收起态） | **15 MB** | **0.0%** | **0 个** |
| `launchd` 定时巡检守护（`aera-core`） | **平时 0 MB** | **0.0%** | **0 个** |

---

## 安装与使用

前往 [GitHub Releases](https://github.com/W117C/Aera/releases) 下载 `Aera-0.1.0-arm64.dmg`，将 **Aera.app** 拖入「应用程序」文件夹即可。

> **首次打开说明（开源自签名版本）**  
> 开源版本未购买 Apple 商业公证签名。下载后首次打开若提示「无法验证开发者」，在终端执行一次：
> ```bash
> xattr -cr /Applications/Aera.app
> ```

---

## 从源码构建与测试

构建 Aera 需要 macOS 12 或更新版本（推荐 Apple Silicon）、Go 1.26+、Node 22+、`pnpm`、[Wails v2 CLI](https://wails.io/docs/gettingstarted/installation) 和 Xcode Command Line Tools。
如需兼容 macOS 12，请用 `go.mod` 指定的 Go 1.26 工具链构建命令行辅助程序。

```bash
git clone https://github.com/W117C/Aera.git
cd Aera

# 运行全部 Go 测试（根仓库 analyzecore/statuscore + 桌面端护栏、白名单执行、审计与后台治理）
go test -count=1 ./cmd/... ./pkg/...
(cd desktop && go test -count=1 ./...)

# 可选：运行 Mole Shell 删除与软链接安全 BATS 测试（需先 brew install bats-core coreutils）
MOLE_TEST_NO_AUTH=1 MOLE_TEST_BATS_ONLY=1 ./scripts/test.sh \
  tests/file_ops_mole_delete.bats tests/file_ops_safe_remove_symlink.bats tests/path_validation_fuzz.bats

# 打包自包含 Aera.app（含 AeraMenu.app、aera-core 与 Mole 核心）及压缩 DMG
./desktop/scripts/package_dmg.sh
```

> **本地开发者提示**：若希望自己反复编译覆盖 `/Applications/Aera.app` 时不掉完全磁盘访问权限，可在「钥匙串访问 → 证书助理 → 创建证书」建一个名为 `Aera Local Dev` 的「代码签名」证书，`package_dmg.sh` 会自动识别使用它签名（也可显式传 `AERA_CODESIGN_IDENTITY="..."`）。

---

## 代码归属与上游协议（GPL-3.0）

| 类别 | 对应路径 | 归属说明 |
| :--- | :--- | :--- |
| **上游原封不动** | `mole`、`bin/`、`lib/`、`install.sh`、`tests/`、`docs/`、`LICENSE` | 上游 [tw93/Mole](https://github.com/tw93/Mole)（GPL-3.0） |
| **上游抽取封装** | `pkg/analyzecore/`、`pkg/statuscore/`、`cmd/{analyze,status}/main.go` | 从上游 `cmd/{analyze,status}` 抽取为可复用 Go 库（2026 年由 W117C 调整入口，CLI 行为不变） |
| **100% 原创桌面端** | 整个 `desktop/` 目录（前端 UI、`internal/audit`、`internal/services`、`internal/hwdetail`、`cmd/aera-menubar`、`cmd/aera-core`、桥接与打包脚本） | W117C 原创，依 GPL-3.0 协议开源 |

完整文件级说明与法定声明请参阅 [NOTICE.md](NOTICE.md)、[LICENSE](LICENSE) 与 [TRADEMARK.md](TRADEMARK.md)。
