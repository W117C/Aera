package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aera-app/aera/desktop/internal/runner"
	"github.com/tw93/mole/pkg/analyzecore"
)

func TestExecuteTrashModeWithIncludeSystemNeverCallsBridgeOrDeletesSystem(t *testing.T) {
	tmpHome := t.TempDir()
	userCache := filepath.Join(tmpHome, "Library", "Caches", "com.demo.app", "blob.cache")
	notionCache := filepath.Join(tmpHome, "Library", "Application Support", "Notion", "Partitions", "notion", "Cache", "data")
	sshFile := filepath.Join(tmpHome, ".ssh", "id_ed25519")
	for _, p := range []string{userCache, notionCache, sshFile} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("payload"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	hub := NewHub(nil)
	var trashedPaths []string
	sudoCalls := 0
	bridgeCalls := 0

	svc := &CleanService{
		hub:     hub,
		homeDir: tmpHome,
		lastRaw: []CleanItem{
			{ID: "u1", Source: "clean", Section: "App Caches", Path: userCache, SizeBytes: 4096, SizeKnown: true},
			{ID: "s1", Source: "clean", Section: "System Caches", Path: "/Library/Caches/com.example.sys/cache", SizeBytes: 8192, SizeKnown: true, RequiresSudo: true},
			{ID: "r1", Source: "clean", Section: "App Caches", Path: notionCache, SizeBytes: 2048, SizeKnown: true},
			{ID: "b1", Source: "clean", Section: "App Caches", Path: sshFile, SizeBytes: 1024, SizeKnown: true},
		},
		procSnapFn:  func() string { return "/applications/notion.app/contents/macos/notion\n" },
		whitelistFn: func() []string { return nil },
		sudoFn: func(ctx context.Context, reason string) (bool, error) {
			sudoCalls++
			return true, nil
		},
		trashFn: func(paths []string, sizes map[string]int64) analyzecore.TrashResult {
			trashedPaths = append(trashedPaths, paths...)
			return analyzecore.TrashResult{RemovedPaths: paths, TotalCount: int64(len(paths))}
		},
		bridgeRunFn: func(ctx context.Context, opts runner.RunOptions) error {
			bridgeCalls++
			return nil
		},
	}

	res, err := svc.Execute(context.Background(), []string{"u1", "s1", "r1", "b1"}, true, true, false)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if bridgeCalls != 0 {
		t.Fatalf("Trash mode MUST NEVER invoke clean_bridge.sh (got %d calls)", bridgeCalls)
	}
	if sudoCalls != 0 {
		t.Fatalf("Trash mode MUST NEVER request sudo (got %d calls)", sudoCalls)
	}
	if len(trashedPaths) != 1 || trashedPaths[0] != userCache {
		t.Fatalf("expected ONLY safe user cache trashed, got %v", trashedPaths)
	}
	if res.SystemIncluded {
		t.Fatalf("expected SystemIncluded=false in Trash mode")
	}
	if res.SkippedRunning != 1 || res.BlockedSafe != 1 {
		t.Fatalf("expected SkippedRunning=1 and BlockedSafe=1, got %+v", res)
	}

	// Verify log wording does not claim immediate space freed in Trash mode.
	for _, entry := range hub.RecentLogs() {
		if entry.Level == "success" && strings.Contains(entry.Message, "释放 ") {
			t.Fatalf("Trash mode success log must not claim immediate space freed: %q", entry.Message)
		}
	}
}

func TestExecutePermanentModeSudoCancelNeverExecutesSystemPaths(t *testing.T) {
	tmpHome := t.TempDir()
	userCache := filepath.Join(tmpHome, "Library", "Caches", "com.demo.app", "ok.cache")
	if err := os.MkdirAll(filepath.Dir(userCache), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(userCache, []byte("ok"), 0o644)

	// Subcase 1: Only system items selected and user cancels sudo -> zero bridge invocations.
	t.Run("system_only_cancel_skips_bridge", func(t *testing.T) {
		bridgeCalls := 0
		svc := &CleanService{
			hub:     NewHub(nil),
			homeDir: tmpHome,
			lastRaw: []CleanItem{
				{ID: "s1", Source: "clean", Section: "System", Path: "/Library/Caches/com.example.sys/a", SizeBytes: 4096, SizeKnown: true, RequiresSudo: true},
			},
			procSnapFn:  func() string { return "" },
			whitelistFn: func() []string { return nil },
			sudoFn:      func(ctx context.Context, reason string) (bool, error) { return false, nil },
			bridgeRunFn: func(ctx context.Context, opts runner.RunOptions) error {
				bridgeCalls++
				return nil
			},
		}

		res, err := svc.Execute(context.Background(), []string{"s1"}, true, false, false)
		if err != nil {
			t.Fatalf("Execute returned error: %v", err)
		}
		if bridgeCalls != 0 {
			t.Fatalf("expected 0 bridge calls when sudo canceled on system-only selection, got %d", bridgeCalls)
		}
		if res.ItemsCleaned != 0 || res.SystemIncluded {
			t.Fatalf("unexpected result on canceled sudo: %+v", res)
		}
	})

	// Subcase 2: User + system items selected and user cancels sudo -> only user item in --paths-file, NO --include-system.
	t.Run("mixed_cancel_drops_system_paths", func(t *testing.T) {
		var capturedArgs []string
		var capturedLines []string
		svc := &CleanService{
			hub:     NewHub(nil),
			homeDir: tmpHome,
			lastRaw: []CleanItem{
				{ID: "u1", Source: "clean", Section: "User", Path: userCache, SizeBytes: 1024, SizeKnown: true},
				{ID: "s1", Source: "clean", Section: "System", Path: "/Library/Caches/com.example.sys/a", SizeBytes: 4096, SizeKnown: true, RequiresSudo: true},
			},
			procSnapFn:  func() string { return "" },
			whitelistFn: func() []string { return nil },
			sudoFn:      func(ctx context.Context, reason string) (bool, error) { return false, nil },
			bridgeRunFn: func(ctx context.Context, opts runner.RunOptions) error {
				capturedArgs = append([]string(nil), opts.Args...)
				for i := 0; i < len(opts.Args)-1; i++ {
					if opts.Args[i] == "--paths-file" {
						raw, err := os.ReadFile(opts.Args[i+1])
						if err != nil {
							t.Fatalf("read paths-file: %v", err)
						}
						for _, ln := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
							if ln != "" {
								capturedLines = append(capturedLines, ln)
							}
						}
					}
				}
				return nil
			},
		}

		res, err := svc.Execute(context.Background(), []string{"u1", "s1"}, true, false, false)
		if err != nil {
			t.Fatalf("Execute failed: %v", err)
		}
		if res.SystemIncluded {
			t.Fatalf("expected SystemIncluded=false after sudo cancel")
		}
		for _, a := range capturedArgs {
			if a == "--include-system" || a == "--exclude-file" {
				t.Fatalf("forbidden arg %q passed to clean_bridge.sh: %v", a, capturedArgs)
			}
		}
		if len(capturedLines) != 1 || capturedLines[0] != userCache {
			t.Fatalf("expected exact allowlist [%s], got %v", userCache, capturedLines)
		}
	})
}

func TestExecutePermanentModePassesOnlyExactAllowlistPaths(t *testing.T) {
	tmpHome := t.TempDir()
	allowedCache := filepath.Join(tmpHome, "Library", "Caches", "com.demo.ok", "a.cache")
	unselectedCache := filepath.Join(tmpHome, "Library", "Caches", "com.demo.unselected", "b.cache")
	runningCache := filepath.Join(tmpHome, "Library", "Application Support", "Notion", "Partitions", "notion", "Cache", "c.cache")
	blockedPath := filepath.Join(tmpHome, ".aws", "credentials")
	for _, p := range []string{allowedCache, unselectedCache, runningCache, blockedPath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(p, []byte("x"), 0o644)
	}

	var allowlist []string
	var argsSeen []string
	svc := &CleanService{
		hub:     NewHub(nil),
		homeDir: tmpHome,
		lastRaw: []CleanItem{
			{ID: "ok", Source: "clean", Section: "Caches", Path: allowedCache, SizeBytes: 512, SizeKnown: true},
			{ID: "unsel", Source: "clean", Section: "Caches", Path: unselectedCache, SizeBytes: 512, SizeKnown: true},
			{ID: "run", Source: "clean", Section: "Caches", Path: runningCache, SizeBytes: 512, SizeKnown: true},
			{ID: "blk", Source: "clean", Section: "Caches", Path: blockedPath, SizeBytes: 512, SizeKnown: true},
		},
		procSnapFn:  func() string { return "/applications/notion.app/contents/macos/notion\n" },
		whitelistFn: func() []string { return nil },
		bridgeRunFn: func(ctx context.Context, opts runner.RunOptions) error {
			argsSeen = append([]string(nil), opts.Args...)
			for i := 0; i < len(opts.Args)-1; i++ {
				if opts.Args[i] == "--paths-file" {
					raw, _ := os.ReadFile(opts.Args[i+1])
					for _, ln := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
						if ln != "" {
							allowlist = append(allowlist, ln)
						}
					}
				}
			}
			return nil
		},
	}

	_, err := svc.Execute(context.Background(), []string{"ok", "run", "blk"}, false, false, false)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if len(argsSeen) < 3 || argsSeen[0] != "execute" || argsSeen[1] != "--paths-file" {
		t.Fatalf("expected execute --paths-file args, got %v", argsSeen)
	}
	if len(allowlist) != 1 || allowlist[0] != allowedCache {
		t.Fatalf("expected allowlist to contain ONLY %q, got %v", allowedCache, allowlist)
	}
}

