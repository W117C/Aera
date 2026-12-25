<div align="center">
  <h1>Aera</h1>
  <p><b>Open-source macOS cleaner, disk lens, deep residual auditor, and zero-sudo live hardware monitor.</b></p>
  <p>English · <a href="README_CN.md">简体中文</a> · <a href="NOTICE.md">Attribution &amp; Code Ownership</a> · <a href="docs/UPSTREAM_MOLE_README.md">Upstream Mole CLI Docs</a></p>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL_v3-blue.svg?style=flat-square" alt="GPL-3.0"></a>
  <img src="https://img.shields.io/badge/platform-macOS_12%2B_(Apple_Silicon)-black.svg?style=flat-square" alt="macOS">
  <img src="https://img.shields.io/badge/menubar_idle-14_MB_%2F_0%25_CPU-5FB89A.svg?style=flat-square" alt="Low RAM">
</div>

> **Open-source community project (GPL-3.0)**: Aera is an independent open-source macOS desktop client built on top of the open-source [tw93/Mole](https://github.com/tw93/Mole) CLI engine. It is **not affiliated with or endorsed by** `tw93` or the proprietary `mole.fit` desktop app. See [NOTICE.md](NOTICE.md) for the exact file-level breakdown between upstream Mole code and original Aera code.

---

## Why Aera?

- **Process-Split Low-RAM Architecture**:
  - **Main Window (`Aera.app`) quits completely on close (`0 MB` left in RAM)**—no hidden WebKit renderer sitting in the background.
  - **Standalone Native Menu Bar Helper (`AeraMenu.app`)**: pure Go + AppKit Cocoa (zero WebView), lazy-built popover that releases all GPU surfaces on close. Measured **`14 MB` physical footprint** and **`0.0%` idle CPU** when collapsed.
  - **Zero-Resident Scheduled Alerts (`launchd`)**: opt-in macOS `launchd` agent wakes `aera-core --watchdog`, sends a native notification if disk free space or memory pressure crosses your threshold, and exits immediately (`0 MB` idle).
- **Unified Safe Cleanup (Layer 1)**: merges system caches, project build artifacts (`purge`), and installers into 8 semantic categories with 3-level expansion (category → app → paths), 0 B hiding, safe defaults, and shared Mole whitelist (`~/.config/mole/whitelist`).
- **Interactive Space Lens**: concurrent APFS-aware Go scanner paired with a resizable file explorer and synchronized color-coded **Treemap** & **Sunburst** charts (copy path, reveal in Finder, move to Trash).
- **AI-Era Deep Audit Workbench (Layer 2)**: 100% read-only & unchecked by default. Groups uninstalled app leftovers across `$HOME` dotfiles, `Application Support`, `LaunchAgents`, and `pkgutil` receipts into 3 confidence tiers (with sibling-app detection and a persistent "Keep / Still Using" list), audits AI tool hooks (`.claude`, `.codex`, `.cursor`, `.gemini`) with POSIX-safe command verification & `.aera-bak` rollback, and inventories global CLIs (`npm`, `pnpm`, `uv`, `~/.local/bin`). Never touches Keychain or `~/Library/CloudStorage`.
- **Apps Suite**: full graphical App Uninstaller (with layered leftovers & Brew Cask detection), Apple Silicon Universal Binary Slimmer, and one-click safe System Maintenance.
- **Zero-`sudo` 1-Second Live Hardware Monitor**:
  - **AppleSMC**: fan RPM & speed % (read-only), CPU / GPU / Storage / Wi-Fi / Battery temperatures, real-time system power & DC-in voltage/current/wattage.
  - **`libIOReport` + `pmgr` DVFS**: real-time P-core & E-core GHz, Apple Silicon GPU utilization %, GPU wattage, and GPU MHz without `sudo powermetrics`.
  - **NVMe S.M.A.R.T. (`NVMeSMARTLib`)**: SSD health %, lifetime written (TBW) & read (TBR), spare %, and temperature.
  - **CoreWLAN + Proxy-Aware Geo**: Wi-Fi 6/5 PHY mode, band, channel width, link rate (Mbps), RSSI/noise (dBm), local IPv4, system SOCKS/HTTP proxy, public IP, location & ISP—with one-click copy.
  - Available both in the **8-domain System Status page** and as **clickable floating detail cards inside `AeraMenu.app`**.

---

## Resident Footprint (Measured on Apple M3, macOS)

| Mode | Activity Monitor Memory (`phys_footprint`) | Idle CPU | WebKit Helpers |
| :--- | :--- | :--- | :--- |
| Main window closed (menu bar off) | **0 MB** | **0.0%** | **0** |
| Standalone `AeraMenu.app` (icon-only idle) | **14 MB** | **0.0%** | **0** |
| `launchd` scheduled watchdog (`aera-core`) | **0 MB** (between checks) | **0.0%** | **0** |

---

## Install

Download `Aera-0.1.0-arm64.dmg` from [GitHub Releases](https://github.com/W117C/Aera/releases) and drag **Aera.app** into `/Applications`.

> **First Launch (Ad-hoc Signed Open-Source Build)**  
> Because open-source builds are not commercially notarized with an Apple Developer certificate, macOS Gatekeeper may warn on first open. Run once after copying to `/Applications`:
> ```bash
> xattr -cr /Applications/Aera.app
> ```

---

## Build from Source

Prerequisites: macOS 12+ (Apple Silicon recommended), Go 1.24+, Node 22+ & `pnpm`, [Wails v2 CLI](https://wails.io/docs/gettingstarted/installation), Xcode Command Line Tools.

```bash
git clone https://github.com/W117C/Aera.git
cd Aera

# Run all Go tests (root core + desktop)
go test ./...
(cd desktop && go test ./...)

# Build self-contained Aera.app (with AeraMenu.app, aera-core & Mole core) and create DMG
./desktop/scripts/package_dmg.sh
```

Output:
- App bundle: `desktop/build/bin/Aera.app`
- Disk image: `desktop/build/dist/Aera-0.1.0-arm64.dmg`

---

## Upstream Attribution & Code Boundaries

| Scope | Paths | Origin |
| :--- | :--- | :--- |
| **Upstream CLI Core (Unmodified)** | `mole`, `bin/`, `lib/`, `install.sh`, `tests/`, `docs/` | Upstream [tw93/Mole](https://github.com/tw93/Mole) (GPL-3.0) |
| **Upstream Go Core (Extracted)** | `pkg/analyzecore/`, `pkg/statuscore/`, `cmd/{analyze,status}/main.go` | Extracted from upstream `cmd/{analyze,status}` for in-process desktop reuse (modified 2026 by W117C) |
| **Original Aera Desktop** | `desktop/` (UI, `internal/hwdetail`, `internal/audit`, `cmd/aera-menubar`, `cmd/aera-core`, bridges & packaging) | 100% original code by W117C (GPL-3.0) |

Full breakdown & legal notices: [NOTICE.md](NOTICE.md) · [LICENSE](LICENSE) · [TRADEMARK.md](TRADEMARK.md).

## Roadmap (Planned, Not Yet Implemented)
- **P5 Power & Thermal Control** (opt-in battery charge limit & active fan control) — currently read-only telemetry only.
