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
	"context"
	"encoding/json"
	"fmt"
	"math"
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

type sensorRowDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Copy  string `json:"copy,omitempty"`
}

type sensorSectionDTO struct {
	Title string         `json:"title"`
	Rows  []sensorRowDTO `json:"rows"`
}

type popoverSnapshotDTO struct {
	HealthScore int    `json:"health_score"`
	HealthLabel string `json:"health_label"`
	HWSummary   string `json:"hw_summary"`

	// Band 1: Compute (CPU + GPU)
	CPUTag     string    `json:"cpu_tag"`
	CPUPct     string    `json:"cpu_pct"`
	CPUFooter  string    `json:"cpu_footer"`
	PCoreCount int       `json:"p_core_count"`
	PerCore    []float64 `json:"per_core"`
	GPUTag     string    `json:"gpu_tag"`
	GPUPct     string    `json:"gpu_pct"`
	GPUFooter  string    `json:"gpu_footer"`
	GPUHistory []float64 `json:"gpu_history"`

	// Band 2: Memory & Storage dual track
	MemPct       string  `json:"mem_pct"`
	MemSub       string  `json:"mem_sub"`
	MemTag       string  `json:"mem_tag"`
	MemPressure  string  `json:"mem_pressure"`
	MemRatio     float64 `json:"mem_ratio"`
	DiskFree     string  `json:"disk_free"`
	DiskMeta     string  `json:"disk_meta"`
	DiskRatio    float64 `json:"disk_ratio"`
	DiskIOFooter string  `json:"disk_io_footer"`

	// Band 3: 3-Pod Strip (Net / Thermal / Power)
	NetPrimary   string  `json:"net_primary"`
	NetSub       string  `json:"net_sub"`
	FanPrimary   string  `json:"fan_primary"`
	FanSub       string  `json:"fan_sub"`
	BatPrimary   string  `json:"bat_primary"`
	BatSub       string  `json:"bat_sub"`
	BatRatio     float64 `json:"bat_ratio"`

	// Tab 2: Full structured sensor sheet
	SensorSections []sensorSectionDTO `json:"sensor_sections"`

	// Tab 3: Processes (Top 10)
	ProcSortLabel string           `json:"proc_sort_label"`
	Procs         []popoverProcDTO `json:"procs"`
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
	case "open_space":
		_ = macos.LaunchMainApp("space")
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

	hw := hwdetail.Default().Collect(false)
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
	if len(state.gpuHist) > 32 {
		state.gpuHist = state.gpuHist[len(state.gpuHist)-32:]
	}
	gpuHistCopy := append([]float64(nil), state.gpuHist...)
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

	rxRate, txRate := 0.0, 0.0
	if primaryNet != nil {
		rxRate = primaryNet.RxRateMBs
		txRate = primaryNet.TxRateMBs
	}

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
	diskTotalRounded := ""
	diskRatio := 0.0
	if rootDisk != nil && rootDisk.Total > 0 {
		freeBytes := uint64(0)
		if rootDisk.Total > rootDisk.Used {
			freeBytes = rootDisk.Total - rootDisk.Used
		}
		diskFree = formatDecimalBytes(freeBytes)
		diskTotalRounded = formatWholeGB(rootDisk.Total)
		diskRatio = rootDisk.UsedPercent / 100.0
	}

	// Health label (Aera poetic calm tone)
	hLabel := "星轨平稳"
	if snap.HealthScore < 60 {
		hLabel = "需要关注"
	} else if snap.HealthScore < 80 {
		hLabel = "负载偏高"
	}

	chipShort := strings.TrimPrefix(snap.Hardware.CPUModel, "Apple ")
	if chipShort == "" {
		chipShort = "Mac"
	}
	hwSummary := fmt.Sprintf("%s · %s · %s · 运行 %s",
		chipShort, formatRAMBytes(snap.Memory.Total), snap.Hardware.OSVersion, snap.Uptime)

	// Compute band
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
		cpuFooter = fmt.Sprintf("P %.2f GHz · %d 核", hw.PCoreFreqGHz, snap.CPU.LogicalCPU)
	}

	gpuTemp := hw.GPUTempC
	if gpuTemp <= 0 {
		gpuTemp = snap.Thermal.GPUTemp
	}
	gpuTag := "GPU"
	if gpuTemp > 0 {
		gpuTag = fmt.Sprintf("%.0f°C", gpuTemp)
	}
	gpuFooter := fmt.Sprintf("%.2f W", hw.GPUPowerW)
	if hw.GPUFreqMHz > 0 {
		gpuFooter = fmt.Sprintf("%.2f W · %.0f MHz", hw.GPUPowerW, hw.GPUFreqMHz)
	}

	// Memory & Storage band
	memTag := "压力正常"
	if snap.Memory.Pressure == "critical" {
		memTag = "压力告急"
	} else if snap.Memory.Pressure == "warn" {
		memTag = "压力偏高"
	}

	diskMeta := "共 " + diskTotalRounded
	if hw.NVMeAvailable {
		diskMeta = fmt.Sprintf("共 %s · 健康 %d%%", diskTotalRounded, hw.NVMeHealthPct)
	}
	diskIOFooter := fmt.Sprintf("读 %s · 写 %s · 废纸篓 %s",
		formatRate(snap.DiskIO.ReadRate), formatRate(snap.DiskIO.WriteRate), formatDecimalBytes(snap.TrashSize))

	// 3-Pod Strip
	netPrimary := "↓ " + formatRate(rxRate)
	netSub := "↑ " + formatRate(txRate)
	if hw.WiFiConnected {
		phy := hw.WiFiPHYMode
		if phy == "" {
			phy = "Wi-Fi"
		}
		netSub = fmt.Sprintf("%s · %d dBm", phy, hw.WiFiRSSI)
	}

	storageTemp := hw.StorageTempC
	if storageTemp <= 0 {
		storageTemp = hw.NVMeTempC
	}
	fanPrimary := "0 RPM"
	if len(hw.Fans) > 0 {
		fanPrimary = fmt.Sprintf("%.0f RPM", hw.Fans[0].RPM)
	}
	fanSub := "被动静默"
	if storageTemp > 0 && hw.WiFiTempC > 0 {
		fanSub = fmt.Sprintf("存 %.0f° · 网 %.0f°", storageTemp, hw.WiFiTempC)
	} else if storageTemp > 0 {
		fanSub = fmt.Sprintf("存储 %.0f°C", storageTemp)
	}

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

	batPrimary := "交流电"
	batSub := fmt.Sprintf("整机 %.1fW", sysW)
	batRatio := 1.0
	if len(snap.Batteries) > 0 {
		b := snap.Batteries[0]
		batPrimary = fmt.Sprintf("%.0f%%", b.Percent)
		if sysW > 0 {
			batSub = fmt.Sprintf("%.1fW · 健%d%%", sysW, b.Capacity)
		} else if b.Capacity > 0 {
			batSub = fmt.Sprintf("健康 %d%%", b.Capacity)
		}
		batRatio = b.Percent / 100.0
	}

	// Build Tab 2: Full 4-Group Pro Sensor Sheet (all metrics visible in 1 clean view!)
	sections := make([]sensorSectionDTO, 0, 4)

	// Section 1: Compute (CPU + GPU)
	s1 := []sensorRowDTO{}
	if cpuTemp > 0 {
		s1 = append(s1, sensorRowDTO{Key: "CPU 温度", Value: fmt.Sprintf("%.0f°C · 峰值 %.0f°C", cpuTemp, cpuPeak)})
	}
	if hw.PCoreFreqGHz > 0 {
		s1 = append(s1, sensorRowDTO{Key: "性能核频率", Value: fmt.Sprintf("%.2f GHz", hw.PCoreFreqGHz)})
	}
	if hw.ECoreFreqGHz > 0 {
		s1 = append(s1, sensorRowDTO{Key: "能效核频率", Value: fmt.Sprintf("%.2f GHz", hw.ECoreFreqGHz)})
	}
	s1 = append(s1,
		sensorRowDTO{Key: "平均负载", Value: fmt.Sprintf("%.2f · %.2f · %.2f", snap.CPU.Load1, snap.CPU.Load5, snap.CPU.Load15)},
		sensorRowDTO{Key: "GPU 功耗 / 占比", Value: fmt.Sprintf("%.2f W · %.0f%%", hw.GPUPowerW, gpuPct)},
	)
	if gpuTemp > 0 {
		s1 = append(s1, sensorRowDTO{Key: "GPU 温度 / 频率", Value: fmt.Sprintf("%.0f°C · %.0f MHz", gpuTemp, hw.GPUFreqMHz)})
	}
	sections = append(sections, sensorSectionDTO{Title: "处理器与图形", Rows: s1})

	// Section 2: Storage & Thermals
	s2 := []sensorRowDTO{
		{Key: "废纸篓占用", Value: formatDecimalBytes(snap.TrashSize)},
		{Key: "磁盘读写", Value: fmt.Sprintf("读 %s · 写 %s", formatRate(snap.DiskIO.ReadRate), formatRate(snap.DiskIO.WriteRate))},
	}
	if hw.NVMeAvailable {
		s2 = append(s2,
			sensorRowDTO{Key: "硬盘健康度", Value: fmt.Sprintf("%d%%", hw.NVMeHealthPct)},
			sensorRowDTO{Key: "累计写入 / 读取", Value: fmt.Sprintf("%.1f TB / %.1f TB", hw.NVMeWrittenTB, hw.NVMeReadTB)},
		)
	}
	if len(hw.Fans) > 0 {
		for _, f := range hw.Fans {
			s2 = append(s2, sensorRowDTO{Key: fmt.Sprintf("风扇 %d", f.Index), Value: fmt.Sprintf("%.0f RPM (%.0f%%)", f.RPM, f.SpeedPct)})
		}
	}
	if storageTemp > 0 {
		s2 = append(s2, sensorRowDTO{Key: "存储温度", Value: fmt.Sprintf("%.0f°C", storageTemp)})
	}
	if hw.WiFiTempC > 0 {
		s2 = append(s2, sensorRowDTO{Key: "Wi-Fi 温度", Value: fmt.Sprintf("%.0f°C", hw.WiFiTempC)})
	}
	sections = append(sections, sensorSectionDTO{Title: "存储与温控（只读）", Rows: s2})

	// Section 3: Network & Wi-Fi (with one-click copy!)
	s3 := []sensorRowDTO{}
	localIP := hw.LocalIPv4
	if localIP == "" && primaryNet != nil {
		localIP = primaryNet.IP
	}
	if localIP != "" {
		s3 = append(s3, sensorRowDTO{Key: "IPv4", Value: localIP, Copy: localIP})
	}
	if hw.PublicIP != "" {
		s3 = append(s3, sensorRowDTO{Key: "公网 IP", Value: hw.PublicIP, Copy: hw.PublicIP})
	} else {
		s3 = append(s3, sensorRowDTO{Key: "公网 IP", Value: "默认关闭（隐私保护）"})
	}
	if hw.PublicGeo != "" {
		s3 = append(s3, sensorRowDTO{Key: "出口位置", Value: hw.PublicGeo})
	}
	if hw.PublicISP != "" {
		s3 = append(s3, sensorRowDTO{Key: "运营商", Value: hw.PublicISP})
	}
	if hw.ProxySummary != "" {
		s3 = append(s3, sensorRowDTO{Key: "系统代理", Value: hw.ProxySummary, Copy: hw.ProxyAddr})
	} else if snap.Proxy.Enabled {
		ps := snap.Proxy.Type + " · " + snap.Proxy.Host
		s3 = append(s3, sensorRowDTO{Key: "系统代理", Value: ps, Copy: snap.Proxy.Host})
	}
	if hw.WiFiConnected {
		s3 = append(s3, sensorRowDTO{Key: "Wi-Fi 信号", Value: fmt.Sprintf("%s · %d dBm", hw.WiFiQuality, hw.WiFiRSSI)})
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
			s3 = append(s3, sensorRowDTO{Key: "无线链路", Value: strings.Join(linkParts, " · ")})
		}
	}
	sections = append(sections, sensorSectionDTO{Title: "网络与无线链路", Rows: s3})

	// Section 4: Battery & Power Delivery
	cycles := hw.BatteryCycleCount
	if cycles <= 0 && len(snap.Batteries) > 0 {
		cycles = snap.Batteries[0].CycleCount
	}
	s4 := []sensorRowDTO{
		{Key: "电池循环计数", Value: fmt.Sprintf("%d 次", cycles)},
	}
	if hw.BatteryMaxCapMAh > 0 {
		s4 = append(s4, sensorRowDTO{Key: "电池满充容量", Value: fmt.Sprintf("%d mAh", hw.BatteryMaxCapMAh)})
	}
	if batTemp > 0 {
		s4 = append(s4, sensorRowDTO{Key: "电池温度", Value: fmt.Sprintf("%.0f°C", batTemp)})
	}
	s4 = append(s4,
		sensorRowDTO{Key: "电池功率", Value: fmt.Sprintf("%.2f W", hw.BatteryPowerW)},
		sensorRowDTO{Key: "整机功耗", Value: fmt.Sprintf("%.2f W", sysW)},
	)
	if hw.AdapterVoltageV > 0 {
		s4 = append(s4, sensorRowDTO{Key: "电源输入电压", Value: fmt.Sprintf("%.2f V", hw.AdapterVoltageV)})
	}
	if hw.AdapterCurrentA > 0 {
		s4 = append(s4, sensorRowDTO{Key: "电源输入电流", Value: fmt.Sprintf("%.2f A", hw.AdapterCurrentA)})
	}
	if hw.AdapterPowerInW > 0 {
		s4 = append(s4, sensorRowDTO{Key: "电源输入功率", Value: fmt.Sprintf("%.2f W", hw.AdapterPowerInW)})
	}
	if ratedW > 0 {
		s4 = append(s4, sensorRowDTO{Key: "电源额定功率", Value: fmt.Sprintf("%d W", ratedW)})
	}
	sections = append(sections, sensorSectionDTO{Title: "电池与电源输入", Rows: s4})

	procs := sampleTopProcesses(sortBy, 10)
	sortLabel := "按内存 ▾"
	if sortBy == "cpu" {
		sortLabel = "按 CPU ▾"
	}

	return popoverSnapshotDTO{
		HealthScore:    snap.HealthScore,
		HealthLabel:    hLabel,
		HWSummary:      hwSummary,
		CPUTag:         cpuTag,
		CPUPct:         fmt.Sprintf("%.0f%%", snap.CPU.Usage),
		CPUFooter:      cpuFooter,
		PCoreCount:     snap.CPU.PCoreCount,
		PerCore:        snap.CPU.PerCore,
		GPUTag:         gpuTag,
		GPUPct:         fmt.Sprintf("%.0f%%", gpuPct),
		GPUFooter:      gpuFooter,
		GPUHistory:     gpuHistCopy,
		MemPct:         fmt.Sprintf("%.0f%%", snap.Memory.UsedPercent),
		MemSub:         fmt.Sprintf("%s / %s", formatRAMBytes(snap.Memory.Used), formatRAMBytes(snap.Memory.Total)),
		MemTag:         memTag,
		MemPressure:    snap.Memory.Pressure,
		MemRatio:       snap.Memory.UsedPercent / 100.0,
		DiskFree:       diskFree,
		DiskMeta:       diskMeta,
		DiskRatio:      diskRatio,
		DiskIOFooter:   diskIOFooter,
		NetPrimary:     netPrimary,
		NetSub:         netSub,
		FanPrimary:     fanPrimary,
		FanSub:         fanSub,
		BatPrimary:     batPrimary,
		BatSub:         batSub,
		BatRatio:       batRatio,
		SensorSections: sections,
		ProcSortLabel:  sortLabel,
		Procs:          procs,
	}
}

