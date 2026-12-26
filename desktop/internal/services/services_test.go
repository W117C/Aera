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

func TestWhitelistServiceFormat2AndCRUD(t *testing.T) {
	dir := t.TempDir()
	svc := NewWhitelistService(dir)

	cfg, err := svc.Load()
	if err != nil {
		t.Fatalf("Load empty failed: %v", err)
	}
	if len(cfg.CleanPatterns) != 0 {
		t.Fatalf("expected empty patterns, got %v", cfg.CleanPatterns)
	}

	patterns, err := svc.AddCleanPattern("~/Library/Caches/com.example.keep")
	if err != nil {
		t.Fatalf("AddCleanPattern failed: %v", err)
	}
	if len(patterns) != 1 || patterns[0] != "~/Library/Caches/com.example.keep" {
		t.Fatalf("unexpected patterns: %v", patterns)
	}

	// Duplicate should be ignored.
	patterns, err = svc.AddCleanPattern("~/Library/Caches/com.example.keep")
	if err != nil || len(patterns) != 1 {
		t.Fatalf("dedupe failed: %v, err=%v", patterns, err)
	}

	// Verify Mole format: 2 header is preserved on disk.
	raw, err := os.ReadFile(filepath.Join(dir, "whitelist"))
	if err != nil {
		t.Fatalf("read whitelist file: %v", err)
	}
	if !strings.Contains(string(raw), "# format: 2") {
		t.Fatalf("expected # format: 2 header, got:\n%s", string(raw))
	}

	patterns, err = svc.RemoveCleanPattern("~/Library/Caches/com.example.keep")
	if err != nil || len(patterns) != 0 {
		t.Fatalf("remove failed: %v, err=%v", patterns, err)
	}
}

func TestClassifyRespectsCoveredByDedup(t *testing.T) {
	items := []CleanItem{
		{ID: "1", Source: "clean", Section: "Browsers", Path: "/Users/test/Library/Caches/Safari", SizeBytes: 1000, SizeKnown: true, Count: 5},
		{ID: "2", Source: "clean", Section: "Browsers", Path: "/Users/test/Library/Caches/Safari/Sub", SizeBytes: 400, SizeKnown: true, Count: 2, CoveredBy: "/Users/test/Library/Caches/Safari"},
		{ID: "3", Source: "clean", Section: "System", Path: "/Library/Caches/foo", SizeBytes: 2000, SizeKnown: true, Count: 3, RequiresSudo: true},
	}

	cats, totalBytes, totalItems := ClassifyUnifiedItems(items, false)
	if len(cats) != 2 {
		t.Fatalf("expected 2 categories, got %d", len(cats))
	}
	if totalBytes != 3000 {
		t.Fatalf("expected 3000 deduped bytes, got %d", totalBytes)
	}
	if totalItems != 8 {
		t.Fatalf("expected 8 deduped items, got %d", totalItems)
	}
	if !cats[0].RequiresSudo {
		t.Fatalf("expected largest category (system) to require sudo")
	}
}

func TestHubLogBufferAndTaskCancel(t *testing.T) {
	hub := NewHub(nil)
	hub.Log("clean", "info", "first")
	hub.Log("clean", "success", "second")
	if got := hub.RecentLogs(); len(got) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(got))
	}

	ctx, done := hub.StartTask(context.Background(), "analyze")
	defer done()
	if !hub.CancelTask("analyze") {
		t.Fatalf("expected CancelTask to return true")
	}
	if ctx.Err() == nil {
		t.Fatalf("expected task context to be canceled")
	}
}

func TestScanKeepsOnlyCompletedSources(t *testing.T) {
	dir := t.TempDir()
	svc := NewCleanService(NewHub(nil), &runner.Runner{MoleRoot: dir, BridgeDir: dir})
	ok := "echo '{\"type\":\"summary\",\"data\":{\"exit_code\":0}}'\n"
	item := "echo '{\"type\":\"item\",\"data\":{\"id\":\"one\",\"path\":\"/fixture\",\"size_known\":false,\"default_selected\":true}}'\n"
	for _, tc := range []struct {
		name, clean, purge, installer string
		count                         int
		partial, failed               bool
	}{
		{"complete empty", ok, ok, ok, 0, false, false},
		{"unknown size", item + ok, ok, ok, 1, true, false},
		{"installer summary failure", ok, ok, strings.Replace(ok, ":0", ":2", 1), 0, true, false},
		{"partial root", ok, "echo '{\"type\":\"summary\",\"data\":{\"exit_code\":0,\"partial\":true}}'", ok, 0, true, false},
		{"no summary", ok, "exit 0", ok, 0, true, false},
		{"lost item", "echo '{\"type\":\"summary\",\"data\":{\"total_items\":1,\"exit_code\":0}}'", ok, ok, 0, true, false},
		{"keep successful sibling", item + "exit 1", item + ok, ok, 1, true, false},
		{"all failed", "exit 1", "exit 2", "exit 3", 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for name, script := range map[string]string{"clean": tc.clean, "purge": tc.purge, "installer": tc.installer} {
				if err := os.WriteFile(filepath.Join(dir, name+"_bridge.sh"), []byte(script), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := svc.Scan(context.Background(), false)
			if (err != nil) != tc.failed || got.Partial != tc.partial || got.TotalItems != tc.count || len(svc.lastRaw) != tc.count {
				t.Fatalf("err=%v partial=%v items=%d selectable=%d", err, got.Partial, got.TotalItems, len(svc.lastRaw))
			}
			if tc.count > 0 && svc.lastRaw[0].DefaultSelected {
				t.Fatal("unknown-size item preselected")
			}
		})
	}
}

func TestSmartScanOutcome(t *testing.T) {
	full := analyzecore.ScanOutput{ScanStatus: "complete"}
	some := analyzecore.ScanOutput{ScanStatus: "partial", Entries: []analyzecore.Entry{{ScanStatus: "partial"}}}
	for _, tc := range []struct {
		name   string
		result SmartScanResult
		want   string
	}{
		{"empty", SmartScanResult{DiskOverview: full}, "complete"},
		{"clean partial", SmartScanResult{Clean: CleanScanResult{Partial: true}, DiskOverview: full}, "partial"},
		{"disk partial", SmartScanResult{DiskOverview: some}, "partial"},
		{"disk failed", SmartScanResult{DiskError: "timeout", Clean: CleanScanResult{TotalItems: 2}}, "partial"},
		{"disk only", SmartScanResult{CleanError: "timeout", DiskOverview: some}, "partial"},
		{"incomplete with no data", SmartScanResult{Clean: CleanScanResult{Partial: true}, DiskError: "timeout"}, "failed"},
		{"incomplete with items", SmartScanResult{Clean: CleanScanResult{Partial: true, TotalItems: 1}, DiskError: "timeout"}, "partial"},
		{"nothing usable", SmartScanResult{CleanError: "timeout", DiskError: "denied"}, "failed"},
		{"no measured roots", SmartScanResult{CleanError: "denied", DiskOverview: analyzecore.ScanOutput{ScanStatus: "partial", Entries: []analyzecore.Entry{{ScanStatus: "unavailable"}}}}, "failed"},
	} {
		if got := tc.result.outcome(); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