func TestCleanBridgeExecutePathsFileOnlyDeletesListedTargets(t *testing.T) {
	r, err := runner.NewAuto()
	if err != nil {
		t.Skipf("Mole core/bridge not available in test environment: %v", err)
	}

	// Use a temp dir under user home (avoid /private/tmp which Mole's own path safety guards reject).
	homeBase, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no user home dir")
	}
	tmpHome, err := os.MkdirTemp(homeBase, ".aera-bridge-test-*")
	if err != nil {
		t.Fatalf("mkdirtemp under home: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpHome) }()

	cacheDir := filepath.Join(tmpHome, "Library", "Caches", "com.aera.regression")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}

	listed := filepath.Join(cacheDir, "listed.cache")
	unlisted := filepath.Join(cacheDir, "newly_created_unlisted.cache")
	secret := filepath.Join(tmpHome, "secret.txt")
	symEscape := filepath.Join(cacheDir, "sym_escape")
	_ = os.WriteFile(listed, []byte("delete me"), 0o644)
	_ = os.WriteFile(unlisted, []byte("must survive"), 0o644)
	_ = os.WriteFile(secret, []byte("secret must survive"), 0o644)
	_ = os.Symlink(secret, symEscape)

	pathsFile := filepath.Join(tmpHome, "paths.txt")
	_ = os.WriteFile(pathsFile, []byte(listed+"\n"+symEscape+"\n"), 0o644)

	// 1. Running execute WITHOUT --paths-file must be refused.
	errNoFile := r.Run(context.Background(), runner.RunOptions{
		TaskID: "no-paths-file",
		Module: "clean",
		Script: "clean_bridge.sh",
		Args:   []string{"execute"},
		Env:    []string{"HOME=" + tmpHome, "MOLE_TEST_NO_AUTH=1"},
	})
	if errNoFile == nil {
		t.Fatalf("expected clean_bridge.sh execute without --paths-file to fail")
	}

	// 2. Running execute WITH --paths-file deletes ONLY listed non-symlink target.
	errExec := r.Run(context.Background(), runner.RunOptions{
		TaskID: "exact-paths-file",
		Module: "clean",
		Script: "clean_bridge.sh",
		Args:   []string{"execute", "--paths-file", pathsFile},
		Env:    []string{"HOME=" + tmpHome, "MOLE_TEST_NO_AUTH=1"},
	})
	if errExec != nil {
		t.Fatalf("clean_bridge.sh execute --paths-file failed: %v", errExec)
	}

	if _, err := os.Stat(listed); !os.IsNotExist(err) {
		t.Fatalf("expected listed target %q to be deleted", listed)
	}
	if _, err := os.Stat(unlisted); err != nil {
		t.Fatalf("expected unlisted sibling %q to survive untouched: %v", unlisted, err)
	}
	if _, err := os.Stat(secret); err != nil {
		t.Fatalf("expected symlink target %q to survive untouched: %v", secret, err)
	}
}
