package services

import (
	"context"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tw93/mole/pkg/statuscore"
)

// StatusService runs a single warm Mole status collector in-process with adaptive cadence
// ("monitor" 1s live stream, "home" 3s calm refresh, "idle" paused) so route switches never
// reset Disk/Network delta baselines and idle tabs consume 0% CPU.
type StatusService struct {
	hub        *Hub
	mu         sync.RWMutex
	collectMu  sync.Mutex
	collector  *statuscore.Collector
	lastFullAt time.Time
	parent     context.Context
	latest     *statuscore.StreamUpdate
	cancel     context.CancelFunc
	mode       string
	onUpdate   func(statuscore.StreamUpdate)
}

func NewStatusService(hub *Hub) *StatusService {
	return &StatusService{
		hub:       hub,
		collector: statuscore.NewDefaultCollector(),
		mode:      "idle",
	}
}

func (s *StatusService) SetOnUpdate(fn func(statuscore.StreamUpdate)) {
	s.mu.Lock()
	s.onUpdate = fn
	s.mu.Unlock()
}

// Start saves the lifecycle context and starts in smooth "home" cadence.
func (s *StatusService) Start(parent context.Context) {
	s.mu.Lock()
	s.parent = parent
	s.mu.Unlock()
	s.SetMode("home")
}

// SetMode adjusts the telemetry polling interval on the fly:
//   - "monitor": 1.0s live stream (when viewing System Status)
//   - "menubar": 3.0s lightweight stream
//   - "home":    3.0s smooth background refresh (keeps Health Score & bottom telemetry strip alive)
//   - "idle":    paused (0% background CPU when on other tabs or window hidden)
func (s *StatusService) SetMode(mode string) {
	var interval time.Duration
	switch mode {
	case "monitor":
		interval = 1000 * time.Millisecond
	case "menubar":
		interval = 3 * time.Second
	case "home":
		interval = 3 * time.Second
	default:
		mode = "idle"
		interval = 0
	}

	s.mu.Lock()
	if s.mode == mode && (mode == "idle" || s.cancel != nil) {
		s.mu.Unlock()
		return
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.mode = mode
	parent := s.parent
	if parent == nil || interval == 0 {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.mu.Unlock()

	go s.runWarmLoop(ctx, interval, mode == "monitor")
}

func (s *StatusService) runWarmLoop(ctx context.Context, interval time.Duration, includeProcs bool) {
	firstTick := true
	for {
		if ctx.Err() != nil {
			return
		}
		// Cold-start optimization: emit an ultra-fast CollectFast (~12ms, zero system_profiler)
		// on the very first tick so the Home window renders instantaneously without CPU/lock stall,
		// then perform the heavier full enrichment once the UI has settled!
		s.mu.RLock()
		isCold := s.latest == nil
		s.mu.RUnlock()

		var upd statuscore.StreamUpdate
		if firstTick && isCold {
			upd = s.sampleFastOnly()
		} else {
			upd = s.sampleOnce(includeProcs)
		}
		firstTick = false

		if !upd.Snapshot.CollectedAt.IsZero() {
			s.mu.Lock()
			cp := upd
			s.latest = &cp
			cb := s.onUpdate
			s.mu.Unlock()
			s.hub.Emit("aera:status", upd)
			if cb != nil {
				cb(upd)
			}
		}

		wait := interval
		if isCold {
			// Let initial window fade-in finish smoothly before running system_profiler enrichment.
			wait = 900 * time.Millisecond
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *StatusService) sampleFastOnly() statuscore.StreamUpdate {
	s.collectMu.Lock()
	defer s.collectMu.Unlock()
	snap, err := s.collector.CollectFast()
	upd := statuscore.StreamUpdate{
		Snapshot:  snap,
		Diagnosis: statuscore.DiagnosisLine(snap),
	}
	if err != nil {
		upd.Error = err.Error()
	}
	return upd
}

func (s *StatusService) sampleOnce(includeProcs bool) statuscore.StreamUpdate {
	s.collectMu.Lock()
	defer s.collectMu.Unlock()

	needFull := s.lastFullAt.IsZero() || time.Since(s.lastFullAt) >= 25*time.Second
	var (
		snap statuscore.MetricsSnapshot
		err  error
	)
	if needFull {
		snap, err = s.collector.Collect()
		if err == nil {
			s.lastFullAt = time.Now()
		}
	} else if includeProcs {
		snap, err = s.collector.CollectProcesses()
	} else {
		snap, err = s.collector.CollectFast()
	}
	upd := statuscore.StreamUpdate{
		Snapshot:  snap,
		Diagnosis: statuscore.DiagnosisLine(snap),
	}
	if err != nil {
		upd.Error = err.Error()
	}
	return upd
}

func (s *StatusService) Stop() {
	s.mu.Lock()
	fn := s.cancel
	s.cancel = nil
	s.mode = "idle"
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Latest returns the most recent snapshot if fresh (<1.5s), or triggers a fast warm sample.
func (s *StatusService) Latest() (statuscore.StreamUpdate, error) {
	s.mu.RLock()
	if s.latest != nil && time.Since(s.latest.Snapshot.CollectedAt) < 1500*time.Millisecond {
		cp := *s.latest
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	upd := s.sampleOnce(true)
	if !upd.Snapshot.CollectedAt.IsZero() {
		s.mu.Lock()
		cp := upd
		s.latest = &cp
		s.mu.Unlock()
	}
	return upd, nil
}

// GetProcessDetails returns top processes sorted by "cpu" or "memory" on demand (~8ms),
// avoiding extra continuous polling overhead when the user isn't inspecting process details.
func (s *StatusService) GetProcessDetails(parent context.Context, sortBy string, limit int) ([]statuscore.ProcessInfo, error) {
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	tctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()

	raw, err := exec.CommandContext(tctx, "/bin/ps", "-Aceo", "pid=,ppid=,pcpu=,rss=,comm=").Output()
	if err != nil {
		return nil, err
	}

	var totalRAM uint64
	s.mu.RLock()
	if s.latest != nil {
		totalRAM = s.latest.Snapshot.Memory.Total
	}
	s.mu.RUnlock()

	lines := strings.Split(string(raw), "\n")
	procs := make([]statuscore.ProcessInfo, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		fields := strings.Fields(ln)
		if len(fields) < 5 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, _ := strconv.Atoi(fields[1])
		cpuVal, err2 := strconv.ParseFloat(fields[2], 64)
		rssKB, err3 := strconv.ParseUint(fields[3], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		cmd := strings.Join(fields[4:], " ")
		name := filepath.Base(cmd)
		memBytes := rssKB * 1024
		memPct := 0.0
		if totalRAM > 0 {
			memPct = (float64(memBytes) / float64(totalRAM)) * 100
		}
		procs = append(procs, statuscore.ProcessInfo{
			PID:         pid,
			PPID:        ppid,
			Name:        name,
			Command:     cmd,
			CPU:         cpuVal,
			Memory:      memPct,
			MemoryBytes: memBytes,
		})
	}

	if sortBy == "memory" {
		sort.Slice(procs, func(i, j int) bool {
			if procs[i].MemoryBytes != procs[j].MemoryBytes {
				return procs[i].MemoryBytes > procs[j].MemoryBytes
			}
			return procs[i].CPU > procs[j].CPU
		})
	} else {
		sort.Slice(procs, func(i, j int) bool {
			if procs[i].CPU != procs[j].CPU {
				return procs[i].CPU > procs[j].CPU
			}
			return procs[i].MemoryBytes > procs[j].MemoryBytes
		})
	}

	if len(procs) > limit {
		procs = procs[:limit]
	}
	return procs, nil
}
