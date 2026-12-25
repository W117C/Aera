//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore
#include <stdlib.h>
#include "bridge_darwin.h"
*/
import "C"

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/aera-app/aera/desktop/internal/hwdetail"
	"github.com/aera-app/aera/desktop/internal/macos"
	"github.com/aera-app/aera/desktop/internal/prefs"
	"github.com/tw93/mole/pkg/statuscore"
)

type popoverProcDTO struct {
	Name   string  `json:"name"`
	Mem    string  `json:"mem"`
	CPU    string  `json:"cpu"`
	CPUNum float64 `json:"cpu_num"`
}

type detailRowDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Copy  string `json:"copy,omitempty"`
}

type popoverSnapshotDTO struct {
	HealthScore     int                       `json:"health_score"`
	HealthLabel     string                    `json:"health_label"`
	HWSummary       string                    `json:"hw_summary"`
	CPUTag          string                    `json:"cpu_tag"`
	CPUPct          string                    `json:"cpu_pct"`
	CPUFooter       string                    `json:"cpu_footer"`
	PCoreCount      int                       `json:"p_core_count"`
	PerCore         []float64                 `json:"per_core"`
	GPUTag          string                    `json:"gpu_tag"`
	GPUPct          string                    `json:"gpu_pct"`
	GPUFooter       string                    `json:"gpu_footer"`
	GPUHistory      []float64                 `json:"gpu_history"`
	MemTag          string                    `json:"mem_tag"`
	MemPressure     string                    `json:"mem_pressure"`
	MemPct          string                    `json:"mem_pct"`
	MemFooter       string                    `json:"mem_footer"`
	MemHistory      []float64                 `json:"mem_history"`
	DiskTotal       string                    `json:"disk_total"`
	DiskFree        string                    `json:"disk_free"`
	DiskRatio       float64                   `json:"disk_ratio"`
	DiskFooter      string                    `json:"disk_footer"`
	NetTag          string                    `json:"net_tag"`
	NetDown         string                    `json:"net_down"`
	NetFooter       string                    `json:"net_footer"`
	NetHistory      []float64                 `json:"net_history"`
	FanTag          string                    `json:"fan_tag"`
	FanRPM          string                    `json:"fan_rpm"`
	FanRatio        float64                   `json:"fan_ratio"`
	FanFooter       string                    `json:"fan_footer"`
	BatTitle        string                    `json:"bat_title"`
	BatHealth       string                    `json:"bat_health"`
	BatBig          string                    `json:"bat_big"`
	BatStatus       string                    `json:"bat_status"`
	BatRatio        float64                   `json:"bat_ratio"`
	BTLabel         string                    `json:"bt_label"`
	BTRatio         float64                   `json:"bt_ratio"`
	ProcSortLabel   string                    `json:"proc_sort_label"`
	Procs           []popoverProcDTO          `json:"procs"`
	StatCleaned     string                    `json:"stat_cleaned"`
	StatUninstalled string                    `json:"stat_uninstalled"`
	StatOptimized   string                    `json:"stat_optimized"`
	Details         map[string][]detailRowDTO `json:"details"`
}

type menuState struct {
	mu          sync.Mutex
	store       *prefs.Store
	collector   *statuscore.Collector
	lastFullAt  time.Time
	showMetrics bool
	popoverOpen bool
	procSort    string // "memory" | "cpu"
	gpuHist     []float64
	memHist     []float64
	netHist     []float64
	caffCmd     *exec.Cmd
	wakeCh      chan struct{}
}

var state = &menuState{
	store:     prefs.NewStore(""),
	collector: statuscore.NewDefaultCollector(),
	procSort:  "memory",
	wakeCh:    make(chan struct{}, 4),
}

func (s *menuState) wake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

//export goOnPopoverVisibilityChanged
func goOnPopoverVisibilityChanged(open C.int) {
	state.mu.Lock()
	state.popoverOpen = (open != 0)
	isOpen := state.popoverOpen
	state.mu.Unlock()
	if isOpen {
		state.wake()
	} else {
		go debug.FreeOSMemory()
	}
}

