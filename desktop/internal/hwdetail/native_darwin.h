#ifndef AERA_HWDETAIL_NATIVE_DARWIN_H
#define AERA_HWDETAIL_NATIVE_DARWIN_H

#include <stdint.h>

#define AERA_MAX_FANS 4

typedef struct {
    int    index;
    double rpm;
    double min_rpm;
    double max_rpm;
    double speed_pct;
} AeraFanC;

typedef struct {
    // SMC thermals, fans, power
    double   cpu_temp_c;
    double   gpu_temp_c;
    double   storage_temp_c;
    double   wifi_temp_c;
    double   battery_temp_c;
    double   smc_sys_power_w;
    double   smc_dcin_power_w;
    double   smc_dcin_volts;
    double   smc_dcin_amps;
    int      fan_count;
    AeraFanC fans[AERA_MAX_FANS];

    // IOReport frequencies, GPU residency & wattage
    double p_core_freq_ghz;
    double e_core_freq_ghz;
    double p_core_max_ghz;
    double e_core_max_ghz;
    double gpu_usage_pct;
    double gpu_power_w;
    double cpu_power_w;
    double gpu_freq_mhz;
    double gpu_max_freq_mhz;

    // AppleSmartBattery
    int    bat_present;
    int    bat_cycle_count;
    int    bat_max_cap_mah;
    int    bat_design_cap_mah;
    double bat_health_pct;
    double bat_temp_c;
    double bat_power_w;
    double sys_load_w;
    double adapter_volts;
    double adapter_amps;
    double adapter_power_in_w;
    int    adapter_rated_w;
    int    external_connected;
    int    is_charging;
    int    fully_charged;
    char   adapter_name[128];

    // CoreWLAN
    int    wifi_connected;
    int    wifi_rssi;
    int    wifi_noise;
    int    wifi_width_mhz;
    int    wifi_channel;
    double wifi_tx_rate_mbps;
    char   wifi_iface[32];
    char   wifi_phy_mode[32];
    char   wifi_band[16];
} AeraFastSampleC;

typedef struct {
    int      available;
    int      health_pct;
    double   written_tb;
    double   read_tb;
    double   temp_c;
    int      spare_pct;
    uint64_t power_on_hours;
    char     model[128];
} AeraNVMeSmartC;

void aeraHWReadFast(AeraFastSampleC *out);
void aeraHWReadNVMe(AeraNVMeSmartC *out);

#endif
