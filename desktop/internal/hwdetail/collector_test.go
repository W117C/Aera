//go:build darwin

package hwdetail

import (
	"testing"
	"time"
)

func TestCollectHardwareDetail(t *testing.T) {
	c := Default()
	d1 := c.Collect(true)
	t.Logf("CPU: temp=%.1fC peak=%.1fC P=%.2f/%.2fGHz E=%.2f/%.2fGHz",
		d1.CPUTempC, d1.CPUPeakTempC, d1.PCoreFreqGHz, d1.PCoreMaxGHz, d1.ECoreFreqGHz, d1.ECoreMaxGHz)
	t.Logf("GPU: usage=%.1f%% temp=%.1fC power=%.2fW freq=%.0f/%.0fMHz",
		d1.GPUUsagePct, d1.GPUTempC, d1.GPUPowerW, d1.GPUFreqMHz, d1.GPUMaxFreqMHz)
	t.Logf("Fans: %+v | Storage=%.1fC WiFi=%.1fC", d1.Fans, d1.StorageTempC, d1.WiFiTempC)
	t.Logf("NVMe: avail=%v model=%q health=%d%% written=%.2fTB read=%.2fTB temp=%.1fC",
		d1.NVMeAvailable, d1.NVMeModel, d1.NVMeHealthPct, d1.NVMeWrittenTB, d1.NVMeReadTB, d1.NVMeTempC)
	t.Logf("Battery: cycles=%d cap=%d/%dmAh health=%.0f%% temp=%.1fC batW=%.2fW sysW=%.2fW in=%.2fV/%.2fA/%.2fW rated=%dW (%s)",
		d1.BatteryCycleCount, d1.BatteryMaxCapMAh, d1.BatteryDesignCapMAh, d1.BatteryHealthPct,
		d1.BatteryTempC, d1.BatteryPowerW, d1.SystemPowerW,
		d1.AdapterVoltageV, d1.AdapterCurrentA, d1.AdapterPowerInW, d1.AdapterRatedW, d1.AdapterName)
	t.Logf("WiFi: conn=%v iface=%s rssi=%d(%s) noise=%d phy=%s band=%s width=%dMHz tx=%.0fMbps | local=%s proxy=%s",
		d1.WiFiConnected, d1.WiFiInterface, d1.WiFiRSSI, d1.WiFiQuality, d1.WiFiNoise,
		d1.WiFiPHYMode, d1.WiFiBand, d1.WiFiWidthMHz, d1.WiFiTxRateMbps, d1.LocalIPv4, d1.ProxySummary)

	// Measure warm steady-state call latency
	time.Sleep(150 * time.Millisecond)
	start := time.Now()
	d2 := c.Collect(true)
	elapsed := time.Since(start)
	t.Logf("Warm Collect latency=%v | Health=%.0f%%", elapsed, d2.BatteryHealthPct)
	if elapsed > 200*time.Millisecond {
		t.Errorf("warm Collect too slow: %v", elapsed)
	}

	// Give async public IP / geo / ISP lookup up to 2.5s to resolve (non-fatal if offline)
	var d3 HardwareDetail
	for range 12 {
		time.Sleep(250 * time.Millisecond)
		d3 = c.Collect(true)
		if d3.PublicIP != "" {
			break
		}
	}
	t.Logf("NetGeo: LocalIP=%s | PublicIP=%s | Geo=%s | Country=%s | ISP=%s | Proxy=%s",
		d3.LocalIPv4, d3.PublicIP, d3.PublicGeo, d3.PublicCountry, d3.PublicISP, d3.ProxySummary)
}
