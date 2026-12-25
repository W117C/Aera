package hwdetail

// FanReading reports one physical cooling fan's read-only telemetry.
type FanReading struct {
	Index    int     `json:"index"`     // 1-based display index: 风扇 1
	RPM      float64 `json:"rpm"`       // Current speed in RPM
	MinRPM   float64 `json:"min_rpm"`   // Minimum rated RPM
	MaxRPM   float64 `json:"max_rpm"`   // Maximum rated RPM
	SpeedPct float64 `json:"speed_pct"` // 0..100 (% of max RPM)
}

// HardwareDetail holds high-precision native macOS telemetry from AppleSMC,
// IOReport, NVMe SMART, AppleSmartBattery, CoreWLAN, and async public IP geo lookup.
type HardwareDetail struct {
	// CPU
	CPUTempC     float64 `json:"cpu_temp_c"`
	CPUPeakTempC float64 `json:"cpu_peak_temp_c"`
	PCoreFreqGHz float64 `json:"p_core_freq_ghz"`
	ECoreFreqGHz float64 `json:"e_core_freq_ghz"`
	PCoreMaxGHz  float64 `json:"p_core_max_ghz"`
	ECoreMaxGHz  float64 `json:"e_core_max_ghz"`
	CPUPowerW    float64 `json:"cpu_power_w"`

	// GPU
	GPUUsagePct   float64 `json:"gpu_usage_pct"`
	GPUTempC      float64 `json:"gpu_temp_c"`
	GPUPowerW     float64 `json:"gpu_power_w"`
	GPUFreqMHz    float64 `json:"gpu_freq_mhz"`
	GPUMaxFreqMHz float64 `json:"gpu_max_freq_mhz"`

	// Fans & Board Thermals (read-only)
	Fans         []FanReading `json:"fans"`
	StorageTempC float64      `json:"storage_temp_c"`
	WiFiTempC    float64      `json:"wifi_temp_c"`

	// NVMe S.M.A.R.T.
	NVMeAvailable  bool    `json:"nvme_available"`
	NVMeHealthPct  int     `json:"nvme_health_pct"`
	NVMeWrittenTB  float64 `json:"nvme_written_tb"`
	NVMeReadTB     float64 `json:"nvme_read_tb"`
	NVMeTempC      float64 `json:"nvme_temp_c"`
	NVMeSparePct   int     `json:"nvme_spare_pct"`
	NVMePowerOnHrs uint64  `json:"nvme_power_on_hours"`
	NVMeModel      string  `json:"nvme_model"`

	// Battery & Power Delivery
	BatteryPresent      bool    `json:"battery_present"`
	BatteryCycleCount   int     `json:"battery_cycle_count"`
	BatteryMaxCapMAh    int     `json:"battery_max_cap_mah"`
	BatteryDesignCapMAh int     `json:"battery_design_cap_mah"`
	BatteryHealthPct    float64 `json:"battery_health_pct"`
	BatteryTempC        float64 `json:"battery_temp_c"`
	BatteryPowerW       float64 `json:"battery_power_w"`
	SystemPowerW        float64 `json:"system_power_w"`
	AdapterVoltageV     float64 `json:"adapter_voltage_v"`
	AdapterCurrentA     float64 `json:"adapter_current_a"`
	AdapterPowerInW     float64 `json:"adapter_power_in_w"`
	AdapterRatedW       int     `json:"adapter_rated_w"`
	AdapterName         string  `json:"adapter_name"`
	ExternalConnected   bool    `json:"external_connected"`
	IsCharging          bool    `json:"is_charging"`
	FullyCharged        bool    `json:"fully_charged"`

	// Wi-Fi & Network Geo
	WiFiConnected  bool    `json:"wifi_connected"`
	WiFiInterface  string  `json:"wifi_interface"`
	WiFiRSSI       int     `json:"wifi_rssi"`
	WiFiNoise      int     `json:"wifi_noise"`
	WiFiQuality    string  `json:"wifi_quality"`
	WiFiPHYMode    string  `json:"wifi_phy_mode"`
	WiFiBand       string  `json:"wifi_band"`
	WiFiWidthMHz   int     `json:"wifi_width_mhz"`
	WiFiChannel    int     `json:"wifi_channel"`
	WiFiTxRateMbps float64 `json:"wifi_tx_rate_mbps"`
	LocalIPv4      string  `json:"local_ipv4"`
	PublicIP       string  `json:"public_ip"`
	PublicGeo      string  `json:"public_geo"`
	PublicISP      string  `json:"public_isp"`
	PublicCountry  string  `json:"public_country"`
	ProxySummary   string  `json:"proxy_summary"`
	ProxyAddr      string  `json:"proxy_addr"`
}
