# Aera Desktop (`desktop/`)

100% original macOS desktop frontend, Go/Objective-C native telemetry layer, Deep Audit engine, standalone Cocoa menu bar helper (`AeraMenu.app`), and `launchd` watchdog (`aera-core`) for [Aera](https://github.com/W117C/Aera) (GPL-3.0).

See the repository root [README.md](../README.md) / [README_CN.md](../README_CN.md) and [NOTICE.md](../NOTICE.md) for full documentation, upstream attribution (`tw93/Mole`), and GPL-3.0 compliance details.

## Quick Build

```bash
# Run desktop unit tests
go test -count=1 ./...

# Build self-contained Aera.app + AeraMenu.app + aera-core + DMG
./scripts/package_dmg.sh
```
