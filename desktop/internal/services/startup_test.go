package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseDisabledOverridesOutput(t *testing.T) {
	sample := `disabled services = {
		"com.google.GoogleUpdater.wake" => enabled
		"io.cumora.daemon" => disabled
		"com.example.legacy" => true
		"com.example.active" => false
	}`
	m := parseDisabledOverridesOutput(sample)
	if m["com.google.GoogleUpdater.wake"] {
		t.Fatalf("expected GoogleUpdater enabled")
	}
	if !m["io.cumora.daemon"] {
		t.Fatalf("expected io.cumora.daemon disabled")
	}
	if !m["com.example.legacy"] {
		t.Fatalf("expected legacy true -> disabled")
	}
	if m["com.example.active"] {
		t.Fatalf("expected active false -> enabled")
	}
}

func TestAggregateTreeMetrics(t *testing.T) {
	procs := map[int]procMetric{
		100: {pid: 100, ppid: 1, rss: 10 << 20, cpu: 1.5},
		101: {pid: 101, ppid: 100, rss: 40 << 20, cpu: 3.0},
		102: {pid: 102, ppid: 101, rss: 25 << 20, cpu: 0.5},
		200: {pid: 200, ppid: 1, rss: 99 << 20, cpu: 9.0},
	}
	children := map[int][]int{
		100: {101},
		101: {102},
	}
	mem, cpu, cnt := aggregateTreeMetrics(100, procs, children)
	if cnt != 3 {
		t.Fatalf("expected 3 processes in tree, got %d", cnt)
	}
	if mem != (75 << 20) {
		t.Fatalf("expected 75MB total RSS, got %d", mem)
	}
	if cpu != 5.0 {
		t.Fatalf("expected 5.0 CPU, got %.1f", cpu)
	}
}

func TestScanFromDirsDetectsZombiesAndRunning(t *testing.T) {
	tmp := t.TempDir()
	// 1. Empty shell plist (like uninstalled Citro Labs leftover)
	emptyPlist := filepath.Join(tmp, "com.citrolabs.keystone.agent.plist")
	_ = os.WriteFile(emptyPlist, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict/></plist>`), 0o644)

	// 2. Missing binary plist (uninstalled app zombie)
	missingPlist := filepath.Join(tmp, "com.example.ghost.plist")
	_ = os.WriteFile(missingPlist, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>com.example.ghost</string>
  <key>ProgramArguments</key><array><string>/nonexistent/bin/ghost</string></array>
  <key>KeepAlive</key><true/>
</dict></plist>`), 0o644)

	// 3. Valid running agent
	validExe := filepath.Join(tmp, "agent-bin")
	_ = os.WriteFile(validExe, []byte("#!/bin/sh\n"), 0o755)
	validPlist := filepath.Join(tmp, "io.demo.worker.plist")
	_ = os.WriteFile(validPlist, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>io.demo.worker</string>
  <key>ProgramArguments</key><array><string>`+validExe+`</string></array>
  <key>KeepAlive</key><true/>
  <key>RunAtLoad</key><true/>
</dict></plist>`), 0o644)

	svc := NewStartupService(NewHub(nil))
	jobs := map[string]launchJobInfo{"io.demo.worker": {pid: 555}}
	procs := map[int]procMetric{555: {pid: 555, ppid: 1, rss: 48 << 20, cpu: 2.2}}
	items := svc.scanFromDirs(
		context.Background(),
		[]startupDirSpec{{dir: tmp, scope: "user_agent", needSudo: false}},
		jobs,
		map[string]bool{},
		map[string]bool{},
		procs,
		map[int][]int{},
		map[string]installedAppRef{},
	)

	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d: %+v", len(items), items)
	}
	byLabel := make(map[string]StartupItem, len(items))
	for _, it := range items {
		byLabel[it.Label] = it
	}

	if !byLabel["com.citrolabs.keystone.agent"].IsZombie || !byLabel["com.citrolabs.keystone.agent"].CanTrash {
		t.Errorf("empty shell plist should be trashable zombie: %+v", byLabel["com.citrolabs.keystone.agent"])
	}
	if !byLabel["com.example.ghost"].IsZombie || !byLabel["com.example.ghost"].CanTrash {
		t.Errorf("missing executable plist should be trashable zombie: %+v", byLabel["com.example.ghost"])
	}
	worker := byLabel["io.demo.worker"]
	if worker.IsZombie || !worker.Running || !worker.Enabled || worker.MemoryBytes != (48<<20) || worker.Trigger != "keep_alive" {
		t.Errorf("valid running worker mismatch: %+v", worker)
	}
}

func TestStartupProtectsLoadedAndExternalJobs(t *testing.T) {
	dir := t.TempDir()
	for label, target := range map[string]string{
		"io.sample.loaded":  "/Applications/Gone.app/agent",
		"io.sample.offline": "/Volumes/OfflineDisk/bin/agent",
	} {
		data := "<plist><dict><key>Label</key><string>" + label + "</string><key>Program</key><string>" + target + "</string></dict></plist>"
		if err := os.WriteFile(filepath.Join(dir, label+".plist"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewStartupService(NewHub(nil))
	for _, jobs := range []map[string]launchJobInfo{nil, {"io.sample.loaded": {}}} {
		items := svc.scanFromDirs(context.Background(), []startupDirSpec{{dir: dir, scope: "user_agent"}}, jobs, nil, nil, nil, nil, nil)
		if len(items) != 2 {
			t.Fatalf("expected both agents, got %d", len(items))
		}
		for _, item := range items {
			if item.Executable == "" || item.IsZombie || item.CanTrash {
				t.Errorf("uncertain agent %s must be retained, got %+v", item.Label, item)
			}
		}
	}
}

func TestTrashZombieRefusesChangedProgram(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "io.example.worker.plist")
	current := "<plist><dict><key>Label</key><string>io.example.worker</string><key>Program</key><string>/bin/echo</string></dict></plist>"
	if err := os.WriteFile(path, []byte(current), 0o600); err != nil {
		t.Fatal(err)
	}
	old := StartupItem{Label: "io.example.worker", PlistPath: path, Executable: "/missing", IsZombie: true}
	if _, err := NewStartupService(NewHub(nil)).TrashZombie(context.Background(), old); err == nil {
		t.Fatal("accepted a changed startup item")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != current {
		t.Fatalf("startup config modified: %v", err)
	}
}