//export goOnAction
func goOnAction(actionC *C.char) {
	act := C.GoString(actionC)
	switch act {
	case "open_main":
		_ = macos.LaunchMainApp("home")
	case "open_clean":
		_ = macos.LaunchMainApp("clean")
	case "toggle_proc_sort":
		state.mu.Lock()
		if state.procSort == "memory" {
			state.procSort = "cpu"
		} else {
			state.procSort = "memory"
		}
		state.mu.Unlock()
		state.wake()
	case "toggle_caffeinate":
		state.toggleCaffeinate()
	case "quit":
		state.stopCaffeinate()
		p := state.store.Load()
		p.MenuBarEnabled = false
		_, _ = state.store.Save(p)
		os.Exit(0)
	}
}

func (s *menuState) toggleCaffeinate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.caffCmd != nil && s.caffCmd.Process != nil {
		_ = s.caffCmd.Process.Kill()
		_ = s.caffCmd.Wait()
		s.caffCmd = nil
		C.aeraMenuSetCaffeinateState(0)
		return
	}
	cmd := exec.Command("/usr/bin/caffeinate", "-d", "-i")
	if err := cmd.Start(); err == nil {
		s.caffCmd = cmd
		C.aeraMenuSetCaffeinateState(1)
	}
}

func (s *menuState) stopCaffeinate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.caffCmd != nil && s.caffCmd.Process != nil {
		_ = s.caffCmd.Process.Kill()
		_ = s.caffCmd.Wait()
		s.caffCmd = nil
	}
}

func main() {
	runtime.LockOSThread()
	// Ultra-compact Go heap (~10 MiB soft cap) so total AeraMenu phys_footprint stays ~14 MB!
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(10 << 20)

	lockFile, ok := acquireSingleInstanceLock()
	if !ok {
		return
	}
	defer func() {
		_ = lockFile.Close()
	}()

	initialPrefs := state.store.Load()
	state.showMetrics = initialPrefs.MenuBarShowMetrics

	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		for sig := range sigCh {
			if sig == syscall.SIGHUP {
				p := state.store.Load()
				state.mu.Lock()
				state.showMetrics = p.MenuBarShowMetrics
				sm := state.showMetrics
				state.mu.Unlock()
				if sm {
					C.aeraMenuSetShowMetrics(1)
				} else {
					C.aeraMenuSetShowMetrics(0)
				}
				state.wake()
			} else {
				state.stopCaffeinate()
				os.Exit(0)
			}
		}
	}()

	go runAdaptiveTelemetryLoop()

	smInt := C.int(0)
	if initialPrefs.MenuBarShowMetrics {
		smInt = 1
	}
	C.aeraMenuRunLoop(smInt)
}

