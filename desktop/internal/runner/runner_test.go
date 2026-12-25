package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunnerStreamsEventsAndLogs(t *testing.T) {
	tmp := t.TempDir()
	script := filepath.Join(tmp, "echo_bridge.sh")
	body := `#!/bin/bash
printf '{"type":"progress","data":{"pct":50}}\n'
printf '{"type":"log","data":{"level":"info","message":"scanning caches"}}\n'
echo "plain stdout line"
echo "stderr notice" >&2
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	r := &Runner{MoleRoot: tmp, BridgeDir: tmp}
	var events []BridgeEvent
	var logs []LogEntry

	err := r.Run(context.Background(), RunOptions{
		TaskID: "t1",
		Module: "clean",
		Script: "echo_bridge.sh",
		OnEvent: func(ev BridgeEvent) {
			events = append(events, ev)
		},
		OnLog: func(l LogEntry) {
			logs = append(logs, l)
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(events) != 1 || events[0].Type != "progress" {
		t.Fatalf("expected 1 progress event, got %+v", events)
	}
	var payload struct {
		Pct int `json:"pct"`
	}
	if err := json.Unmarshal(events[0].Data, &payload); err != nil || payload.Pct != 50 {
		t.Fatalf("unexpected payload: %s", string(events[0].Data))
	}
	if len(logs) < 3 {
		t.Fatalf("expected >= 3 log lines, got %+v", logs)
	}
}

func TestRunnerCancelsProcessGroup(t *testing.T) {
	tmp := t.TempDir()
	script := filepath.Join(tmp, "sleep_bridge.sh")
	body := `#!/bin/bash
sleep 15
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	r := &Runner{MoleRoot: tmp, BridgeDir: tmp}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := r.Run(ctx, RunOptions{
		TaskID: "t-cancel",
		Module: "clean",
		Script: "sleep_bridge.sh",
	})
	if err == nil {
		t.Fatalf("expected context deadline error")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("cancellation took too long: %v", time.Since(start))
	}
}
