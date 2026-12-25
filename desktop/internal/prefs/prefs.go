package prefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Preferences holds Aera's UI-specific settings stored independently of Mole CLI config.
type Preferences struct {
	Language              string   `json:"language"`                // "auto" | "zh-CN" | "en-US"
	Theme                 string   `json:"theme"`                   // "dark" (midnight sky glass default)
	WeatherMode           string   `json:"weather_mode"`            // "auto" | "starry" | "snow" | "rain" | "mist"
	MenuBarEnabled        bool     `json:"menu_bar_enabled"`        // default false: opt-in standalone AeraMenu.app helper
	MenuBarShowMetrics    bool     `json:"menu_bar_show_metrics"`   // default false: icon-only 0% CPU idle mode
	MenuBarMetrics        []string `json:"menu_bar_metrics"`        // ["cpu", "memory", "network"]
	WatchdogEnabled       bool     `json:"watchdog_enabled"`        // default false: zero-resident launchd threshold alert
	WatchdogIntervalHours int      `json:"watchdog_interval_hours"` // 1 | 6 | 12 | 24
	WatchdogMinFreeGB     int      `json:"watchdog_min_free_gb"`    // 5..200 (default 15 GB)
	DiskViewMode          string   `json:"disk_view_mode"`          // "sunburst" | "treemap" | "list"
	ShowLogDrawer         bool     `json:"show_log_drawer"`
}

// Default returns Aera's initial preferences.
func Default() Preferences {
	return Preferences{
		Language:              "auto",
		Theme:                 "dark",
		WeatherMode:           "auto",
		MenuBarEnabled:        false,
		MenuBarShowMetrics:    false,
		MenuBarMetrics:        []string{"cpu", "memory", "network"},
		WatchdogEnabled:       false,
		WatchdogIntervalHours: 6,
		WatchdogMinFreeGB:     15,
		DiskViewMode:          "treemap",
		ShowLogDrawer:         false,
	}
}

// Store persists Preferences atomically to ~/Library/Application Support/Aera/preferences.json.
type Store struct {
	mu   sync.RWMutex
	path string
}

// NewStore opens a preference store at path (or default Application Support path if empty).
func NewStore(customPath string) *Store {
	p := customPath
	if p == "" {
		home, _ := os.UserHomeDir()
		p = filepath.Join(home, "Library", "Application Support", "Aera", "preferences.json")
	}
	return &Store{path: p}
}

// Path returns the backing JSON file path.
func (s *Store) Path() string {
	return s.path
}

// Load reads preferences from disk, filling missing fields with defaults.
func (s *Store) Load() Preferences {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p := Default()
	data, err := os.ReadFile(s.path)
	if err != nil {
		return p
	}
	_ = json.Unmarshal(data, &p)
	return normalize(p)
}

// Save atomically persists preferences to disk.
func (s *Store) Save(in Preferences) (Preferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := normalize(in)
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return p, err
	}
	encoded, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return p, err
	}
	tmp, err := os.CreateTemp(dir, "preferences-*.tmp")
	if err != nil {
		return p, err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return p, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return p, err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return p, err
	}
	return p, nil
}

func normalize(p Preferences) Preferences {
	switch p.Language {
	case "auto", "zh-CN", "en-US":
	default:
		p.Language = "auto"
	}
	switch p.Theme {
	case "system", "light", "dark":
	default:
		p.Theme = "dark"
	}
	switch p.WeatherMode {
	case "auto", "starry", "snow", "rain", "mist":
	default:
		p.WeatherMode = "auto"
	}
	switch p.DiskViewMode {
	case "sunburst", "treemap", "list":
	default:
		p.DiskViewMode = "sunburst"
	}
	if len(p.MenuBarMetrics) == 0 {
		p.MenuBarMetrics = []string{"cpu", "memory", "network"}
	}
	switch p.WatchdogIntervalHours {
	case 1, 6, 12, 24:
	default:
		p.WatchdogIntervalHours = 6
	}
	if p.WatchdogMinFreeGB < 5 {
		p.WatchdogMinFreeGB = 15
	} else if p.WatchdogMinFreeGB > 200 {
		p.WatchdogMinFreeGB = 200
	}
	return p
}