func runAdaptiveTelemetryLoop() {
	for {
		state.mu.Lock()
		open := state.popoverOpen
		showMetrics := state.showMetrics
		sortBy := state.procSort
		state.mu.Unlock()

		if !open && !showMetrics {
			// True 0.0% CPU idle wait until user clicks the crescent icon or toggles showMetrics!
			<-state.wakeCh
			continue
		}

		collectAndPush(open, showMetrics, sortBy)

		wait := 10 * time.Second
		if open {
			wait = 1000 * time.Millisecond
		}
		timer := time.NewTimer(wait)
		select {
		case <-state.wakeCh:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func collectAndPush(popoverOpen, showMetrics bool, sortBy string) {
	// Reuse a single warm statuscore.Collector so CPU, Disk Read/Write, and Network Rx/Tx
	// compute real-time deltas every 1.0s instead of resetting to 0 on every tick!
	state.mu.Lock()
	col := state.collector
	needFull := state.lastFullAt.IsZero() || time.Since(state.lastFullAt) >= 20*time.Second
	state.mu.Unlock()

	var (
		snap statuscore.MetricsSnapshot
		err  error
	)
	if needFull {
		snap, err = col.Collect()
		if err == nil {
			state.mu.Lock()
			state.lastFullAt = time.Now()
			state.mu.Unlock()
		}
	} else if popoverOpen {
		snap, err = col.CollectProcesses()
	} else {
		snap, err = col.CollectFast()
	}
	if err != nil && snap.CollectedAt.IsZero() {
		return
	}

	if showMetrics {
		title := fmt.Sprintf(" %.0f%% · %.0f%%", snap.CPU.Usage, snap.Memory.UsedPercent)
		cStr := C.CString(title)
		C.aeraMenuUpdateBarTitle(cStr)
		C.free(unsafe.Pointer(cStr))
	} else {
		cStr := C.CString("")
		C.aeraMenuUpdateBarTitle(cStr)
		C.free(unsafe.Pointer(cStr))
	}

	if !popoverOpen {
		return
	}

	// Only touch native SMC / IOReport / NVMe / CoreWLAN / NetGeo when popover is open!
	hw := hwdetail.Default().Collect(true)
	dto := buildPopoverDTO(snap, hw, sortBy)
	raw, err := json.Marshal(dto)
	if err != nil {
		return
	}
	cJSON := C.CString(string(raw))
	C.aeraMenuApplySnapshotJSON(cJSON)
	C.free(unsafe.Pointer(cJSON))
}

func buildPopoverDTO(snap statuscore.MetricsSnapshot, hw hwdetail.HardwareDetail, sortBy string) popoverSnapshotDTO {
	gpuPct := hw.GPUUsagePct
	if gpuPct <= 0 && len(snap.GPU) > 0 {
		gpuPct = snap.GPU[0].Usage
	}

	state.mu.Lock()
	state.gpuHist = append(state.gpuHist, gpuPct)
	if len(state.gpuHist) > 36 {
		state.gpuHist = state.gpuHist[len(state.gpuHist)-36:]
	}
	gpuHistCopy := append([]float64(nil), state.gpuHist...)

	state.memHist = append(state.memHist, snap.Memory.UsedPercent)
	if len(state.memHist) > 36 {
		state.memHist = state.memHist[len(state.memHist)-36:]
	}
	memHistCopy := append([]float64(nil), state.memHist...)
	state.mu.Unlock()

	var primaryNet *statuscore.NetworkStatus
	for i := range snap.Network {
		if snap.Network[i].RxRateMBs > 0 || snap.Network[i].TxRateMBs > 0 {
			primaryNet = &snap.Network[i]
			break
		}
	}
	if primaryNet == nil {
		for i := range snap.Network {
			if snap.Network[i].Name == "en0" {
				primaryNet = &snap.Network[i]
				break
			}
		}
	}
	if primaryNet == nil && len(snap.Network) > 0 {
		primaryNet = &snap.Network[0]
	}

	rxRate := 0.0
	txRate := 0.0
	netName := "Wi-Fi"
	if primaryNet != nil {
		rxRate = primaryNet.RxRateMBs
		txRate = primaryNet.TxRateMBs
		if primaryNet.Name != "en0" && primaryNet.Name != "" && !hw.WiFiConnected {
			netName = primaryNet.Name
		}
	}

	state.mu.Lock()
	state.netHist = append(state.netHist, rxRate)
	if len(state.netHist) > 36 {
		state.netHist = state.netHist[len(state.netHist)-36:]
	}
	netHistCopy := append([]float64(nil), state.netHist...)
	state.mu.Unlock()

	var rootDisk *statuscore.DiskStatus
	for i := range snap.Disks {
		if snap.Disks[i].Mount == "/" || !snap.Disks[i].External {
			rootDisk = &snap.Disks[i]
			break
		}
	}
	if rootDisk == nil && len(snap.Disks) > 0 {
		rootDisk = &snap.Disks[0]
	}

	diskFree := "—"
	diskTotal := ""
	diskRatio := 0.0
	if rootDisk != nil && rootDisk.Total > 0 {
		freeBytes := uint64(0)
		if rootDisk.Total > rootDisk.Used {
			freeBytes = rootDisk.Total - rootDisk.Used
		}
		diskFree = formatDecimalBytes(freeBytes)
		diskTotal = formatDecimalBytes(rootDisk.Total)
		diskRatio = rootDisk.UsedPercent / 100.0
	}

	hLabel := "很好"
	if snap.HealthScore < 60 {
		hLabel = "告急"
	} else if snap.HealthScore < 80 {
		hLabel = "注意"
	}

	chipShort := strings.TrimPrefix(snap.Hardware.CPUModel, "Apple ")
	if chipShort == "" {
		chipShort = "Mac"
	}
	hwSummary := fmt.Sprintf("%s  ·  %s  ·  %s  ·  已运行 %s",
		chipShort, formatRAMBytes(snap.Memory.Total), snap.Hardware.OSVersion, snap.Uptime)

	// CPU
	cpuTemp := hw.CPUTempC
	if cpuTemp <= 0 {
		cpuTemp = snap.Thermal.CPUTemp
	}
	cpuPeak := hw.CPUPeakTempC
	if cpuPeak < cpuTemp {
		cpuPeak = cpuTemp
	}
	cpuTag := fmt.Sprintf("%d 核", snap.CPU.LogicalCPU)
	if cpuTemp > 0 {
		cpuTag = fmt.Sprintf("%.0f°C", cpuTemp)
	}
	cpuFooter := fmt.Sprintf("%d 核 · 负载 %.2f", snap.CPU.LogicalCPU, snap.CPU.Load1)
	if hw.PCoreFreqGHz > 0 {
		cpuFooter = fmt.Sprintf("%.2f GHz · %d 核", hw.PCoreFreqGHz, snap.CPU.LogicalCPU)
	}

	// GPU
	gpuTemp := hw.GPUTempC
	if gpuTemp <= 0 {
		gpuTemp = snap.Thermal.GPUTemp
	}
	gpuTag := "GPU"
	if gpuTemp > 0 {
		gpuTag = fmt.Sprintf("%.0f°C", gpuTemp)
	}
	gpuLoadLbl := "低负载"
	if gpuPct >= 70 {
		gpuLoadLbl = "高负载"
	} else if gpuPct >= 30 {
		gpuLoadLbl = "中负载"
	}
	gpuFooter := fmt.Sprintf("%s · %.2f W", gpuLoadLbl, hw.GPUPowerW)

	// Memory
	memTag := "压力正常"
	if snap.Memory.Pressure == "critical" {
		memTag = "压力告急"
	} else if snap.Memory.Pressure == "warn" {
		memTag = "压力偏高"
	}

	// Disk footer
	diskFooter := fmt.Sprintf("读 %s · 写 %s", formatRate(snap.DiskIO.ReadRate), formatRate(snap.DiskIO.WriteRate))
	if hw.NVMeAvailable && snap.DiskIO.ReadRate < 0.05 && snap.DiskIO.WriteRate < 0.05 {
		diskFooter = fmt.Sprintf("健康 %d%% · 写入 %.0f TB", hw.NVMeHealthPct, hw.NVMeWrittenTB)
	}

	// Network footer
	netFooter := fmt.Sprintf("上传 %s", formatRate(txRate))
	if hw.WiFiConnected {
		netFooter = fmt.Sprintf("上传 %s · %d dBm", formatRate(txRate), hw.WiFiRSSI)
	}

	// Fans & Thermals (Read-only)
	fanTag := "系统自动"
	fanRPM := "0 RPM"
	fanRatio := 0.0
	storageTemp := hw.StorageTempC
	if storageTemp <= 0 {
		storageTemp = hw.NVMeTempC
	}
	fanFooter := "由系统自动调节"
	if storageTemp > 0 || hw.WiFiTempC > 0 {
		parts := []string{}
		if storageTemp > 0 {
			parts = append(parts, fmt.Sprintf("存储 %.0f°C", storageTemp))
		}
		if hw.WiFiTempC > 0 {
			parts = append(parts, fmt.Sprintf("Wi-Fi %.0f°C", hw.WiFiTempC))
		}
		fanFooter = strings.Join(parts, " · ")
	}
	if len(hw.Fans) > 0 {
		f := hw.Fans[0]
		fanRPM = fmt.Sprintf("%.0f RPM", f.RPM)
		fanTag = fmt.Sprintf("转速 %.0f%%", f.SpeedPct)
		fanRatio = f.SpeedPct / 100.0
	}

	// Battery & Power
	batTitle := "电源与散热"
	batHealth := ""
	batBig := "桌面供电"
	batStatus := ""
	batRatio := 1.0
	sysW := hw.SystemPowerW
	if sysW <= 0 {
		sysW = snap.Thermal.SystemPower
	}
	batTemp := hw.BatteryTempC
	if batTemp <= 0 {
		batTemp = snap.Thermal.BatteryTemp
	}
	ratedW := hw.AdapterRatedW
	if ratedW <= 0 && snap.Thermal.AdapterPower > 0 {
		ratedW = int(snap.Thermal.AdapterPower)
	}
	if len(snap.Batteries) > 0 {
		b := snap.Batteries[0]
		cycles := b.CycleCount
		if cycles <= 0 {
			cycles = hw.BatteryCycleCount
		}
		batTitle = fmt.Sprintf("电池 · 循环 %d 次", cycles)
		capPct := b.Capacity
		if capPct <= 0 {
			capPct = int(hw.BatteryHealthPct)
		}
		if capPct > 0 {
			batHealth = fmt.Sprintf("健康 %d%%", capPct)
		}
		if ratedW > 0 {
			batBig = fmt.Sprintf("%.0f%%  ⚡%dW", b.Percent, ratedW)
		} else if sysW > 0 {
			batBig = fmt.Sprintf("%.0f%%  ⚡%.1fW", b.Percent, sysW)
		} else {
			batBig = fmt.Sprintf("%.0f%%", b.Percent)
		}
		st := "电池供电"
		if hw.ExternalConnected && !hw.IsCharging && !hw.FullyCharged {
			st = "已接电，未充电"
		} else {
			lowSt := strings.ToLower(b.Status)
			if strings.Contains(lowSt, "charg") && !strings.Contains(lowSt, "discharg") {
				st = "充电中"
			} else if strings.Contains(lowSt, "full") {
				st = "已充满"
			}
		}
		if sysW > 0 {
			st += fmt.Sprintf(" · 整机 %.1fW", sysW)
		}
		if batTemp > 0 {
			st += fmt.Sprintf(" · %.0f°C", batTemp)
		}
		batStatus = st
		batRatio = b.Percent / 100.0
	}

	btLabel := ""
	btRatio := 0.0
	for _, bt := range snap.Bluetooth {
		if bt.Connected && bt.Battery != "" {
			pctStr := strings.TrimSuffix(strings.TrimSpace(bt.Battery), "%")
			if v, err := strconv.ParseFloat(pctStr, 64); err == nil && v > 0 {
				btLabel = fmt.Sprintf("%.0f%%", v)
				btRatio = v / 100.0
				break
			}
		}
	}

	// Build rich click-to-inspect detail overlays for ALL 7 cards (matching user's 6 screenshots!)
	details := make(map[string][]detailRowDTO, 7)

	// 1. CPU Detail
	cpuTempStr := "—"
	if cpuTemp > 0 {
		cpuTempStr = fmt.Sprintf("%.0f°C · 最高 %.0f°C", cpuTemp, cpuPeak)
	}
	pFreqStr := "—"
	if hw.PCoreFreqGHz > 0 {
		pFreqStr = fmt.Sprintf("%.2f GHz", hw.PCoreFreqGHz)
	}
	eFreqStr := "—"
	if hw.ECoreFreqGHz > 0 {
		eFreqStr = fmt.Sprintf("%.2f GHz", hw.ECoreFreqGHz)
	}
	details["cpu"] = []detailRowDTO{
		{Key: "CPU 温度", Value: cpuTempStr},
		{Key: "性能核心频率", Value: pFreqStr},
		{Key: "能效核心频率", Value: eFreqStr},
		{Key: "平均负载", Value: fmt.Sprintf("%.2f · %.2f · %.2f", snap.CPU.Load1, snap.CPU.Load5, snap.CPU.Load15)},
	}

	// 2. GPU Detail
	gpuRows := []detailRowDTO{
		{Key: "GPU 功耗", Value: fmt.Sprintf("%.2f W", hw.GPUPowerW)},
		{Key: "GPU 使用率", Value: fmt.Sprintf("%.1f%%", gpuPct)},
	}
	if gpuTemp > 0 {
		gpuRows = append(gpuRows, detailRowDTO{Key: "GPU 温度", Value: fmt.Sprintf("%.0f°C", gpuTemp)})
	}
	if hw.GPUFreqMHz > 0 {
		gpuRows = append(gpuRows, detailRowDTO{Key: "GPU 频率", Value: fmt.Sprintf("%.0f MHz", hw.GPUFreqMHz)})
	}
	details["gpu"] = gpuRows

	// 3. Memory Detail
	details["memory"] = []detailRowDTO{
		{Key: "内存压力", Value: memTag},
		{Key: "已使用", Value: formatRAMBytes(snap.Memory.Used)},
		{Key: "文件缓存", Value: formatRAMBytes(snap.Memory.Cached)},
		{Key: "立即可用", Value: formatRAMBytes(snap.Memory.Available)},
		{Key: "交换内存", Value: formatRAMBytes(snap.Memory.SwapUsed)},
	}

	// 4. Disk / NVMe SMART Detail
	diskRows := []detailRowDTO{
		{Key: "废纸篓", Value: formatDecimalBytes(snap.TrashSize)},
		{Key: "读取速度", Value: formatRate(snap.DiskIO.ReadRate)},
		{Key: "写入速度", Value: formatRate(snap.DiskIO.WriteRate)},
	}
	if hw.NVMeAvailable {
		diskRows = append(diskRows,
			detailRowDTO{Key: "硬盘健康度", Value: fmt.Sprintf("%d%%", hw.NVMeHealthPct)},
			detailRowDTO{Key: "累计写入", Value: fmt.Sprintf("%.1f TB", hw.NVMeWrittenTB)},
			detailRowDTO{Key: "累计读取", Value: fmt.Sprintf("%.1f TB", hw.NVMeReadTB)},
		)
	}
	if storageTemp > 0 {
		diskRows = append(diskRows, detailRowDTO{Key: "存储温度", Value: fmt.Sprintf("%.0f °C", storageTemp)})
	}
	details["disk"] = diskRows

	// 5. Network & Wi-Fi Detail (with copyable IPv4, Public IP, Proxy!)
	localIP := hw.LocalIPv4
	if localIP == "" && primaryNet != nil {
		localIP = primaryNet.IP
	}
	netRows := []detailRowDTO{}
	if localIP != "" {
		netRows = append(netRows, detailRowDTO{Key: "IPv4", Value: localIP, Copy: localIP})
	}
	if hw.PublicIP != "" {
		netRows = append(netRows, detailRowDTO{Key: "公网 IP", Value: hw.PublicIP, Copy: hw.PublicIP})
	} else {
		netRows = append(netRows, detailRowDTO{Key: "公网 IP", Value: "检测中…"})
	}
	if hw.PublicGeo != "" {
		netRows = append(netRows, detailRowDTO{Key: "位置", Value: hw.PublicGeo})
	}
	if hw.PublicISP != "" {
		netRows = append(netRows, detailRowDTO{Key: "运营商", Value: hw.PublicISP})
	}
	if hw.ProxySummary != "" {
		netRows = append(netRows, detailRowDTO{Key: "代理", Value: hw.ProxySummary, Copy: hw.ProxyAddr})
	} else if snap.Proxy.Enabled {
		ps := snap.Proxy.Type + " · " + snap.Proxy.Host
		netRows = append(netRows, detailRowDTO{Key: "代理", Value: ps, Copy: snap.Proxy.Host})
	}
	if hw.PublicIP != "" && hw.PublicCountry != "" {
		netRows = append(netRows, detailRowDTO{Key: "出口节点", Value: hw.PublicIP + " · " + hw.PublicCountry, Copy: hw.PublicIP})
	}
	if hw.WiFiConnected {
		netRows = append(netRows, detailRowDTO{
			Key:   "信号",
			Value: fmt.Sprintf("%s · %d dBm", hw.WiFiQuality, hw.WiFiRSSI),
		})
		linkParts := []string{}
		if hw.WiFiPHYMode != "" {
			linkParts = append(linkParts, hw.WiFiPHYMode)
		}
		if hw.WiFiBand != "" {
			linkParts = append(linkParts, hw.WiFiBand)
		}
		if hw.WiFiTxRateMbps > 0 {
			linkParts = append(linkParts, fmt.Sprintf("%.0f Mbps", hw.WiFiTxRateMbps))
		}
		if len(linkParts) > 0 {
			netRows = append(netRows, detailRowDTO{Key: "链路", Value: strings.Join(linkParts, " · ")})
		}
	}
	details["network"] = netRows

	// 6. Fan & Thermal Detail
	fanRows := []detailRowDTO{}
	if len(hw.Fans) > 0 {
		for _, f := range hw.Fans {
			fanRows = append(fanRows, detailRowDTO{
				Key:   fmt.Sprintf("风扇 %d", f.Index),
				Value: fmt.Sprintf("%.0f RPM", f.RPM),
			})
		}
	} else {
		fanRows = append(fanRows, detailRowDTO{Key: "风扇", Value: "无风扇 / 0 RPM"})
	}
	if storageTemp > 0 {
		fanRows = append(fanRows, detailRowDTO{Key: "存储温度", Value: fmt.Sprintf("%.0f°C", storageTemp)})
	}
	if hw.WiFiTempC > 0 {
		fanRows = append(fanRows, detailRowDTO{Key: "Wi-Fi 温度", Value: fmt.Sprintf("%.0f°C", hw.WiFiTempC)})
	}
	if cpuTemp > 0 {
		fanRows = append(fanRows, detailRowDTO{Key: "CPU 温度", Value: fmt.Sprintf("%.0f°C", cpuTemp)})
	}
	if gpuTemp > 0 {
		fanRows = append(fanRows, detailRowDTO{Key: "GPU 温度", Value: fmt.Sprintf("%.0f°C", gpuTemp)})
	}
	details["fan"] = fanRows

	// 7. Battery & Power Input Detail (All 9 rows from screenshot!)
	cyclesVal := hw.BatteryCycleCount
	if cyclesVal <= 0 && len(snap.Batteries) > 0 {
		cyclesVal = snap.Batteries[0].CycleCount
	}
	batRows := []detailRowDTO{
		{Key: "电池循环计数", Value: fmt.Sprintf("%d", cyclesVal)},
	}
	if hw.BatteryMaxCapMAh > 0 {
		batRows = append(batRows, detailRowDTO{Key: "电池满充容量", Value: fmt.Sprintf("%d mAh", hw.BatteryMaxCapMAh)})
	}
	if batTemp > 0 {
		batRows = append(batRows, detailRowDTO{Key: "电池温度", Value: fmt.Sprintf("%.0f°C", batTemp)})
	}
	batRows = append(batRows,
		detailRowDTO{Key: "电池功率", Value: fmt.Sprintf("%.2f W", hw.BatteryPowerW)},
		detailRowDTO{Key: "整机功耗", Value: fmt.Sprintf("%.2f W", sysW)},
	)
	if hw.AdapterVoltageV > 0 {
		batRows = append(batRows, detailRowDTO{Key: "电源输入电压", Value: fmt.Sprintf("%.2f V", hw.AdapterVoltageV)})
	}
	if hw.AdapterCurrentA > 0 {
		batRows = append(batRows, detailRowDTO{Key: "电源输入电流", Value: fmt.Sprintf("%.2f A", hw.AdapterCurrentA)})
	}
	if hw.AdapterPowerInW > 0 {
		batRows = append(batRows, detailRowDTO{Key: "电源输入功率", Value: fmt.Sprintf("%.2f W", hw.AdapterPowerInW)})
	}
	if ratedW > 0 {
		batRows = append(batRows, detailRowDTO{Key: "电源额定功率", Value: fmt.Sprintf("%d W", ratedW)})
	}
	details["battery"] = batRows

	procs := sampleTop5Processes(sortBy)
	sortLabel := "按内存 ▾"
	if sortBy == "cpu" {
		sortLabel = "按 CPU ▾"
	}

	cleaned, uninstalled, optimized := readLifetimeStats()

	return popoverSnapshotDTO{
		HealthScore:     snap.HealthScore,
		HealthLabel:     hLabel,
		HWSummary:       hwSummary,
		CPUTag:          cpuTag,
		CPUPct:          fmt.Sprintf("%.0f%%", snap.CPU.Usage),
		CPUFooter:       cpuFooter,
		PCoreCount:      snap.CPU.PCoreCount,
		PerCore:         snap.CPU.PerCore,
		GPUTag:          gpuTag,
		GPUPct:          fmt.Sprintf("%.0f%%", gpuPct),
		GPUFooter:       gpuFooter,
		GPUHistory:      gpuHistCopy,
		MemTag:          memTag,
		MemPressure:     snap.Memory.Pressure,
		MemPct:          fmt.Sprintf("%.0f%%", snap.Memory.UsedPercent),
		MemFooter:       fmt.Sprintf("%s / %s", formatRAMBytes(snap.Memory.Used), formatRAMBytes(snap.Memory.Total)),
		MemHistory:      memHistCopy,
		DiskTotal:       diskTotal,
		DiskFree:        diskFree,
		DiskRatio:       diskRatio,
		DiskFooter:      diskFooter,
		NetTag:          netName,
		NetDown:         formatRate(rxRate),
		NetFooter:       netFooter,
		NetHistory:      netHistCopy,
		FanTag:          fanTag,
		FanRPM:          fanRPM,
		FanRatio:        fanRatio,
		FanFooter:       fanFooter,
		BatTitle:        batTitle,
		BatHealth:       batHealth,
		BatBig:          batBig,
		BatStatus:       batStatus,
		BatRatio:        batRatio,
		BTLabel:         btLabel,
		BTRatio:         btRatio,
		ProcSortLabel:   sortLabel,
		Procs:           procs,
		StatCleaned:     cleaned,
		StatUninstalled: fmt.Sprintf("%d", uninstalled),
		StatOptimized:   fmt.Sprintf("%d", optimized),
		Details:         details,
	}
}

func sampleTop5Processes(sortBy string) []popoverProcDTO {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "/bin/ps", "-Aceo", "pcpu=,rss=,comm=").Output()
	if err != nil {
		return nil
	}
	type row struct {
		name string
		cpu  float64
		rss  uint64
	}
	var rows []row
	for _, ln := range strings.Split(string(raw), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		f := strings.Fields(ln)
		if len(f) < 3 {
			continue
		}
		cpuVal, err1 := strconv.ParseFloat(f[0], 64)
		rssKB, err2 := strconv.ParseUint(f[1], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		name := filepath.Base(strings.Join(f[2:], " "))
		rows = append(rows, row{name: name, cpu: cpuVal, rss: rssKB * 1024})
	}
	if sortBy == "cpu" {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].cpu != rows[j].cpu {
				return rows[i].cpu > rows[j].cpu
			}
			return rows[i].rss > rows[j].rss
		})
	} else {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].rss != rows[j].rss {
				return rows[i].rss > rows[j].rss
			}
			return rows[i].cpu > rows[j].cpu
		})
	}
	if len(rows) > 5 {
		rows = rows[:5]
	}
	out := make([]popoverProcDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, popoverProcDTO{
			Name:   r.name,
			Mem:    formatRAMBytes(r.rss),
			CPU:    fmt.Sprintf("%.1f", r.cpu),
			CPUNum: r.cpu,
		})
	}
	return out
}

