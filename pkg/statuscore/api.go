// Modified 2026 by W117C for Aera (https://github.com/W117C/Aera):
// Extracted upstream Mole cmd/status into reusable package statuscore (GPL-3.0).

package statuscore

import (
	"context"
	"time"
)

// StreamUpdate carries one live telemetry snapshot plus a human-readable diagnosis line.
type StreamUpdate struct {
	Snapshot  MetricsSnapshot `json:"snapshot"`
	Diagnosis string          `json:"diagnosis"`
	Error     string          `json:"error,omitempty"`
}

// NewDefaultCollector creates a warm Collector using Mole's default process alert thresholds.
func NewDefaultCollector() *Collector {
	return NewCollector(ProcessWatchOptions{
		Enabled:      true,
		CPUThreshold: 100,
		Window:       5 * time.Minute,
	})
}

// DiagnosisLine summarizes the primary system bottleneck (if any) for a snapshot.
func DiagnosisLine(m MetricsSnapshot) string {
	return statusDiagnosisLine(m)
}

// CollectOnce gathers a single full telemetry snapshot suitable for Smart Scan.
func CollectOnce() (StreamUpdate, error) {
	c := NewDefaultCollector()
	snap, err := c.Collect()
	upd := StreamUpdate{
		Snapshot:  snap,
		Diagnosis: statusDiagnosisLine(snap),
	}
	if err != nil {
		upd.Error = err.Error()
	}
	return upd, err
}

// StartStream continuously collects hardware and process metrics on a warm Collector,
// pushing updates until ctx is canceled. The first fast snapshot is emitted immediately,
// followed right away by a full snapshot, then ticking at interval.
func StartStream(ctx context.Context, interval time.Duration, onUpdate func(StreamUpdate)) {
	if interval <= 0 {
		interval = time.Second
	}
	collector := NewDefaultCollector()
	var schedule collectionSchedule

	for {
		if ctx.Err() != nil {
			return
		}
		result := collector.collectMode(schedule.nextMode(time.Now()))
		delay := schedule.recordCompletion(result, interval)

		if !result.data.CollectedAt.IsZero() && onUpdate != nil {
			upd := StreamUpdate{
				Snapshot:  result.data,
				Diagnosis: statusDiagnosisLine(result.data),
			}
			if result.err != nil {
				upd.Error = result.err.Error()
			}
			onUpdate(upd)
		}

		if delay <= 0 {
			continue
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
