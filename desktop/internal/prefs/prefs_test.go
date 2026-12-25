package prefs

import (
	"path/filepath"
	"testing"
)

func TestStoreDefaultsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "preferences.json"))

	got := store.Load()
	if got.Language != "auto" || got.Theme != "dark" || got.WeatherMode != "auto" || got.MenuBarEnabled {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	saved, err := store.Save(Preferences{
		Language:       "zh-CN",
		Theme:          "dark",
		MenuBarEnabled: true,
		MenuBarMetrics: []string{"cpu", "network"},
		DiskViewMode:   "treemap",
		ShowLogDrawer:  true,
	})
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloaded := store.Load()
	if reloaded.Language != "zh-CN" || reloaded.Theme != "dark" || !reloaded.MenuBarEnabled || reloaded.DiskViewMode != "treemap" {
		t.Fatalf("reloaded mismatch: got %+v, saved %+v", reloaded, saved)
	}
}

func TestStoreNormalizesInvalidValues(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "preferences.json"))
	saved, err := store.Save(Preferences{
		Language:     "xx-YY",
		Theme:        "neon",
		DiskViewMode: "invalid",
	})
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if saved.Language != "auto" || saved.Theme != "dark" || saved.WeatherMode != "auto" || saved.DiskViewMode != "sunburst" {
		t.Fatalf("expected normalized defaults, got %+v", saved)
	}
}