func readLifetimeStats() (cleaned string, uninstalled int, optimized int) {
	home, _ := os.UserHomeDir()
	f, err := os.Open(filepath.Join(home, ".config", "mole", "operations.log"))
	if err != nil {
		return "0 B", 0, 0
	}
	defer func() { _ = f.Close() }()

	var freedBytes float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		ln := sc.Text()
		if strings.Contains(ln, "DRY-RUN") {
			continue
		}
		if strings.Contains(ln, "SUMMARY") || strings.Contains(ln, "END") {
			if strings.Contains(ln, "OPTIMIZE") {
				optimized++
			} else if strings.Contains(ln, "UNINSTALL") {
				uninstalled++
			} else if idx := strings.Index(ln, "freed="); idx >= 0 {
				rest := ln[idx+6:]
				if sp := strings.IndexAny(rest, " \t,"); sp > 0 {
					rest = rest[:sp]
				}
				freedBytes += parseSimpleBytes(rest)
			}
		}
	}
	if freedBytes <= 0 {
		return "0 B", uninstalled, optimized
	}
	return formatDecimalBytes(uint64(freedBytes)), uninstalled, optimized
}

func parseSimpleBytes(s string) float64 {
	s = strings.TrimSpace(strings.ToUpper(s))
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "GB"):
		mult = 1e9
		s = strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "MB"):
		mult = 1e6
		s = strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "KB"):
		mult = 1e3
		s = strings.TrimSuffix(s, "KB")
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v * mult
}

