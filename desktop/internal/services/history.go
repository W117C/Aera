package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/runner"
)

// HistoryActions holds per-session action breakdown counters.
type HistoryActions struct {
	Removed int `json:"removed"`
	Trashed int `json:"trashed"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
	Rebuilt int `json:"rebuilt"`
	Other   int `json:"other"`
}

// HistorySession represents one recorded Mole / Aera command run.
type HistorySession struct {
	Command        string         `json:"command"`
	RunID          string         `json:"run_id"`
	Attribution    string         `json:"attribution"`
	StartedAt      string         `json:"started_at"`
	EndedAt        string         `json:"ended_at"`
	Items          int            `json:"items"`
	Size           string         `json:"size"`
	OperationCount int            `json:"operation_count"`
	FailedTasks    int            `json:"failed_tasks"`
	Actions        HistoryActions `json:"actions"`
}

// HistoryDeletion represents one audited file removal/trash row from deletions.log.
type HistoryDeletion struct {
	Timestamp string `json:"timestamp"`
	Mode      string `json:"mode"`
	Status    string `json:"status"`
	SizeKB    *int64 `json:"size_kb"`
	Path      string `json:"path"`
}

// HistoryLogs records the underlying Mole audit log file paths.
type HistoryLogs struct {
	Operations string `json:"operations"`
	Deletions  string `json:"deletions"`
}

// HistoryResult matches `bin/history.sh --json` output.
type HistoryResult struct {
	Logs      HistoryLogs       `json:"logs"`
	Limit     int               `json:"limit"`
	Sessions  []HistorySession  `json:"sessions"`
	Deletions []HistoryDeletion `json:"deletions"`
}

// HistoryService reads shared Mole + Aera operation logs with file-mtime caching (0.05ms warm hits).
type HistoryService struct {
	runner   *runner.Runner
	mu       sync.RWMutex
	cacheKey string
	cached   *HistoryResult
}

func NewHistoryService(r *runner.Runner) *HistoryService {
	return &HistoryService{runner: r}
}

func historyLogFingerprint(limit int) string {
	home, _ := os.UserHomeDir()
	opsStat, _ := os.Stat(filepath.Join(home, ".config", "mole", "operations.log"))
	delStat, _ := os.Stat(filepath.Join(home, ".config", "mole", "deletions.log"))
	var om, osz, dm, dsz int64
	if opsStat != nil {
		om, osz = opsStat.ModTime().UnixNano(), opsStat.Size()
	}
	if delStat != nil {
		dm, dsz = delStat.ModTime().UnixNano(), delStat.Size()
	}
	return fmt.Sprintf("%d:%d:%d:%d:%d", limit, om, osz, dm, dsz)
}

func (s *HistoryService) Load(ctx context.Context, limit int) (HistoryResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	fp := historyLogFingerprint(limit)
	s.mu.RLock()
	if s.cached != nil && s.cacheKey == fp {
		out := *s.cached
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	script := filepath.Join(s.runner.MoleRoot, "bin", "history.sh")
	cmd := exec.CommandContext(ctx, "/bin/bash", script, "--json", "--limit", strconv.Itoa(limit))
	cmd.Dir = s.runner.MoleRoot
	cmd.Env = append(os.Environ(), "TERM=dumb", "NO_COLOR=1")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return HistoryResult{}, fmt.Errorf("history load failed: %w (%s)", err, stderr.String())
	}

	var res HistoryResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return HistoryResult{}, fmt.Errorf("parse history json: %w", err)
	}
	if res.Sessions == nil {
		res.Sessions = []HistorySession{}
	}
	if res.Deletions == nil {
		res.Deletions = []HistoryDeletion{}
	}
	s.mu.Lock()
	cp := res
	s.cacheKey = fp
	s.cached = &cp
	s.mu.Unlock()
	return res, nil
}
