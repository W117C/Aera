package audit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScanOrphansDetectsEmptyOrphanSiblingAndProtectsSSH(t *testing.T) {
	home := t.TempDir()
	appsDir := filepath.Join(home, "Applications")
	asDir := filepath.Join(home, "Library", "Application Support")
	if err := os.MkdirAll(filepath.Join(appsDir, "Qoder CN.app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(appsDir, "Cursor.app"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Protected .ssh must NEVER appear
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(home, ".ssh", "id_ed25519"), []byte("secret"), 0o600)

	// True orphan dotdir (~/.hermes with 10 KB data)
	if err := os.MkdirAll(filepath.Join(home, ".hermes"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(home, ".hermes", "state.db"), make([]byte, 10240), 0o644)

	// Sibling variant (~/.qodersec while Qoder CN.app is installed)
	if err := os.MkdirAll(filepath.Join(home, ".qodersec"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(home, ".qodersec", "token.dat"), make([]byte, 8192), 0o644)

	// Empty shell in Application Support (strictly 0 files)
	if err := os.MkdirAll(filepath.Join(asDir, "GhostEmptyApp"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Small active 1-file config dir must NOT be misclassified as empty!
	if err := os.MkdirAll(filepath.Join(home, ".smalltool"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(home, ".smalltool", "auth.toml"), []byte("k=v"), 0o644)

	// Built-in macOS DiskImages & Apple daemon folders must be protected
	for _, sysDir := range []string{"DiskImages", "familycircled", "icdd", "DifferentialPrivacy", "SESStorage"} {
		if err := os.MkdirAll(filepath.Join(asDir, sysDir), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Non-empty 45-day-old unmatched folder must NEVER be auto-marked safe_to_clean (needs human confirmation)
	oldUnmatched := filepath.Join(home, ".oldnonempty")
	if err := os.MkdirAll(oldUnmatched, 0o755); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(oldUnmatched, "blob.dat")
	_ = os.WriteFile(oldFile, make([]byte, 2*1024*1024), 0o644)
	oldTime := time.Now().Add(-45 * 24 * time.Hour)
	_ = os.Chtimes(oldFile, oldTime, oldTime)
	_ = os.Chtimes(oldUnmatched, oldTime, oldTime)

	// Strictly 0-file empty folder aged 10 days IS safe_to_clean
	_ = os.Chtimes(filepath.Join(asDir, "GhostEmptyApp"), oldTime, oldTime)

	// Directory referenced by an active hook must be classified active, never orphaned
	refDir := filepath.Join(home, ".codegraph")
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		t.Fatal(err)
	}
	refScript := filepath.Join(refDir, "start.py")
	_ = os.WriteFile(refScript, []byte("# ok\n"), 0o644)

	// Active app dir (Cursor)
	if err := os.MkdirAll(filepath.Join(asDir, "Cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(asDir, "Cursor", "prefs.json"), make([]byte, 8192), 0o644)

	cands := ScanOrphansWithRefs(home, []string{appsDir}, []string{refScript})
	byName := make(map[string]OrphanCandidate)
	for _, c := range cands {
		byName[c.Name] = c
	}

	if _, leaked := byName[".ssh"]; leaked {
		t.Fatalf(".ssh must be hard-protected and never returned")
	}
	for _, sysDir := range []string{"DiskImages", "familycircled", "icdd", "DifferentialPrivacy", "SESStorage"} {
		if _, leaked := byName[sysDir]; leaked {
			t.Fatalf("macOS system dir %s must be protected and never returned", sysDir)
		}
	}
	if got := byName[".hermes"].Status; got != "orphaned" {
		t.Errorf(".hermes status = %q, want orphaned", got)
	}
	if got := byName["GhostEmptyApp"]; got.Status != "empty" || !got.SafeToClean {
		t.Errorf("aged 0-file GhostEmptyApp should be empty & safe_to_clean: %+v", got)
	}
	if got := byName[".oldnonempty"]; got.Status != "orphaned" || got.SafeToClean {
		t.Errorf("non-empty .oldnonempty must NEVER auto-mark safe_to_clean: %+v", got)
	}
	if got := byName[".codegraph"]; got.Status != "active" || got.SafeToClean {
		t.Errorf("hook-referenced .codegraph must be active: %+v", got)
	}
	if got := byName[".smalltool"].Status; got == "empty" || byName[".smalltool"].SafeToClean {
		t.Errorf(".smalltool with auth.toml must NOT be empty or safe_to_clean: %+v", byName[".smalltool"])
	}
	if got := byName["Cursor"].Status; got != "active" {
		t.Errorf("Cursor status = %q, want active", got)
	}
	if _, exists := byName[".qodersec"]; !exists {
		t.Errorf("expected .qodersec candidate to be surfaced")
	}
}

func TestAIHooksScanPreviewApplyBackupAndRollback(t *testing.T) {
	home := t.TempDir()
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(claudeDir, "settings.json")
	original := `{
  "statusLine": {
    "command": "/nonexistent/orca/statusline.sh"
  },
  "hooks": {
    "PreToolUse": [
      {
        "hooks": [
          { "type": "command", "command": "/nonexistent/orca/hook.sh" },
          { "type": "command", "command": "/bin/echo ok" }
        ]
      }
    ]
  }
}
`
	if err := os.WriteFile(settingsPath, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	hooks := ScanAIHooks(home)
	dead := make([]HookEntry, 0)
	for _, h := range hooks {
		if h.Status == "dead" {
			dead = append(dead, h)
		}
	}
	if len(dead) != 2 {
		t.Fatalf("expected 2 dead hooks (statusLine + orca hook), got %d (%+v)", len(dead), hooks)
	}

	previews, err := PreviewHookCleanup(dead)
	if err != nil || len(previews) != 1 || previews[0].Removed != 2 {
		t.Fatalf("unexpected preview: %+v err=%v", previews, err)
	}
	if strings.Contains(previews[0].After, "statusLine") || strings.Contains(previews[0].After, "orca/hook.sh") {
		t.Errorf("dead entries still present in preview after:\n%s", previews[0].After)
	}
	if !strings.Contains(previews[0].After, "/bin/echo ok") {
		t.Errorf("healthy /bin/echo hook should be preserved:\n%s", previews[0].After)
	}

	applied, err := ApplyHookCleanup(dead)
	if err != nil || applied.RemovedCount != 2 {
		t.Fatalf("ApplyHookCleanup failed: %+v err=%v", applied, err)
	}
	backupPath := applied.Backups[settingsPath]
	if backupPath == "" {
		t.Fatalf("expected backup file path to be recorded")
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	// Verify 1-click rollback restores exact original content
	if err := RollbackConfigBackup(settingsPath, backupPath); err != nil {
		t.Fatalf("RollbackConfigBackup failed: %v", err)
	}
	restored, _ := os.ReadFile(settingsPath)
	if string(restored) != original {
		t.Fatalf("rollback did not restore exact original file")
	}
}

func TestAIHooksRespectsQuotedSpacesShellCAndLiveScripts(t *testing.T) {
	home := t.TempDir()
	// Create realistic live scripts with spaces in paths (like ~/Library/Application Support/alma/leads/lead-gate.sh)
	almaDir := filepath.Join(home, "Library", "Application Support", "alma", "leads")
	rexDir := filepath.Join(home, "Apps", "Rex Server.rex", "Contents", "MacOS")
	codexDir := filepath.Join(home, ".codex")
	for _, d := range []string{almaDir, rexDir, codexDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	almaScript := filepath.Join(almaDir, "lead-gate.sh")
	rexBin := filepath.Join(rexDir, "rex")
	codegraphScript := filepath.Join(codexDir, "codegraph-start.py")
	for _, f := range []string{almaScript, rexBin, codegraphScript} {
		if err := os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	hooksJSON := `{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "*",
        "hooks": [
          { "type": "command", "command": "sh '` + almaScript + `' codex" }
        ]
      }
    ],
    "SessionStart": [
      {
        "hooks": [
          { "type": "command", "command": "/bin/sh -c '\"` + rexBin + `\" __internal session-start 2>/dev/null || true'" },
          { "type": "command", "command": "/usr/bin/python3 -I -S ` + codegraphScript + `" },
          { "type": "command", "command": "nonexistent_custom_path_cli --flag" },
          { "type": "command", "command": "sh \"$CLAUDE_PLUGIN_ROOT/hooks/check.sh\"" },
          { "type": "command", "command": "sh '` + filepath.Join(almaDir, "truly-deleted.sh") + `' codex" }
        ]
      }
    ]
  }
}
`
	if err := os.WriteFile(filepath.Join(codexDir, "hooks.json"), []byte(hooksJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	entries := ScanAIHooks(home)
	deadCount := 0
	for _, h := range entries {
		if strings.Contains(h.Command, "truly-deleted.sh") {
			if h.Status != "dead" || !h.SafeToClean {
				t.Errorf("truly missing explicit script should be dead & safe_to_clean: %+v", h)
			}
			deadCount++
		} else {
			if h.Status == "dead" || h.SafeToClean {
				t.Errorf("LIVE or ambiguous hook must NEVER be flagged dead/safe_to_clean: %+v", h)
			}
		}
	}
	if deadCount != 1 {
		t.Fatalf("expected exactly 1 dead hook (truly-deleted.sh), got %d from %+v", deadCount, entries)
	}
}

func TestDeepAuditV2BundlesQoderObsidianTraeAndKeepList(t *testing.T) {
	home := t.TempDir()
	appsDir := filepath.Join(home, "Applications")
	asDir := filepath.Join(home, "Library", "Application Support")
	prefsDir := filepath.Join(home, "Library", "Preferences")

	// Install ONLY Trae CN.app (with real Info.plist BundleID = cn.trae.app)
	traeContents := filepath.Join(appsDir, "Trae CN.app", "Contents")
	if err := os.MkdirAll(traeContents, 0o755); err != nil {
		t.Fatal(err)
	}
	traePlist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleIdentifier</key><string>cn.trae.app</string>
  <key>CFBundleName</key><string>Trae CN</string>
</dict></plist>`
	if err := os.WriteFile(filepath.Join(traeContents, "Info.plist"), []byte(traePlist), 0o644); err != nil {
		t.Fatal(err)
	}

	// Active Trae CN data & helper plist (must stay active / excluded from leftovers)
	_ = os.MkdirAll(filepath.Join(asDir, "Trae CN"), 0o755)
	_ = os.WriteFile(filepath.Join(asDir, "Trae CN", "state.db"), []byte("active"), 0o644)
	_ = os.MkdirAll(prefsDir, 0o755)
	_ = os.WriteFile(filepath.Join(prefsDir, "cn.trae.app.helper.plist"), []byte("bplist"), 0o644)

	// Uninstalled sibling: TRAE SOLO plist
	_ = os.WriteFile(filepath.Join(prefsDir, "cn.trae.solo.app.plist"), []byte("bplist"), 0o644)

	// Uninstalled Qoder: small (1.4KB + 37B) & recently touched yesterday -> MUST still be Tier 2 uninstalled_app!
	_ = os.MkdirAll(filepath.Join(home, ".qoder"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".qoder", "lock"), make([]byte, 1440), 0o644)
	_ = os.MkdirAll(filepath.Join(asDir, "Qoder", "qodercli"), 0o755)
	_ = os.WriteFile(filepath.Join(asDir, "Qoder", "qodercli", "state"), make([]byte, 37), 0o644)

	// Uninstalled Obsidian: App Support + Preferences plist -> merged into ONE Obsidian bundle!
	_ = os.MkdirAll(filepath.Join(asDir, "obsidian"), 0o755)
	_ = os.WriteFile(filepath.Join(asDir, "obsidian", "obsidian.json"), make([]byte, 10000), 0o644)
	_ = os.WriteFile(filepath.Join(prefsDir, "md.obsidian.plist"), []byte("bplist"), 0o644)

	// Aged 0-file empty shell: Firefox -> Tier 1 confirmed!
	oldTime := time.Now().Add(-60 * 24 * time.Hour)
	ffDir := filepath.Join(asDir, "Firefox")
	_ = os.MkdirAll(ffDir, 0o755)
	_ = os.Chtimes(ffDir, oldTime, oldTime)

	// Active-looking self-contained tool (.impeccable with executable bin/tool) -> Tier 3 review!
	impBin := filepath.Join(home, ".impeccable", "bin")
	_ = os.MkdirAll(impBin, 0o755)
	_ = os.WriteFile(filepath.Join(impBin, "impeccable-cli"), []byte("#!/bin/sh\n"), 0o755)

	// Socket-bearing background bridge (BrowserBridge with browserbridge.sock) -> Tier 3 review!
	bbDir := filepath.Join(asDir, "BrowserBridge")
	_ = os.MkdirAll(bbDir, 0o755)
	_ = os.WriteFile(filepath.Join(bbDir, "browserbridge.sock"), []byte{}, 0o644)

	ctx := context.Background()
	univ := BuildActiveUniverse(ctx, home, []string{appsDir}, nil, nil, nil)
	bundles := ScanLeftoverBundles(ctx, home, univ, nil, nil)

	byKey := make(map[string]AppLeftoverBundle)
	for _, b := range bundles {
		byKey[b.CanonicalKey] = b
	}

	// 1. Active Trae CN must NEVER appear
	if _, leaked := byKey["trae-cn"]; leaked {
		t.Fatalf("installed Trae CN must not appear as leftover bundle")
	}

	// 2. Qoder: grouped 2 footprints, Tier 2 uninstalled_app, high confidence!
	qoder, ok := byKey["qoder"]
	if !ok {
		t.Fatalf("expected Qoder bundle, got keys: %v", keysOfBundles(bundles))
	}
	if qoder.Tier != "uninstalled_app" || len(qoder.Footprints) != 2 {
		t.Errorf("Qoder bundle mismatch: tier=%q footprints=%d (%+v)", qoder.Tier, len(qoder.Footprints), qoder)
	}

	// 3. Obsidian: grouped 2 footprints (App Support + Preferences plist), Tier 2 uninstalled_app!
	obs, ok := byKey["obsidian"]
	if !ok {
		t.Fatalf("expected Obsidian bundle, got keys: %v", keysOfBundles(bundles))
	}
	if obs.Tier != "uninstalled_app" || len(obs.Footprints) != 2 {
		t.Errorf("Obsidian bundle mismatch: tier=%q footprints=%d (%+v)", obs.Tier, len(obs.Footprints), obs)
	}

	// 4. TRAE SOLO: distinct sibling leftover, Tier 2 with SiblingNote!
	solo, ok := byKey["trae-solo"]
	if !ok {
		t.Fatalf("expected TRAE SOLO bundle, got keys: %v", keysOfBundles(bundles))
	}
	if solo.Tier != "uninstalled_app" || !strings.Contains(solo.SiblingNote, "Trae CN") {
		t.Errorf("TRAE SOLO bundle mismatch: %+v", solo)
	}

	// 5. Firefox aged 0-file empty shell -> Tier 1 confirmed!
	if ff, ok := byKey["firefox"]; !ok || ff.Tier != "confirmed" {
		t.Errorf("Firefox aged empty dir should be Tier 1 confirmed: %+v", ff)
	}

	// 6. Self-contained .impeccable & socket-bearing BrowserBridge -> MUST stay Tier 3 review!
	if imp, ok := byKey["impeccable"]; !ok || imp.Tier != "review" {
		t.Errorf(".impeccable with bin/ must stay Tier 3 review: %+v", imp)
	}
	if bb, ok := byKey["browserbridge"]; !ok || bb.Tier != "review" {
		t.Errorf("BrowserBridge with .sock must stay Tier 3 review: %+v", bb)
	}

	// 7. User keep-list hides entity on rescan and unkeep restores it
	if _, err := AddKeepEntry(home, "impeccable", ".impeccable"); err != nil {
		t.Fatal(err)
	}
	univ2 := BuildActiveUniverse(ctx, home, []string{appsDir}, nil, nil, nil)
	bundles2 := ScanLeftoverBundles(ctx, home, univ2, nil, nil)
	for _, b := range bundles2 {
		if b.CanonicalKey == "impeccable" {
			t.Fatalf("kept entity impeccable should be hidden from bundles")
		}
	}
	for _, o := range ScanOrphansWithUniverse(home, univ2) {
		if o.Name == ".impeccable" && o.Status != "active" {
			t.Fatalf("kept entity recommended in expert view: %+v", o)
		}
	}
	if _, err := RemoveKeepEntry(home, "impeccable"); err != nil {
		t.Fatal(err)
	}
	univ3 := BuildActiveUniverse(ctx, home, []string{appsDir}, nil, nil, nil)
	bundles3 := ScanLeftoverBundles(ctx, home, univ3, nil, nil)
	foundAgain := false
	for _, b := range bundles3 {
		if b.CanonicalKey == "impeccable" {
			foundAgain = true
		}
	}
	if !foundAgain {
		t.Fatalf("unkept entity impeccable should reappear after removal from keep list")
	}
}

func keysOfBundles(list []AppLeftoverBundle) []string {
	out := make([]string, 0, len(list))
	for _, b := range list {
		out = append(out, b.CanonicalKey)
	}
	return out
}

func TestPersistenceParseBrokenLaunchAgent(t *testing.T) {
	home := t.TempDir()
	laDir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(laDir, 0o755); err != nil {
		t.Fatal(err)
	}
	plistPath := filepath.Join(laDir, "com.example.ghost.plist")
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.example.ghost</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Applications/GhostMissing.app/Contents/MacOS/Ghost</string>
  </array>
  <key>KeepAlive</key>
  <true/>
  <key>StartInterval</key>
  <integer>300</integer>
</dict>
</plist>
`
	if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}

	lp, err := parseLaunchPlist(context.Background(), plistPath)
	if err != nil {
		t.Fatalf("parseLaunchPlist failed: %v", err)
	}
	if lp.Label != "com.example.ghost" || !isTruthyKeepAlive(lp.KeepAlive) || lp.StartInterval != 300 {
		t.Fatalf("unexpected parsed plist: %+v", lp)
	}
}

func TestAuditRequiresEvidenceBeforeRecommending(t *testing.T) {
	home := t.TempDir()
	apps := filepath.Join(home, "Applications")
	dir := func(rel string) string {
		t.Helper()
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write := func(rel string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir(filepath.Dir(rel)), filepath.Base(rel)), []byte("test"), mode); err != nil {
			t.Fatal(err)
		}
	}
	dir("Applications/Trae CN.app")
	dir("Applications/Editors/TRAE SOLO.app")
	write("Library/Preferences/cn.trae.solo.app.plist", 0o600)
	write("Library/Preferences/hatch.plist", 0o600)
	write(".cline/auth.json", 0o600)
	write(".hermes/bin/helper", 0o755)
	write("Library/Application Support/Hermes/data", 0o600)
	write(".orca/bridge.sock", 0o600)
	write("Library/Application Support/Orca/data", 0o600)
	linkDir := dir(".links")
	if err := os.Symlink(filepath.Join(home, ".cline"), filepath.Join(linkDir, "config")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(linkDir, old, old); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	u := BuildActiveUniverse(ctx, home, []string{apps}, nil, nil, nil)
	want := map[string]bool{"links": true, "cline": true, "hermes": true, "orca": true, "hatch": true}
	for _, b := range ScanLeftoverBundles(ctx, home, u, nil, nil) {
		if b.CanonicalKey == "trae-solo" {
			t.Error("installed app inside Editors incorrectly surfaced")
		}
		if want[b.CanonicalKey] {
			if b.Tier != "review" || b.Advice == "" || strings.Contains(b.Advice, "已卸载") {
				t.Errorf("%s should need review, got %s: %s", b.CanonicalKey, b.Tier, b.Advice)
			}
			delete(want, b.CanonicalKey)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing review entries: %v", want)
	}
	for _, o := range ScanOrphansWithUniverse(home, u) {
		if o.SafeToClean || o.Status == "empty" || strings.Contains(o.Advice, "属于已卸载") {
			t.Errorf("misleading expert advice for %s: %s", o.Name, o.Advice)
		}
	}
}

func TestCompoundCommandsAreNotDeadHooks(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "init.sh"), []byte("true"), 0o600); err != nil {
		t.Fatal(err)
	}
	rc := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(rc, []byte("source ~/init.sh; export A=1\n. ~/gone || echo fallback\nsource ~/removed\nsource ~/gone $(echo ok)\ncheck &&\nsource ~/gone\nsource '/missing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rc, filepath.Join(home, ".bashrc")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/Volumes/OfflineDisk", filepath.Join(home, "mounted")); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"~/gone && echo ok", "sh -c '~/gone || /bin/echo fallback'", "/Volumes/OfflineDisk/bin/agent", "~/mounted/bin/agent", "~/gone $(echo ok)"} {
		if _, state := verifyHookCommand(cmd, home, 0); state == "missing_path" {
			t.Errorf("unsafe to drop %s", cmd)
		}
	}
	hooks := ScanAIHooks(home)
	if len(hooks) != 1 || !hooks[0].SafeToClean || hooks[0].LineNumber != 3 {
		t.Fatalf("only the standalone missing source is disposable: %+v", hooks)
	}
	changed := "\n\nsource ~/removed; export KEEP=1\n"
	if after, removed, err := computeCleanedContent(rc, []byte(changed), hooks); err == nil && (removed > 0 || string(after) != changed) {
		t.Fatal("cleanup removed a modified line after scanning")
	}
	if _, _, err := computeCleanedContent(rc, []byte("\ncheck &&\nsource ~/removed\n"), hooks); err == nil {
		t.Fatal("cleanup did not recheck a new line continuation")
	}
}

func TestUncertainLaunchAgentsStayOutOfConfirmed(t *testing.T) {
	home := t.TempDir()
	ctx := context.Background()
	u := BuildActiveUniverse(ctx, home, []string{filepath.Join(home, "Applications")}, nil, nil, nil)
	var items []PersistenceItem
	for _, p := range []launchPlist{
		{Label: "loaded", Program: "/Applications/Gone.app/agent"},
		{Label: "offline", ProgramArguments: []string{"/Volumes/OfflineDisk/agent"}},
		{Label: "missing", Program: "/Applications/Gone.app/agent"},
	} {
		if safe, _ := p.missingTargetRisk(nil); safe {
			t.Errorf("cannot confirm unloaded state for %s", p.Label)
		}
		safe, reason := p.missingTargetRisk(map[string]bool{"loaded": true})
		if safe != (p.Label == "missing") || reason == "" {
			t.Errorf("wrong recommendation for %s: %t %q", p.Label, safe, reason)
		}
		items = append(items, PersistenceItem{Kind: "launch_agent", BinaryMissing: true, Label: p.Label,
			Path: p.Label + ".plist", Executable: p.executable(), SafeToClean: safe})
	}
	got := ScanLeftoverBundles(ctx, home, u, items, nil)
	if len(got) != 1 || got[0].CanonicalKey != "missing" || got[0].Tier != "confirmed" {
		t.Fatalf("expected only local missing agent, got %v", keysOfBundles(got))
	}
}

func TestConfirmedFolderRecheckedBeforeCleanup(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}
	picked := []AppLeftoverBundle{{Tier: "confirmed", Footprints: []BundleFootprint{{Kind: "dotdir", Path: dir}}}}
	if err := ValidateBundleCleanup(context.Background(), picked); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "active"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateBundleCleanup(context.Background(), picked); err == nil {
		t.Fatal("newly active folder should stop cleanup")
	}
}

func TestMeasurementMustBeCompleteToClaimEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{dir, filepath.Join(dir, "unreadable")} {
		m := quickMeasureDir(target, 1)
		if m.reviewReason == "" || m.fileCount != 0 {
			t.Errorf("incomplete traversal lost its warning: %+v", m)
		}
	}
}

func TestDistinctCatalogIdentifiers(t *testing.T) {
	u := ActiveUniverse{inv: installedInventory{bundleIDs: map[string]string{"com.qoder.cn": "Qoder CN"}}}
	if got := u.MatchActiveOwner(".qoder", ""); got != "" {
		t.Errorf("Qoder CN claimed a distinct edition: %s", got)
	}
	if got := u.MatchActiveOwner(".qoder-cn", ""); got != "Qoder CN" {
		t.Errorf("missing active Qoder CN: %s", got)
	}
	if p := lookupKnownProduct("cn.trae.soloist.app.plist"); p != nil {
		t.Errorf("unrelated identifier matched %s", p.CanonicalKey)
	}
}
