<div align="center">
  <h1>Aera</h1>
  <p><b>Open-source macOS AI-tool residual auditor &amp; safe reversible cleaner.</b></p>
  <p>Built for developers who install, test, and uninstall AI IDEs, coding agents, CLIs, and hooks every week.</p>
  <p><b>English</b> · <a href="README_CN.md">简体中文</a> · <a href="NOTICE.md">Attribution &amp; Code Ownership</a> · <a href="docs/UPSTREAM_MOLE_README.md">Upstream Mole CLI Docs</a></p>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL_v3-blue.svg?style=flat-square" alt="GPL-3.0"></a>
  <img src="https://img.shields.io/badge/platform-macOS_12%2B_(Apple_Silicon)-black.svg?style=flat-square" alt="macOS">
  <img src="https://img.shields.io/badge/privacy-zero_telemetry_%2F_offline_by_default-5FB89A.svg?style=flat-square" alt="Zero Telemetry">
  <img src="https://img.shields.io/badge/menubar_idle-15_MB_%2F_0%25_CPU-5FB89A.svg?style=flat-square" alt="Low RAM">
</div>

<p align="center">
  <img src="docs/media/aera-demo.gif" alt="Aera Walkthrough: Home Observatory, AI Residual Audit, 5-Gate Safe Clean, and Background Governance" width="840" />
</p>