func sampleTopProcesses(sortBy string, limit int) []popoverProcDTO {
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
	if len(rows) > limit {
		rows = rows[:limit]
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

func formatRAMBytes(b uint64) string {
	const gib = 1024.0 * 1024.0 * 1024.0
	const mib = 1024.0 * 1024.0
	if float64(b) >= gib {
		val := float64(b) / gib
		if math.Abs(val-math.Round(val)) < 0.05 {
			return fmt.Sprintf("%.0f GB", math.Round(val))
		}
		return fmt.Sprintf("%.2f GB", val)
	}
	return fmt.Sprintf("%.0f MB", float64(b)/mib)
}

func formatWholeGB(b uint64) string {
	if b >= 1_000_000_000_000 {
		return fmt.Sprintf("%.1f TB", float64(b)/1e12)
	}
	return fmt.Sprintf("%.0f GB", math.Round(float64(b)/1e9))
}

func formatDecimalBytes(b uint64) string {
	switch {
	case b >= 1_000_000_000_000:
		return fmt.Sprintf("%.2f TB", float64(b)/1e12)
	case b >= 1_000_000_000:
		return fmt.Sprintf("%.1f GB", float64(b)/1e9)
	case b >= 1_000_000:
		return fmt.Sprintf("%.0f MB", float64(b)/1e6)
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
