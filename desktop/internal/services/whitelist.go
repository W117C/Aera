package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// WhitelistConfig represents the shared ~/.config/mole/whitelist & purge_paths state.
type WhitelistConfig struct {
	CleanFilePath    string   `json:"clean_file_path"`
	CleanPatterns    []string `json:"clean_patterns"`
	OptimizeFilePath string   `json:"optimize_file_path"`
	OptimizePatterns []string `json:"optimize_patterns"`
	PurgeFilePath    string   `json:"purge_file_path"`
	PurgePaths       []string `json:"purge_paths"`
}

// WhitelistService reads and atomically writes Mole's shared configuration files
// while preserving Mole's `# format: 2` header contract.
type WhitelistService struct {
	mu        sync.Mutex
	configDir string
}

func NewWhitelistService(customConfigDir string) *WhitelistService {
	dir := customConfigDir
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config", "mole")
	}
	return &WhitelistService{configDir: dir}
}

func (s *WhitelistService) Load() (WhitelistConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cleanFile := filepath.Join(s.configDir, "whitelist")
	optFile := filepath.Join(s.configDir, "whitelist_optimize")
	purgeFile := filepath.Join(s.configDir, "purge_paths")

	cleanPatterns, err := readLineFile(cleanFile)
	if err != nil {
		return WhitelistConfig{}, err
	}
	optPatterns, err := readLineFile(optFile)
	if err != nil {
		return WhitelistConfig{}, err
	}
	purgePaths, err := readLineFile(purgeFile)
	if err != nil {
		return WhitelistConfig{}, err
	}

	return WhitelistConfig{
		CleanFilePath:    cleanFile,
		CleanPatterns:    cleanPatterns,
		OptimizeFilePath: optFile,
		OptimizePatterns: optPatterns,
		PurgeFilePath:    purgeFile,
		PurgePaths:       purgePaths,
	}, nil
}

// SaveCleanPatterns atomically replaces ~/.config/mole/whitelist with Mole format 2 header.
func (s *WhitelistService) SaveCleanPatterns(patterns []string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dedup := dedupePatterns(patterns)
	header := strings.Join([]string{
		"# Mole Whitelist - Protected paths won't be deleted",
		"# format: 2",
		"# Saved selections replace optional defaults; built-in safety protections still apply.",
		"# Managed by Aera / Mole CLI (shared).",
	}, "\n")

	target := filepath.Join(s.configDir, "whitelist")
	if err := atomicWriteLineFile(target, header, dedup); err != nil {
		return nil, err
	}
	return dedup, nil
}

// AddCleanPattern appends a single path/pattern to ~/.config/mole/whitelist if not present.
func (s *WhitelistService) AddCleanPattern(pattern string) ([]string, error) {
	trimmed := strings.TrimSpace(pattern)
	if trimmed == "" {
		return nil, fmt.Errorf("pattern cannot be empty")
	}
	cfg, err := s.Load()
	if err != nil {
		return nil, err
	}
	next := append(cfg.CleanPatterns, trimmed)
	return s.SaveCleanPatterns(next)
}

// RemoveCleanPattern removes a pattern from ~/.config/mole/whitelist.
func (s *WhitelistService) RemoveCleanPattern(pattern string) ([]string, error) {
	trimmed := strings.TrimSpace(pattern)
	cfg, err := s.Load()
	if err != nil {
		return nil, err
	}
	next := make([]string, 0, len(cfg.CleanPatterns))
	for _, p := range cfg.CleanPatterns {
		if p != trimmed {
			next = append(next, p)
		}
	}
	return s.SaveCleanPatterns(next)
}

// SavePurgePaths atomically replaces ~/.config/mole/purge_paths.
func (s *WhitelistService) SavePurgePaths(paths []string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dedup := dedupePatterns(paths)
	header := "# Mole Purge Paths - Directories to scan for project build artifacts\n# Managed by Aera / Mole CLI (shared)."
	target := filepath.Join(s.configDir, "purge_paths")
	if err := atomicWriteLineFile(target, header, dedup); err != nil {
		return nil, err
	}
	return dedup, nil
}

func readLineFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		out = append(out, trimmed)
	}
	return out, nil
}

func dedupePatterns(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	return out
}

func atomicWriteLineFile(target, header string, lines []string) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n")
	if len(lines) > 0 {
		b.WriteString("\n")
		for _, line := range lines {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	tmp, err := os.CreateTemp(dir, ".aera-cfg-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.WriteString(b.String()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