> **Independent Open-Source Project (GPL-3.0)**: Aera builds an original AI-era residual auditor and macOS desktop client on top of the open-source [tw93/Mole](https://github.com/tw93/Mole) CLI engine. It is **not affiliated with or endorsed by** `tw93` or the proprietary `mole.fit` desktop app. See [NOTICE.md](NOTICE.md) for the exact file-level attribution breakdown.

---

## Why Aera Exists: The AI-Era Residual Problem

Dragging an AI IDE or CLI tool to the Trash on macOS almost never finishes the job. It routinely leaves behind:
- Hidden `$HOME` dot-directories (`~/.hermes`, `~/.qoder`, `~/.orca`, `~/.claude`, `~/.cline`, `~/.lmstudio`, ...)
- Multi-gigabyte `~/Library/Application Support` folders and sibling-edition confusion (e.g., removing **TRAE SOLO** without touching **Trae CN**, or removing **Qoder Global** without touching **Qoder CN**)
- Auto-respawning `KeepAlive` LaunchAgents & empty zombie plists
- Injected hooks & hijacked `statusLine` entries inside `~/.claude/settings.json`, `~/.codex/hooks.json`, `~/.cursor`, and `~/.gemini`
- Orphaned global CLIs across `npm`, `pnpm`, `uv`, and `~/.local/bin`

Aera focuses first and foremost on **AI Tool Residual Auditing**—making deep cleanup understandable, reviewable, and reversible without blindly nuking active tools.

---

## Flagship Feature: AI Tool Residual Audit (`AI 审计`)

<p align="center">
  <img src="docs/media/ai-audit-workbench.png" alt="Aera AI Residual Audit Workbench" width="840" />
</p>

- **Read-Only First & 3-Tier Confidence Grouping**:
  1. **Confirmed Junk (Tier 1)**: 0-file aged empty shells, broken dead hooks whose target script no longer exists, and dead LaunchAgents with missing binaries.
  2. **Uninstalled App Bundles (Tier 2)**: Cross-location aggregator grouping `$HOME` dotdirs + `Application Support` + `Preferences` + `LaunchAgents` + `pkgutil` receipts into one per-app card, with **sibling-edition protection** (never confuses `TRAE SOLO` with installed `Trae CN`) and a persistent **"Still Using (Ignore)"** memory list.
  3. **Needs Review (Tier 3)**: Active-looking tools with executables, live sockets, or hook references—kept collapsed and unchecked by default.
- **Safe AI Hook Patching**: Verifies hook command targets with a POSIX-safe shell parser before flagging them dead, previews exact JSON diffs before editing, and automatically writes `.aera-bak` backups for one-click rollback.
- **Strict Redlines**: Hardcoded never-touch rules protect Keychains, `~/Library/CloudStorage`, `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.kube`, `~/Library/Messages`, `~/Library/Mail`, browser cookies/logins, and `notion.db`—including full parent-directory symlink resolution so symlinked paths cannot bypass the guard.

---

## Companion Utilities (Powered by Upstream Mole + Native macOS)

To keep maintenance sustainable while still covering everyday developer housekeeping, Aera pairs its flagship AI Auditor with lightweight, strictly guarded companion views:

<table>
  <tr>
    <td width="50%">
      <img src="docs/media/safe-clean.png" alt="5-Gate Reversible Safe Cleanup" />
      <p align="center"><b>5-Gate Reversible Safe Clean (<code>清理</code>)</b><br/>Default Finder Trash mode (100% reversible via Put Back), exact <code>--paths-file</code> allowlists (zero broad blacklist deletes), Dry-Run simulation, running-app cache auto-skip, and shared <code>~/.config/mole/whitelist</code>.</p>
    </td>
    <td width="50%">
      <img src="docs/media/background-governance.png" alt="Background Residents & Login Items Governance" />
      <p align="center"><b>Background Residents Governance (<code>应用 → 后台驻留</code>)</b><br/>Lists third-party LaunchAgents, LaunchDaemons &amp; BTM helpers with live process-tree RAM/CPU, flags dead zombie plists for 1-click Trash, and provides zero-sudo reversible pause/resume via <code>launchctl</code>.</p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/media/home-observatory.png" alt="Home Celestial Observatory" />
      <p align="center"><b>Quit-on-Close Home &amp; 15 MB Native Menu Bar</b><br/>Main window quits completely on close (<code>0 MB</code> RAM). Optional standalone WebView-free Cocoa <code>AeraMenu.app</code> stays at <b>15 MB</b> physical memory / <b>0.0%</b> idle CPU.</p>
    </td>
    <td width="50%">
      <ul>
        <li><b>Interactive Space Lens (<code>空间</code>)</b>: Concurrent APFS-aware Go scanner with synchronized Treemap &amp; Sunburst charts and Finder Trash actions.</li>
        <li><b>App Uninstaller &amp; Safe Optimize (<code>应用</code>)</b>: Full-chain uninstall inspection + zero-password safe macOS maintenance.</li>
        <li><b>Zero-<code>sudo</code> 1s Hardware Monitor</b>: Read-only AppleSMC temps/fans/power rails, <code>libIOReport</code> CPU/GPU GHz &amp; wattage, NVMe S.M.A.R.T. TBW/health, and CoreWLAN Wi-Fi metrics.</li>
      </ul>
    </td>
  </tr>
</table>

---

## Privacy & Network Policy

**Aera is offline by default and collects zero telemetry.**

- **No analytics, no crash reporting, no auto-update pings, and zero unsolicited outbound connections** on startup, in the Hardware Monitor, or in the standalone `AeraMenu.app` helper.
- **Opt-In Public IP Lookup (HTTPS Only)**: In `System Status → Network`, clicking **"Query Public IP (HTTPS)"** sends a single user-initiated HTTPS request to `https://ipwho.is/` (respecting your macOS system proxy if configured) solely to display your exit IP, region, and ISP. Plaintext HTTP endpoints are never used.
- **Local-Only Safety**: All scanning, auditing, and Trash operations run strictly on your local Mac.

---

## Resident Footprint (Measured on Apple M3, macOS)

| Mode | Activity Monitor Memory (`phys_footprint`) | Idle CPU | WebKit Helpers |
| :--- | :--- | :--- | :--- |
| Main window closed (menu bar off) | **0 MB** | **0.0%** | **0** |
| Standalone `AeraMenu.app` (icon-only idle) | **15 MB** | **0.0%** | **0** |
| `launchd` scheduled watchdog (`aera-core`) | **0 MB** (between checks) | **0.0%** | **0** |

---

## Install

Download `Aera-0.1.0-arm64.dmg` from [GitHub Releases](https://github.com/W117C/Aera/releases) and drag **Aera.app** into `/Applications`.

> **First Launch (Ad-hoc Signed Open-Source Build)**  
> Because open-source builds are not notarized with a commercial Apple Developer ID, run once after copying to `/Applications`:
> ```bash
> xattr -cr /Applications/Aera.app
> ```

---

## Build from Source & Tests

Building Aera requires macOS 12 or newer (Apple Silicon recommended), Go 1.26+, Node 22+, `pnpm`, the [Wails v2 CLI](https://wails.io/docs/gettingstarted/installation) and Xcode Command Line Tools.
For macOS 12 compatibility, build the CLI helpers with the Go 1.26 toolchain specified in `go.mod`.

```bash
git clone https://github.com/W117C/Aera.git
cd Aera

# Run all Go tests (root analyzecore/statuscore + desktop safety guard, exact-path cleanup, audit & startup)
go test -count=1 ./cmd/... ./pkg/...
(cd desktop && go test -count=1 ./...)

# Optional: run Mole Shell deletion & symlink safety BATS suites (requires `brew install bats-core coreutils`)
MOLE_TEST_NO_AUTH=1 MOLE_TEST_BATS_ONLY=1 ./scripts/test.sh \
  tests/file_ops_mole_delete.bats tests/file_ops_safe_remove_symlink.bats tests/path_validation_fuzz.bats

# Build self-contained Aera.app (with AeraMenu.app, aera-core & Mole core) and package DMG
./desktop/scripts/package_dmg.sh
```

> **Developer Tip**: If you rebuild locally often and want macOS Full Disk Access to persist across rebuilds, create a self-signed Code Signing certificate named `Aera Local Dev` in Keychain Access. `package_dmg.sh` automatically detects and signs with it (or set `AERA_CODESIGN_IDENTITY="..."`).

---

## Upstream Attribution & License (GPL-3.0)

| Scope | Paths | Origin |
| :--- | :--- | :--- |
| **Upstream CLI Core (Unmodified)** | `mole`, `bin/`, `lib/`, `install.sh`, `tests/`, `docs/` | Upstream [tw93/Mole](https://github.com/tw93/Mole) (GPL-3.0) |
| **Upstream Go Core (Extracted)** | `pkg/analyzecore/`, `pkg/statuscore/`, `cmd/{analyze,status}/main.go` | Extracted from upstream `cmd/{analyze,status}` for in-process desktop reuse (modified 2026 by W117C) |
| **Original Aera Desktop** | `desktop/` (UI, `internal/audit`, `internal/services`, `internal/hwdetail`, `cmd/aera-menubar`, `cmd/aera-core`, bridges & packaging) | 100% original code by W117C (GPL-3.0) |

Full attribution & legal notices: [NOTICE.md](NOTICE.md) · [LICENSE](LICENSE) · [TRADEMARK.md](TRADEMARK.md).