func formatRAMBytes(b uint64) string {
	const gib = 1024.0 * 1024.0 * 1024.0
	const mib = 1024.0 * 1024.0
	if float64(b) >= gib {
		val := float64(b) / gib
		if val == float64(int(val)) {
			return fmt.Sprintf("%.0f GB", val)
		}
		return fmt.Sprintf("%.2f GB", val)
	}
	return fmt.Sprintf("%.0f MB", float64(b)/mib)
}

func formatDecimalBytes(b uint64) string {
	switch {
	case b >= 1_000_000_000_000:
		return fmt.Sprintf("%.2f TB", float64(b)/1e12)
	case b >= 1_000_000_000:
		return fmt.Sprintf("%.1f GB", float64(b)/1e9)
	case b >= 1_000_000:
		return fmt.Sprintf("%.1f MB", float64(b)/1e6)
	case b >= 1_000:
		return fmt.Sprintf("%.0f KB", float64(b)/1e3)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatRate(mbs float64) string {
	if mbs < 0.001 {
		return "< 1 KB/s"
	}
	if mbs < 1.0 {
		return fmt.Sprintf("%.0f KB/s", mbs*1024.0)
	}
	return fmt.Sprintf("%.1f MB/s", mbs)
}

func acquireSingleInstanceLock() (*os.File, bool) {
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, "Library", "Caches", "io.aera.menubar.lock")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return f, true
}
