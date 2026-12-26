//go:build darwin

package hwdetail

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework IOKit -framework CoreWLAN
#include "native_darwin.h"
*/
import "C"

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"
)

// Collector gathers detailed native macOS hardware telemetry with low overhead.
// NVMe SMART is cached for 30s and public IP geo is refreshed asynchronously.
type Collector struct {
	mu           sync.Mutex
	cpuPeakTempC float64
	nvmeCache    C.AeraNVMeSmartC
	nvmeAt       time.Time
	netGeo       *netGeoCache
}

var (
	defaultCollectorOnce sync.Once
	defaultCollector     *Collector
)

// Default returns the process-wide shared hardware detail collector.
func Default() *Collector {
	defaultCollectorOnce.Do(func() {
		defaultCollector = &Collector{
			netGeo: newNetGeoCache(),
		}
	})
	return defaultCollector
}

// Collect gathers a complete HardwareDetail snapshot (~1–2ms steady-state, 0 sudo).
// If includeNetGeo is true, triggers an asynchronous non-blocking refresh of public IP / geo / ISP.
func (c *Collector) Collect(includeNetGeo bool) HardwareDetail {
	c.mu.Lock()
	var fast C.AeraFastSampleC
	C.aeraHWReadFast(&fast)

	if c.nvmeAt.IsZero() || time.Since(c.nvmeAt) >= 30*time.Second {
		var nvme C.AeraNVMeSmartC
		C.aeraHWReadNVMe(&nvme)
		c.nvmeCache = nvme
		c.nvmeAt = time.Now()
	}
	nvme := c.nvmeCache

	cpuTemp := float64(fast.cpu_temp_c)
	if cpuTemp > c.cpuPeakTempC {
		c.cpuPeakTempC = cpuTemp
	}
	peakTemp := c.cpuPeakTempC
	c.mu.Unlock()

	d := HardwareDetail{
		CPUTempC:      round1(cpuTemp),
		CPUPeakTempC:  round1(peakTemp),
		PCoreFreqGHz:  round2(float64(fast.p_core_freq_ghz)),
		ECoreFreqGHz:  round2(float64(fast.e_core_freq_ghz)),
		PCoreMaxGHz:   round2(float64(fast.p_core_max_ghz)),
		ECoreMaxGHz:   round2(float64(fast.e_core_max_ghz)),
		CPUPowerW:     round2(float64(fast.cpu_power_w)),
		GPUUsagePct:   round1(float64(fast.gpu_usage_pct)),
		GPUTempC:      round1(float64(fast.gpu_temp_c)),
		GPUPowerW:     round2(float64(fast.gpu_power_w)),
		GPUFreqMHz:    math.Round(float64(fast.gpu_freq_mhz)),
		GPUMaxFreqMHz: math.Round(float64(fast.gpu_max_freq_mhz)),
		StorageTempC:  round1(float64(fast.storage_temp_c)),
		WiFiTempC:     round1(float64(fast.wifi_temp_c)),
	}

	// Fans
	nFans := int(fast.fan_count)
	if nFans > C.AERA_MAX_FANS {
		nFans = C.AERA_MAX_FANS
	}
	if nFans > 0 {
		d.Fans = make([]FanReading, 0, nFans)
		for i := 0; i < nFans; i++ {
			f := fast.fans[i]
			d.Fans = append(d.Fans, FanReading{
				Index:    int(f.index),
				RPM:      math.Round(float64(f.rpm)),
				MinRPM:   math.Round(float64(f.min_rpm)),
				MaxRPM:   math.Round(float64(f.max_rpm)),
				SpeedPct: math.Round(float64(f.speed_pct)),
			})
		}
	}

	// NVMe S.M.A.R.T.
	if nvme.available != 0 {
		d.NVMeAvailable = true
		d.NVMeHealthPct = int(nvme.health_pct)
		d.NVMeWrittenTB = round2(float64(nvme.written_tb))
		d.NVMeReadTB = round2(float64(nvme.read_tb))
		d.NVMeTempC = round1(float64(nvme.temp_c))
		d.NVMeSparePct = int(nvme.spare_pct)
		d.NVMePowerOnHrs = uint64(nvme.power_on_hours)
		d.NVMeModel = strings.TrimSpace(C.GoString(&nvme.model[0]))
		if d.StorageTempC <= 0 && d.NVMeTempC > 0 {
			d.StorageTempC = d.NVMeTempC
		}
	}

	// Battery & Power rails (prefer AppleSmartBattery PowerTelemetryData, fall back to SMC)
	d.BatteryPresent = fast.bat_present != 0
	d.BatteryCycleCount = int(fast.bat_cycle_count)
	d.BatteryMaxCapMAh = int(fast.bat_max_cap_mah)
	d.BatteryDesignCapMAh = int(fast.bat_design_cap_mah)
	d.BatteryHealthPct = math.Round(float64(fast.bat_health_pct))
	d.ExternalConnected = fast.external_connected != 0
	d.IsCharging = fast.is_charging != 0
	d.FullyCharged = fast.fully_charged != 0
	d.AdapterRatedW = int(fast.adapter_rated_w)
	d.AdapterName = strings.TrimSpace(C.GoString(&fast.adapter_name[0]))

	batTemp := float64(fast.bat_temp_c)
	if batTemp <= 0 {
		batTemp = float64(fast.battery_temp_c)
	}
	d.BatteryTempC = round1(batTemp)
	d.BatteryPowerW = round2(math.Abs(float64(fast.bat_power_w)))

	// Power rails: prefer AppleSMC (PSTR / VD0R / ID0R / PDTR) FIRST because SMC updates
	// every millisecond in real time, whereas AppleSmartBattery.PowerTelemetryData is only
	// refreshed by powerd every ~30-60s. Fall back to PowerTelemetryData if SMC is absent.
	sysW := float64(fast.smc_sys_power_w)
	if sysW <= 0 {
		sysW = float64(fast.sys_load_w)
	}
	d.SystemPowerW = round2(sysW)

	vIn := float64(fast.smc_dcin_volts)
	if vIn <= 0 {
		vIn = float64(fast.adapter_volts)
	}
	iIn := float64(fast.smc_dcin_amps)
	if iIn <= 0 {
		iIn = float64(fast.adapter_amps)
	}
	pIn := float64(fast.smc_dcin_power_w)
	if pIn <= 0 && vIn > 0 && iIn > 0 {
		pIn = vIn * iIn
	}
	if pIn <= 0 {
		pIn = float64(fast.adapter_power_in_w)
	}
	d.AdapterVoltageV = round2(vIn)
	d.AdapterCurrentA = round2(iIn)
	d.AdapterPowerInW = round2(pIn)

	// Wi-Fi
	if fast.wifi_connected != 0 {
		d.WiFiConnected = true
		d.WiFiInterface = C.GoString(&fast.wifi_iface[0])
		d.WiFiRSSI = int(fast.wifi_rssi)
		d.WiFiNoise = int(fast.wifi_noise)
		d.WiFiQuality = wifiQualityLabel(d.WiFiRSSI)
		d.WiFiPHYMode = C.GoString(&fast.wifi_phy_mode[0])
		d.WiFiBand = C.GoString(&fast.wifi_band[0])
		d.WiFiWidthMHz = int(fast.wifi_width_mhz)
		d.WiFiChannel = int(fast.wifi_channel)
		d.WiFiTxRateMbps = math.Round(float64(fast.wifi_tx_rate_mbps))
	}

	// Local IPv4 & active proxy state (strictly local, ZERO unsolicited outbound network requests).
	// Any previously user-requested Public IP result is passively included until local network changes.
	ng := c.netGeo.SnapshotLocal()
	d.LocalIPv4 = ng.localIPv4
	d.PublicIP = ng.publicIP
	d.PublicGeo = ng.publicGeo
	d.PublicISP = ng.publicISP
	d.PublicCountry = ng.publicCountry
	d.ProxySummary = ng.proxySummary
	d.ProxyAddr = ng.proxyAddr

	return d
}

// LookupPublicIP performs an explicit user-initiated HTTPS-only public IP/Geo/ISP lookup
// (https://ipwho.is/) and returns the updated HardwareDetail snapshot.
func (c *Collector) LookupPublicIP(ctx context.Context) HardwareDetail {
	c.netGeo.LookupPublicIPNow(ctx)
	return c.Collect(false)
}

func wifiQualityLabel(rssi int) string {
	switch {
	case rssi >= -55:
		return "强"
	case rssi >= -67:
		return "良好"
	case rssi >= -78:
		return "一般"
	default:
		return "较弱"
	}
}

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}
