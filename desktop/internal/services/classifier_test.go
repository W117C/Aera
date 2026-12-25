package services

import "testing"

func TestClassifyUnifiedItemsMapsEightCategoriesAndHidesZeroBytes(t *testing.T) {
	items := []CleanItem{
		{ID: "1", Source: "clean", Section: "App caches", Path: "/Users/test/Library/Caches/com.anthropic.claudefordesktop/Cache", SizeBytes: 500_000_000, SizeKnown: true, Count: 1, DefaultSelected: true},
		{ID: "2", Source: "clean", Section: "Browsers", Path: "/Users/test/Library/Caches/Google/Chrome/Default", SizeBytes: 800_000_000, SizeKnown: true, Count: 1, DefaultSelected: true},
		{ID: "3", Source: "clean", Section: "App caches", Path: "/Users/test/Library/Containers/com.tencent.xinWeChat/Data/Library/Caches", SizeBytes: 300_000_000, SizeKnown: true, Count: 1, DefaultSelected: true},
		{ID: "4", Source: "purge", Section: "Project artifacts", Path: "/Users/test/Projects/demo/node_modules", ProjectName: "demo", SizeBytes: 1_200_000_000, SizeKnown: true, Count: 1, Recent: false, DefaultSelected: true},
		{ID: "5", Source: "installer", Section: "Installers", Path: "/Users/test/Downloads/Cursor.dmg", SourceLabel: "Downloads", SizeBytes: 250_000_000, SizeKnown: true, Count: 1, DefaultSelected: false},
		{ID: "6", Source: "clean", Section: "User essentials", Path: "/Users/test/.Trash", SizeBytes: 0, SizeKnown: true, Count: 0, DefaultSelected: true}, // 0 B must be hidden
		{ID: "7", Source: "clean", Section: "System", Path: "/Library/Caches/com.example.sys", SizeBytes: 150_000_000, SizeKnown: true, Count: 1, RequiresSudo: true, DefaultSelected: false},
	}

	cats, totalBytes, totalItems := ClassifyUnifiedItems(items, false)
	if totalItems != 6 {
		t.Fatalf("expected 6 non-zero items (0B hidden), got %d", totalItems)
	}
	if totalBytes != 3_200_000_000 {
		t.Fatalf("expected 3200000000 bytes, got %d", totalBytes)
	}
	// Categories must be sorted by descending size: dev (1.2GB) -> browser (800MB) -> ai (500MB) -> comm (300MB) -> installer (250MB) -> system (150MB)
	wantOrder := []string{"dev", "browser", "ai", "comm", "installer", "system"}
	if len(cats) != len(wantOrder) {
		t.Fatalf("expected %d categories, got %d (%+v)", len(wantOrder), len(cats), cats)
	}
	for i, id := range wantOrder {
		if cats[i].ID != id {
			t.Errorf("category[%d] = %s, want %s", i, cats[i].ID, id)
		}
	}
	if cats[2].Apps[0].NameZH != "Claude" {
		t.Errorf("expected AI app Claude, got %s", cats[2].Apps[0].NameZH)
	}
	if cats[3].Apps[0].NameZH != "微信" {
		t.Errorf("expected Chinese name 微信, got %s", cats[3].Apps[0].NameZH)
	}
	if cats[5].Risk != "admin" {
		t.Errorf("expected system category risk admin when sudo items present, got %s", cats[5].Risk)
	}
}

func TestClassifyUnifiedItemsGroupsHashAndChromiumDataLeaves(t *testing.T) {
	items := []CleanItem{
		{ID: "h1", Source: "clean", Section: "Developer tools", Path: "/Users/test/Library/Application Support/MyIDE/Code Cache/js/be967bf14055694000eb52b217f0d8e9011d80f4132f997b4afa00356eff4343", SizeBytes: 25_000_000, SizeKnown: true, Count: 1, DefaultSelected: true},
		{ID: "h2", Source: "clean", Section: "Developer tools", Path: "/Users/test/Library/Application Support/MyIDE/Cache/Cache_Data/data_3", SizeBytes: 4_200_000, SizeKnown: true, Count: 1, DefaultSelected: true},
		{ID: "h3", Source: "clean", Section: "Developer tools", Path: "/Users/test/.cache/c1d06372335775cfd1512f62e8a0464d08f5058a6a622904f2357fb2c3aa6b09", SizeBytes: 2_600_000, SizeKnown: true, Count: 1, DefaultSelected: true},
	}

	cats, _, _ := ClassifyUnifiedItems(items, false)
	if len(cats) != 1 || cats[0].ID != "dev" {
		t.Fatalf("expected 1 dev category, got %+v", cats)
	}
	for _, app := range cats[0].Apps {
		if app.NameEN == "data_3" || len(app.NameEN) >= 32 {
			t.Errorf("raw cache leaf/hash leaked into app group name: %q", app.NameEN)
		}
	}
	if len(cats[0].Apps) != 2 {
		t.Fatalf("expected 2 merged groups (MyIDE + Other Dev Caches), got %d (%+v)", len(cats[0].Apps), cats[0].Apps)
	}
}
