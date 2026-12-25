package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// LogEntry represents one structured line streamed to Aera's Live Log Drawer.
type LogEntry struct {
	Timestamp string `json:"timestamp"`
	TaskID    string `json:"task_id"`
	Module    string `json:"module"`
	Level     string `json:"level"` // "info" | "warn" | "error" | "success" | "stdout"
	Message   string `json:"message"`
}

// BridgeEvent represents one NDJSON record emitted by a bridge script on stdout.
type BridgeEvent struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// RunOptions controls a single bridge execution.
type RunOptions struct {
	TaskID   string
	Module   string
	Script   string // script filename inside bridge/, e.g. "clean_bridge.sh"
	Args     []string
	Env      []string
	Timeout  time.Duration
	OnEvent  func(BridgeEvent)
	OnLog    func(LogEntry)
}

// Runner resolves Mole's engine root and bridge directory and runs bounded shell bridges.
type Runner struct {
	MoleRoot  string
	BridgeDir string

	activeMu    sync.Mutex
	activePGIDs map[int]struct{}
}

func (r *Runner) trackPGID(pgid int) {
	if pgid <= 0 {
		return
	}
	r.activeMu.Lock()
	if r.activePGIDs == nil {
		r.activePGIDs = make(map[int]struct{})
	}
	r.activePGIDs[pgid] = struct{}{}
	r.activeMu.Unlock()
}

func (r *Runner) untrackPGID(pgid int) {
	if pgid <= 0 {
		return
	}
	r.activeMu.Lock()
	delete(r.activePGIDs, pgid)
	r.activeMu.Unlock()
}

// KillAllImmediate sends SIGKILL immediately to every running bridge process group.
// Called on app shutdown so Cmd+Q / close never hangs waiting on nested find/du subshells.
func (r *Runner) KillAllImmediate() {
	r.activeMu.Lock()
	pgids := make([]int, 0, len(r.activePGIDs))
	for pgid := range r.activePGIDs {
		pgids = append(pgids, pgid)
	}
	r.activeMu.Unlock()

	for _, pgid := range pgids {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
}

// NewAuto discovers the Mole core root and desktop bridge directory across dev,
// test, and packaged Aera.app bundle layouts.
func NewAuto() (*Runner, error) {
	moleRoot, bridgeDir, err := discoverPaths()
	if err != nil {
		return nil, err
	}
	return &Runner{
		MoleRoot:  moleRoot,
		BridgeDir: bridgeDir,
	}, nil
}

func discoverPaths() (string, string, error) {
	// 1. Explicit environment overrides (used by tests & custom setups).
	envMole := os.Getenv("AERA_MOLE_ROOT")
	envBridge := os.Getenv("AERA_BRIDGE_DIR")
	if envMole != "" && envBridge != "" {
		return envMole, envBridge, nil
	}

	// 2. Packaged Aera.app/Contents/Resources/mole & bridge.
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		resDir := filepath.Clean(filepath.Join(exeDir, "..", "Resources"))
		bundledMole := filepath.Join(resDir, "mole")
		bundledBridge := filepath.Join(resDir, "bridge")
		if isMoleRoot(bundledMole) && isDir(bundledBridge) {
			return bundledMole, bundledBridge, nil
		}
	}

	// 3. Monorepo dev/test layout walking upwards from CWD and executable.
	searchStarts := []string{}
	if wd, err := os.Getwd(); err == nil {
		searchStarts = append(searchStarts, wd)
	}
	if exe, err := os.Executable(); err == nil {
		searchStarts = append(searchStarts, filepath.Dir(exe))
	}

	for _, start := range searchStarts {
		cur := start
		for i := 0; i < 6; i++ {
			if isMoleRoot(cur) {
				b := filepath.Join(cur, "desktop", "bridge")
				if isDir(b) {
					return cur, b, nil
				}
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}

	return "", "", fmt.Errorf("could not locate Mole core engine and bridge directory")
}

func isMoleRoot(dir string) bool {
	if !isDir(dir) {
		return false
	}
	_, err1 := os.Stat(filepath.Join(dir, "bin", "clean.sh"))
	_, err2 := os.Stat(filepath.Join(dir, "lib", "core", "common.sh"))
	return err1 == nil && err2 == nil
}

func isDir(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// Run executes a bridge script in its own process group, streaming NDJSON events
// and raw logs until completion, timeout, or context cancellation.
func (r *Runner) Run(ctx context.Context, opts RunOptions) error {
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}

	scriptPath := filepath.Join(r.BridgeDir, opts.Script)
	if _, err := os.Stat(scriptPath); err != nil {
		return fmt.Errorf("bridge script missing (%s): %w", scriptPath, err)
	}

	args := append([]string{scriptPath}, opts.Args...)
	cmd := exec.Command("/bin/bash", args...)
	cmd.Dir = r.MoleRoot
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	// Build a clean environment with standard macOS system paths guaranteed.
	env := os.Environ()
	env = append(env,
		"AERA_MOLE_ROOT="+r.MoleRoot,
		"AERA_BRIDGE_DIR="+r.BridgeDir,
		"TERM=dumb",
		"NO_COLOR=1",
	)
	env = append(env, opts.Env...)
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	pgid := cmd.Process.Pid
	r.trackPGID(pgid)
	defer r.untrackPGID(pgid)

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			// Terminate the entire process group so nested find/du/subshells exit cleanly.
			_ = syscall.Kill(-pgid, syscall.SIGTERM)
			timer := time.NewTimer(200 * time.Millisecond)
			select {
			case <-timer.C:
				_ = syscall.Kill(-pgid, syscall.SIGKILL)
			case <-done:
				timer.Stop()
			}
		case <-done:
		}
	}()

	var wg sync.WaitGroup
	emitLog := func(level, msg string) {
		if opts.OnLog == nil {
			return
		}
		trimmed := strings.TrimSpace(msg)
		if trimmed == "" {
			return
		}
		opts.OnLog(LogEntry{
			Timestamp: time.Now().Format("15:04:05"),
			TaskID:    opts.TaskID,
			Module:    opts.Module,
			Level:     level,
			Message:   trimmed,
		})
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if strings.HasPrefix(trimmed, "{") {
				var ev BridgeEvent
				if err := json.Unmarshal([]byte(trimmed), &ev); err == nil && ev.Type != "" {
					if ev.Type == "log" {
						var logPayload struct {
							Level   string `json:"level"`
							Message string `json:"message"`
						}
						if json.Unmarshal(ev.Data, &logPayload) == nil {
							lvl := logPayload.Level
							if lvl == "" {
								lvl = "info"
							}
							emitLog(lvl, logPayload.Message)
							continue
						}
					}
					if opts.OnEvent != nil {
						opts.OnEvent(ev)
					}
					continue
				}
			}
			emitLog("stdout", line)
		}
	}()

	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			emitLog("warn", sc.Text())
		}
	}()

	wg.Wait()
	waitErr := cmd.Wait()
	close(done)

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return fmt.Errorf("bridge %s exited with status %d", opts.Script, exitErr.ExitCode())
		}
		return waitErr
	}
	return nil
}
