package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
