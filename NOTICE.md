# Attribution, Code Ownership & GPL-3.0 Notice

**Aera** (`https://github.com/W117C/Aera`) is a free, open-source macOS desktop application derived from and built on top of the open-source CLI project **Mole** (`https://github.com/tw93/Mole`).

In accordance with **GNU General Public License v3.0 (GPL-3.0)** (Sections 4, 5, and 6) and upstream [TRADEMARK.md](TRADEMARK.md):

- **License**: This entire repository—including upstream Mole core components and all Aera desktop code—is licensed under **GNU GPL-3.0**. See [LICENSE](LICENSE) for the full text.
- **No Warranty**: This software is distributed in the hope that it will be useful, **WITHOUT ANY WARRANTY**; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
- **Modification Date & Notice (GPL-3.0 §5a)**: Modified and extended in **2026** by **W117C** (`https://github.com/W117C`).
- **Trademark & Non-Affiliation**: "Mole" and the Mole logo are trademarks of the Mole project (`tw93/Mole`, `https://mole.fit`). **Aera** (`io.aera.desktop` / `io.aera.menubar`) uses an independent name, icon, and visual identity, and is an independent community project **not affiliated with, sponsored by, or endorsed by** `tw93` or `mole.fit`.

---

## Code Ownership Breakdown

### 1. Upstream Code — Unmodified (`tw93/Mole`, GPL-3.0)

Retained intact from upstream `tw93/Mole` (base commit `d9e6407`):

- `mole`, `bin/`, `lib/` — Core macOS cleanup, uninstallation, optimization, purge, installer, and slim shell engine
- `install.sh`, `Makefile`, `tests/`, `docs/`, `LICENSE`, `TRADEMARK.md`, `go.mod`, `go.sum`

### 2. Upstream Code — Refactored for Library Reuse (`tw93/Mole` + 2026 modifications by `W117C`)

Minimal structural extraction so the desktop application can invoke Go scanners directly in-process while preserving 100% original CLI behavior:

- `cmd/analyze/*` → moved to `pkg/analyzecore/*`
  - Added `pkg/analyzecore/api.go` exposing Go functions for concurrent APFS-aware scanning & Trash operations
  - Replaced `cmd/analyze/main.go` with a 9-line wrapper delegating to `analyzecore.RunCLI()`
- `cmd/status/*` → moved to `pkg/statuscore/*`
  - Added `pkg/statuscore/api.go` exposing Go stream/snapshot helpers
  - Replaced `cmd/status/main.go` with a 7-line wrapper delegating to `statuscore.RunCLI()`

### 3. Original Aera Code (`Copyright © 2026 W117C`, GPL-3.0)

Written from scratch for the Aera desktop experience (under `desktop/`):

| Path | Description |
| :--- | :--- |
| `desktop/main.go`, `desktop/app.go` | Wails v2 host with true quit-on-close (`0 MB` when closed) and Go service bindings |
| `desktop/frontend/` | React 19 + TypeScript + Tailwind CSS v4 UI: native frosted glass shell, seasonal weather canvas, 3D celestial astrolabe, unified 8-category cleanup page, interactive Disk Lens (resizable file list + Treemap & Sunburst), 3-tier Deep Audit workbench, Apps suite, 8-domain live hardware monitor, log drawer, history, and settings |
| `desktop/internal/hwdetail/` | Zero-`sudo` native Objective-C/C/Go hardware telemetry: AppleSMC (fans, multi-zone temperatures, live 1s power/voltage/current rails), `libIOReport` + `pmgr` DVFS (P/E-core GHz, GPU utilization/wattage/MHz), `NVMeSMARTLib` (SSD health %, TBW/TBR, temp), `CoreWLAN` (Wi-Fi PHY/band/RSSI/Mbps), and proxy-aware async public IP/geo/ISP lookup |
| `desktop/internal/audit/` | Read-only Deep Audit engine: `ActiveUniverse` active-app matcher, known product catalog, multi-footprint `AppLeftoverBundle` grouping, POSIX-aware AI hook parser (`.claude`, `.codex`, `.cursor`, `.gemini`) with backup rollback, global CLI inventory (`npm`, `pnpm`, `uv`, `~/.local/bin`), and persistent `audit_keep.json` ignore list |
| `desktop/cmd/aera-menubar/` | Standalone WebView-free Go + AppKit Cocoa menu bar helper (`AeraMenu.app`, `LSUIElement`, ~14 MB `phys_footprint` / `0.0%` idle CPU, lazy-built 2×3 popover with clickable card detail overlays and clipboard copy) |
| `desktop/cmd/aera-core/` | Lightweight headless CLI engine powering macOS native `launchd` zero-resident scheduled threshold alerts (`0 MB` idle) |
| `desktop/internal/{macos,prefs,runner,services}/` | Native macOS window vibrancy, Full Disk Access checks, `launchd` & helper lifecycle management, warm status streaming, privilege bridge, and preference persistence |
| `desktop/bridge/`, `desktop/scripts/` | Safe non-interactive Mole bridge scripts and self-contained `.app` / `.dmg` packaging & ad-hoc signing pipeline |
