export namespace analyzecore {
	
	export class Entry {
	    name: string;
	    path: string;
	    size: number;
	    is_dir: boolean;
	    scan_status: string;
	    cleanable: boolean;
	    insight: boolean;
	    last_access?: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.is_dir = source["is_dir"];
	        this.scan_status = source["scan_status"];
	        this.cleanable = source["cleanable"];
	        this.insight = source["insight"];
	        this.last_access = source["last_access"];
	    }
	}
	export class FileEntry {
	    name: string;
	    path: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new FileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	    }
	}
	export class ScanOutput {
	    path: string;
	    scan_status: string;
	    overview: boolean;
	    entries: Entry[];
	    large_files?: FileEntry[];
	    total_size: number;
	    total_files: number;
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanOutput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.scan_status = source["scan_status"];
	        this.overview = source["overview"];
	        this.entries = this.convertValues(source["entries"], Entry);
	        this.large_files = this.convertValues(source["large_files"], FileEntry);
	        this.total_size = source["total_size"];
	        this.total_files = source["total_files"];
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TrashResult {
	    removed_paths: string[];
	    failed?: Record<string, string>;
	    total_count: number;
	    log_warning?: string;
	
	    static createFrom(source: any = {}) {
	        return new TrashResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.removed_paths = source["removed_paths"];
	        this.failed = source["failed"];
	        this.total_count = source["total_count"];
	        this.log_warning = source["log_warning"];
	    }
	}

}

export namespace audit {
	
	export class BundleFootprint {
	    kind: string;
	    path: string;
	    label?: string;
	    executable?: string;
	    size_bytes: number;
	    file_count: number;
	    mod_time: string;
	
	    static createFrom(source: any = {}) {
	        return new BundleFootprint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.path = source["path"];
	        this.label = source["label"];
	        this.executable = source["executable"];
	        this.size_bytes = source["size_bytes"];
	        this.file_count = source["file_count"];
	        this.mod_time = source["mod_time"];
	    }
	}
	export class AppLeftoverBundle {
	    id: string;
	    canonical_key: string;
	    display_name: string;
	    tier: string;
	    confidence: string;
	    score: number;
	    summary_badge: string;
	    advice: string;
	    evidence_tags: string[];
	    total_bytes: number;
	    file_count: number;
	    latest_mod_time: string;
	    sibling_note?: string;
	    top_children?: string[];
	    footprints: BundleFootprint[];
	    requires_sudo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppLeftoverBundle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.canonical_key = source["canonical_key"];
	        this.display_name = source["display_name"];
	        this.tier = source["tier"];
	        this.confidence = source["confidence"];
	        this.score = source["score"];
	        this.summary_badge = source["summary_badge"];
	        this.advice = source["advice"];
	        this.evidence_tags = source["evidence_tags"];
	        this.total_bytes = source["total_bytes"];
	        this.file_count = source["file_count"];
	        this.latest_mod_time = source["latest_mod_time"];
	        this.sibling_note = source["sibling_note"];
	        this.top_children = source["top_children"];
	        this.footprints = this.convertValues(source["footprints"], BundleFootprint);
	        this.requires_sudo = source["requires_sudo"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AuditKeepEntry {
	    key: string;
	    display_name: string;
	    added_at: string;
	
	    static createFrom(source: any = {}) {
	        return new AuditKeepEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.display_name = source["display_name"];
	        this.added_at = source["added_at"];
	    }
	}
	export class BundleCleanResult {
	    cleaned_bundles: number;
	    removed_paths: string[];
	    failed?: Record<string, string>;
	    freed_bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new BundleCleanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cleaned_bundles = source["cleaned_bundles"];
	        this.removed_paths = source["removed_paths"];
	        this.failed = source["failed"];
	        this.freed_bytes = source["freed_bytes"];
	    }
	}
	
	export class GlobalCLITool {
	    id: string;
	    manager: string;
	    name: string;
	    version?: string;
	    path: string;
	    size_bytes: number;
	    linked_dotdir?: string;
	    linked_bytes?: number;
	    uninstall_cmd: string;
	
	    static createFrom(source: any = {}) {
	        return new GlobalCLITool(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.manager = source["manager"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.path = source["path"];
	        this.size_bytes = source["size_bytes"];
	        this.linked_dotdir = source["linked_dotdir"];
	        this.linked_bytes = source["linked_bytes"];
	        this.uninstall_cmd = source["uninstall_cmd"];
	    }
	}
	export class HookEntry {
	    id: string;
	    safe_to_clean: boolean;
	    tool: string;
	    source_file: string;
	    section: string;
	    key_path: string;
	    command: string;
	    target_bin?: string;
	    status: string;
	    reason: string;
	    line_number?: number;
	
	    static createFrom(source: any = {}) {
	        return new HookEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.safe_to_clean = source["safe_to_clean"];
	        this.tool = source["tool"];
	        this.source_file = source["source_file"];
	        this.section = source["section"];
	        this.key_path = source["key_path"];
	        this.command = source["command"];
	        this.target_bin = source["target_bin"];
	        this.status = source["status"];
	        this.reason = source["reason"];
	        this.line_number = source["line_number"];
	    }
	}
	export class PersistenceItem {
	    id: string;
	    kind: string;
	    safe_to_clean: boolean;
	    label: string;
	    path: string;
	    executable?: string;
	    binary_missing: boolean;
	    keep_alive: boolean;
	    start_interval?: number;
	    run_at_load: boolean;
	    loaded: boolean;
	    requires_sudo: boolean;
	    size_bytes: number;
	    risk_note: string;
	
	    static createFrom(source: any = {}) {
	        return new PersistenceItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.safe_to_clean = source["safe_to_clean"];
	        this.label = source["label"];
	        this.path = source["path"];
	        this.executable = source["executable"];
	        this.binary_missing = source["binary_missing"];
	        this.keep_alive = source["keep_alive"];
	        this.start_interval = source["start_interval"];
	        this.run_at_load = source["run_at_load"];
	        this.loaded = source["loaded"];
	        this.requires_sudo = source["requires_sudo"];
	        this.size_bytes = source["size_bytes"];
	        this.risk_note = source["risk_note"];
	    }
	}
	export class OrphanCandidate {
	    id: string;
	    kind: string;
	    status: string;
	    safe_to_clean: boolean;
	    advice: string;
	    name: string;
	    path: string;
	    size_bytes: number;
	    file_count: number;
	    mod_time: string;
	    evidence: string;
	    sibling_note?: string;
	    top_children?: string[];
	
	    static createFrom(source: any = {}) {
	        return new OrphanCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.status = source["status"];
	        this.safe_to_clean = source["safe_to_clean"];
	        this.advice = source["advice"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size_bytes = source["size_bytes"];
	        this.file_count = source["file_count"];
	        this.mod_time = source["mod_time"];
	        this.evidence = source["evidence"];
	        this.sibling_note = source["sibling_note"];
	        this.top_children = source["top_children"];
	    }
	}
	export class FullAuditSnapshot {
	    bundles: AppLeftoverBundle[];
	    kept_items: AuditKeepEntry[];
	    orphans: OrphanCandidate[];
	    persistence: PersistenceItem[];
	    hooks: HookEntry[];
	    global_clis: GlobalCLITool[];
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new FullAuditSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bundles = this.convertValues(source["bundles"], AppLeftoverBundle);
	        this.kept_items = this.convertValues(source["kept_items"], AuditKeepEntry);
	        this.orphans = this.convertValues(source["orphans"], OrphanCandidate);
	        this.persistence = this.convertValues(source["persistence"], PersistenceItem);
	        this.hooks = this.convertValues(source["hooks"], HookEntry);
	        this.global_clis = this.convertValues(source["global_clis"], GlobalCLITool);
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class HookApplyResult {
	    updated_files: string[];
	    backups: Record<string, string>;
	    removed_count: number;
	
	    static createFrom(source: any = {}) {
	        return new HookApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.updated_files = source["updated_files"];
	        this.backups = source["backups"];
	        this.removed_count = source["removed_count"];
	    }
	}
	export class HookDiffPreview {
	    source_file: string;
	    before: string;
	    after: string;
	    removed: number;
	
	    static createFrom(source: any = {}) {
	        return new HookDiffPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source_file = source["source_file"];
	        this.before = source["before"];
	        this.after = source["after"];
	        this.removed = source["removed"];
	    }
	}
	
	

}

export namespace hwdetail {
	
	export class FanReading {
	    index: number;
	    rpm: number;
	    min_rpm: number;
	    max_rpm: number;
	    speed_pct: number;
	
	    static createFrom(source: any = {}) {
	        return new FanReading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.rpm = source["rpm"];
	        this.min_rpm = source["min_rpm"];
	        this.max_rpm = source["max_rpm"];
	        this.speed_pct = source["speed_pct"];
	    }
	}
	export class HardwareDetail {
	    cpu_temp_c: number;
	    cpu_peak_temp_c: number;
	    p_core_freq_ghz: number;
	    e_core_freq_ghz: number;
	    p_core_max_ghz: number;
	    e_core_max_ghz: number;
	    cpu_power_w: number;
	    gpu_usage_pct: number;
	    gpu_temp_c: number;
	    gpu_power_w: number;
	    gpu_freq_mhz: number;
	    gpu_max_freq_mhz: number;
	    fans: FanReading[];
	    storage_temp_c: number;
	    wifi_temp_c: number;
	    nvme_available: boolean;
	    nvme_health_pct: number;
	    nvme_written_tb: number;
	    nvme_read_tb: number;
	    nvme_temp_c: number;
	    nvme_spare_pct: number;
	    nvme_power_on_hours: number;
	    nvme_model: string;
	    battery_present: boolean;
	    battery_cycle_count: number;
	    battery_max_cap_mah: number;
	    battery_design_cap_mah: number;
	    battery_health_pct: number;
	    battery_temp_c: number;
	    battery_power_w: number;
	    system_power_w: number;
	    adapter_voltage_v: number;
	    adapter_current_a: number;
	    adapter_power_in_w: number;
	    adapter_rated_w: number;
	    adapter_name: string;
	    external_connected: boolean;
	    is_charging: boolean;
	    fully_charged: boolean;
	    wifi_connected: boolean;
	    wifi_interface: string;
	    wifi_rssi: number;
	    wifi_noise: number;
	    wifi_quality: string;
	    wifi_phy_mode: string;
	    wifi_band: string;
	    wifi_width_mhz: number;
	    wifi_channel: number;
	    wifi_tx_rate_mbps: number;
	    local_ipv4: string;
	    public_ip: string;
	    public_geo: string;
	    public_isp: string;
	    public_country: string;
	    proxy_summary: string;
	    proxy_addr: string;
	
	    static createFrom(source: any = {}) {
	        return new HardwareDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cpu_temp_c = source["cpu_temp_c"];
	        this.cpu_peak_temp_c = source["cpu_peak_temp_c"];
	        this.p_core_freq_ghz = source["p_core_freq_ghz"];
	        this.e_core_freq_ghz = source["e_core_freq_ghz"];
	        this.p_core_max_ghz = source["p_core_max_ghz"];
	        this.e_core_max_ghz = source["e_core_max_ghz"];
	        this.cpu_power_w = source["cpu_power_w"];
	        this.gpu_usage_pct = source["gpu_usage_pct"];
	        this.gpu_temp_c = source["gpu_temp_c"];
	        this.gpu_power_w = source["gpu_power_w"];
	        this.gpu_freq_mhz = source["gpu_freq_mhz"];
	        this.gpu_max_freq_mhz = source["gpu_max_freq_mhz"];
	        this.fans = this.convertValues(source["fans"], FanReading);
	        this.storage_temp_c = source["storage_temp_c"];
	        this.wifi_temp_c = source["wifi_temp_c"];
	        this.nvme_available = source["nvme_available"];
	        this.nvme_health_pct = source["nvme_health_pct"];
	        this.nvme_written_tb = source["nvme_written_tb"];
	        this.nvme_read_tb = source["nvme_read_tb"];
	        this.nvme_temp_c = source["nvme_temp_c"];
	        this.nvme_spare_pct = source["nvme_spare_pct"];
	        this.nvme_power_on_hours = source["nvme_power_on_hours"];
	        this.nvme_model = source["nvme_model"];
	        this.battery_present = source["battery_present"];
	        this.battery_cycle_count = source["battery_cycle_count"];
	        this.battery_max_cap_mah = source["battery_max_cap_mah"];
	        this.battery_design_cap_mah = source["battery_design_cap_mah"];
	        this.battery_health_pct = source["battery_health_pct"];
	        this.battery_temp_c = source["battery_temp_c"];
	        this.battery_power_w = source["battery_power_w"];
	        this.system_power_w = source["system_power_w"];
	        this.adapter_voltage_v = source["adapter_voltage_v"];
	        this.adapter_current_a = source["adapter_current_a"];
	        this.adapter_power_in_w = source["adapter_power_in_w"];
	        this.adapter_rated_w = source["adapter_rated_w"];
	        this.adapter_name = source["adapter_name"];
	        this.external_connected = source["external_connected"];
	        this.is_charging = source["is_charging"];
	        this.fully_charged = source["fully_charged"];
	        this.wifi_connected = source["wifi_connected"];
	        this.wifi_interface = source["wifi_interface"];
	        this.wifi_rssi = source["wifi_rssi"];
	        this.wifi_noise = source["wifi_noise"];
	        this.wifi_quality = source["wifi_quality"];
	        this.wifi_phy_mode = source["wifi_phy_mode"];
	        this.wifi_band = source["wifi_band"];
	        this.wifi_width_mhz = source["wifi_width_mhz"];
	        this.wifi_channel = source["wifi_channel"];
	        this.wifi_tx_rate_mbps = source["wifi_tx_rate_mbps"];
	        this.local_ipv4 = source["local_ipv4"];
	        this.public_ip = source["public_ip"];
	        this.public_geo = source["public_geo"];
	        this.public_isp = source["public_isp"];
	        this.public_country = source["public_country"];
	        this.proxy_summary = source["proxy_summary"];
	        this.proxy_addr = source["proxy_addr"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace macos {
	
	export class FDAStatus {
	    granted: boolean;
	    checked_paths: string[];
	    granted_paths?: string[];
	    denied_paths: string[];
	    settings_url: string;
	    app_bundle_path?: string;
	
	    static createFrom(source: any = {}) {
	        return new FDAStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.granted = source["granted"];
	        this.checked_paths = source["checked_paths"];
	        this.granted_paths = source["granted_paths"];
	        this.denied_paths = source["denied_paths"];
	        this.settings_url = source["settings_url"];
	        this.app_bundle_path = source["app_bundle_path"];
	    }
	}

}

export namespace main {
	
	export class AppInfo {
	    name: string;
	    version: string;
	    arch: string;
	    mole_root: string;
	    prefs_path: string;
	    license: string;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.arch = source["arch"];
	        this.mole_root = source["mole_root"];
	        this.prefs_path = source["prefs_path"];
	        this.license = source["license"];
	    }
	}
	export class PersistenceRemoveResult {
	    removed: number;
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new PersistenceRemoveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.removed = source["removed"];
	        this.warnings = source["warnings"];
	    }
	}

}

export namespace prefs {
	
	export class Preferences {
	    language: string;
	    theme: string;
	    weather_mode: string;
	    menu_bar_enabled: boolean;
	    menu_bar_show_metrics: boolean;
	    menu_bar_metrics: string[];
	    watchdog_enabled: boolean;
	    watchdog_interval_hours: number;
	    watchdog_min_free_gb: number;
	    disk_view_mode: string;
	    show_log_drawer: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Preferences(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.theme = source["theme"];
	        this.weather_mode = source["weather_mode"];
	        this.menu_bar_enabled = source["menu_bar_enabled"];
	        this.menu_bar_show_metrics = source["menu_bar_show_metrics"];
	        this.menu_bar_metrics = source["menu_bar_metrics"];
	        this.watchdog_enabled = source["watchdog_enabled"];
	        this.watchdog_interval_hours = source["watchdog_interval_hours"];
	        this.watchdog_min_free_gb = source["watchdog_min_free_gb"];
	        this.disk_view_mode = source["disk_view_mode"];
	        this.show_log_drawer = source["show_log_drawer"];
	    }
	}

}

export namespace runner {
	
	export class LogEntry {
	    timestamp: string;
	    task_id: string;
	    module: string;
	    level: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new LogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = source["timestamp"];
	        this.task_id = source["task_id"];
	        this.module = source["module"];
	        this.level = source["level"];
	        this.message = source["message"];
	    }
	}

}

export namespace services {
	
	export class CleanItem {
	    id: string;
	    source: string;
	    section: string;
	    path: string;
	    size_bytes: number;
	    size_known: boolean;
	    count: number;
	    covered_by?: string;
	    requires_sudo: boolean;
	    default_selected: boolean;
	    project_path?: string;
	    project_name?: string;
	    artifact_name?: string;
	    source_label?: string;
	    recent?: boolean;
	    age_label?: string;
	
	    static createFrom(source: any = {}) {
	        return new CleanItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.source = source["source"];
	        this.section = source["section"];
	        this.path = source["path"];
	        this.size_bytes = source["size_bytes"];
	        this.size_known = source["size_known"];
	        this.count = source["count"];
	        this.covered_by = source["covered_by"];
	        this.requires_sudo = source["requires_sudo"];
	        this.default_selected = source["default_selected"];
	        this.project_path = source["project_path"];
	        this.project_name = source["project_name"];
	        this.artifact_name = source["artifact_name"];
	        this.source_label = source["source_label"];
	        this.recent = source["recent"];
	        this.age_label = source["age_label"];
	    }
	}
	export class CleanAppGroup {
	    id: string;
	    name_zh: string;
	    name_en: string;
	    bundle_path?: string;
	    icon_data_url?: string;
	    source: string;
	    badge?: string;
	    total_bytes: number;
	    item_count: number;
	    requires_sudo: boolean;
	    items: CleanItem[];
	
	    static createFrom(source: any = {}) {
	        return new CleanAppGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name_zh = source["name_zh"];
	        this.name_en = source["name_en"];
	        this.bundle_path = source["bundle_path"];
	        this.icon_data_url = source["icon_data_url"];
	        this.source = source["source"];
	        this.badge = source["badge"];
	        this.total_bytes = source["total_bytes"];
	        this.item_count = source["item_count"];
	        this.requires_sudo = source["requires_sudo"];
	        this.items = this.convertValues(source["items"], CleanItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CleanExecuteResult {
	    freed_bytes: number;
	    items_cleaned: number;
	    categories: number;
	    system_included: boolean;
	    move_to_trash: boolean;
	    dry_run: boolean;
	    excluded_count: number;
	    skipped_running: number;
	    running_apps?: string[];
	    blocked_safe: number;
	    blocked_reasons?: string[];
	    failed_count: number;
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new CleanExecuteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.freed_bytes = source["freed_bytes"];
	        this.items_cleaned = source["items_cleaned"];
	        this.categories = source["categories"];
	        this.system_included = source["system_included"];
	        this.move_to_trash = source["move_to_trash"];
	        this.dry_run = source["dry_run"];
	        this.excluded_count = source["excluded_count"];
	        this.skipped_running = source["skipped_running"];
	        this.running_apps = source["running_apps"];
	        this.blocked_safe = source["blocked_safe"];
	        this.blocked_reasons = source["blocked_reasons"];
	        this.failed_count = source["failed_count"];
	        this.duration_ms = source["duration_ms"];
	    }
	}
	
	export class CleanPrecheckResult {
	    safe_count: number;
	    safe_bytes: number;
	    skipped_running: number;
	    running_apps: string[];
	    blocked_safe: number;
	    blocked_reasons: string[];
	    sudo_count: number;
	    whitelist_skip: number;
	
	    static createFrom(source: any = {}) {
	        return new CleanPrecheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.safe_count = source["safe_count"];
	        this.safe_bytes = source["safe_bytes"];
	        this.skipped_running = source["skipped_running"];
	        this.running_apps = source["running_apps"];
	        this.blocked_safe = source["blocked_safe"];
	        this.blocked_reasons = source["blocked_reasons"];
	        this.sudo_count = source["sudo_count"];
	        this.whitelist_skip = source["whitelist_skip"];
	    }
	}
	export class UnifiedCategory {
	    id: string;
	    name_zh: string;
	    name_en: string;
	    desc_zh: string;
	    desc_en: string;
	    risk: string;
	    total_bytes: number;
	    item_count: number;
	    requires_sudo: boolean;
	    apps: CleanAppGroup[];
	
	    static createFrom(source: any = {}) {
	        return new UnifiedCategory(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name_zh = source["name_zh"];
	        this.name_en = source["name_en"];
	        this.desc_zh = source["desc_zh"];
	        this.desc_en = source["desc_en"];
	        this.risk = source["risk"];
	        this.total_bytes = source["total_bytes"];
	        this.item_count = source["item_count"];
	        this.requires_sudo = source["requires_sudo"];
	        this.apps = this.convertValues(source["apps"], CleanAppGroup);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CleanScanResult {
	    categories: UnifiedCategory[];
	    total_bytes: number;
	    total_items: number;
	    category_count: number;
	    partial: boolean;
	    system_included: boolean;
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new CleanScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.categories = this.convertValues(source["categories"], UnifiedCategory);
	        this.total_bytes = source["total_bytes"];
	        this.total_items = source["total_items"];
	        this.category_count = source["category_count"];
	        this.partial = source["partial"];
	        this.system_included = source["system_included"];
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HistoryActions {
	    removed: number;
	    trashed: number;
	    skipped: number;
	    failed: number;
	    rebuilt: number;
	    other: number;
	
	    static createFrom(source: any = {}) {
	        return new HistoryActions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.removed = source["removed"];
	        this.trashed = source["trashed"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	        this.rebuilt = source["rebuilt"];
	        this.other = source["other"];
	    }
	}
	export class HistoryDeletion {
	    timestamp: string;
	    mode: string;
	    status: string;
	    size_kb?: number;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryDeletion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = source["timestamp"];
	        this.mode = source["mode"];
	        this.status = source["status"];
	        this.size_kb = source["size_kb"];
	        this.path = source["path"];
	    }
	}
	export class HistoryLogs {
	    operations: string;
	    deletions: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryLogs(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.operations = source["operations"];
	        this.deletions = source["deletions"];
	    }
	}
	export class HistorySession {
	    command: string;
	    run_id: string;
	    attribution: string;
	    started_at: string;
	    ended_at: string;
	    items: number;
	    size: string;
	    operation_count: number;
	    failed_tasks: number;
	    actions: HistoryActions;
	
	    static createFrom(source: any = {}) {
	        return new HistorySession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.run_id = source["run_id"];
	        this.attribution = source["attribution"];
	        this.started_at = source["started_at"];
	        this.ended_at = source["ended_at"];
	        this.items = source["items"];
	        this.size = source["size"];
	        this.operation_count = source["operation_count"];
	        this.failed_tasks = source["failed_tasks"];
	        this.actions = this.convertValues(source["actions"], HistoryActions);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HistoryResult {
	    logs: HistoryLogs;
	    limit: number;
	    sessions: HistorySession[];
	    deletions: HistoryDeletion[];
	
	    static createFrom(source: any = {}) {
	        return new HistoryResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.logs = this.convertValues(source["logs"], HistoryLogs);
	        this.limit = source["limit"];
	        this.sessions = this.convertValues(source["sessions"], HistorySession);
	        this.deletions = this.convertValues(source["deletions"], HistoryDeletion);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class OptimizeTaskResult {
	    action: string;
	    name: string;
	    name_zh: string;
	    outcome: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new OptimizeTaskResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.name = source["name"];
	        this.name_zh = source["name_zh"];
	        this.outcome = source["outcome"];
	        this.detail = source["detail"];
	    }
	}
	export class OptimizeExecuteResult {
	    results: OptimizeTaskResult[];
	    applied: number;
	    unchanged: number;
	    skipped: number;
	    attention: number;
	    failed: number;
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new OptimizeExecuteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.results = this.convertValues(source["results"], OptimizeTaskResult);
	        this.applied = source["applied"];
	        this.unchanged = source["unchanged"];
	        this.skipped = source["skipped"];
	        this.attention = source["attention"];
	        this.failed = source["failed"];
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OptimizeTask {
	    action: string;
	    name: string;
	    name_zh: string;
	    whitelist_name: string;
	    description: string;
	    desc_zh: string;
	    recommendation: string;
	    advice_zh: string;
	    advice_en: string;
	    requires_sudo: boolean;
	    whitelisted: boolean;
	    default_selected: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OptimizeTask(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.name = source["name"];
	        this.name_zh = source["name_zh"];
	        this.whitelist_name = source["whitelist_name"];
	        this.description = source["description"];
	        this.desc_zh = source["desc_zh"];
	        this.recommendation = source["recommendation"];
	        this.advice_zh = source["advice_zh"];
	        this.advice_en = source["advice_en"];
	        this.requires_sudo = source["requires_sudo"];
	        this.whitelisted = source["whitelisted"];
	        this.default_selected = source["default_selected"];
	    }
	}
	export class OptimizeScanResult {
	    tasks: OptimizeTask[];
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new OptimizeScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tasks = this.convertValues(source["tasks"], OptimizeTask);
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class SlimCandidate {
	    name: string;
	    path: string;
	    reclaimable_bytes: number;
	    team_id?: string;
	    running: boolean;
	    icon_data_url?: string;
	
	    static createFrom(source: any = {}) {
	        return new SlimCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.reclaimable_bytes = source["reclaimable_bytes"];
	        this.team_id = source["team_id"];
	        this.running = source["running"];
	        this.icon_data_url = source["icon_data_url"];
	    }
	}
	export class SlimFailure {
	    name: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new SlimFailure(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.reason = source["reason"];
	    }
	}
	export class SlimExecuteResult {
	    slimmed_count: number;
	    freed_bytes: number;
	    failed_count: number;
	    failed?: SlimFailure[];
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new SlimExecuteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slimmed_count = source["slimmed_count"];
	        this.freed_bytes = source["freed_bytes"];
	        this.failed_count = source["failed_count"];
	        this.failed = this.convertValues(source["failed"], SlimFailure);
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SlimScanResult {
	    supported: boolean;
	    apps: SlimCandidate[];
	    total_bytes: number;
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new SlimScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.apps = this.convertValues(source["apps"], SlimCandidate);
	        this.total_bytes = source["total_bytes"];
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SmartScanResult {
	    completed_at: string;
	    duration_ms: number;
	    scan_status: string;
	    status: statuscore.StreamUpdate;
	    clean: CleanScanResult;
	    disk_overview: analyzecore.ScanOutput;
	    clean_error?: string;
	    disk_error?: string;
	
	    static createFrom(source: any = {}) {
	        return new SmartScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.completed_at = source["completed_at"];
	        this.duration_ms = source["duration_ms"];
	        this.scan_status = source["scan_status"];
	        this.status = this.convertValues(source["status"], statuscore.StreamUpdate);
	        this.clean = this.convertValues(source["clean"], CleanScanResult);
	        this.disk_overview = this.convertValues(source["disk_overview"], analyzecore.ScanOutput);
	        this.clean_error = source["clean_error"];
	        this.disk_error = source["disk_error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StartupActionResult {
	    ok: boolean;
	    label: string;
	    enabled: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new StartupActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.label = source["label"];
	        this.enabled = source["enabled"];
	        this.message = source["message"];
	    }
	}
	export class StartupItem {
	    id: string;
	    label: string;
	    display_name: string;
	    app_name: string;
	    app_path?: string;
	    icon_data_url?: string;
	    scope: string;
	    plist_path?: string;
	    executable?: string;
	    command_line?: string;
	    trigger: string;
	    trigger_label: string;
	    start_interval?: number;
	    enabled: boolean;
	    running: boolean;
	    pid?: number;
	    process_count?: number;
	    memory_bytes: number;
	    cpu_percent: number;
	    is_zombie: boolean;
	    zombie_reason?: string;
	    requires_sudo: boolean;
	    can_toggle: boolean;
	    can_trash: boolean;
	    is_aera_self?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new StartupItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.display_name = source["display_name"];
	        this.app_name = source["app_name"];
	        this.app_path = source["app_path"];
	        this.icon_data_url = source["icon_data_url"];
	        this.scope = source["scope"];
	        this.plist_path = source["plist_path"];
	        this.executable = source["executable"];
	        this.command_line = source["command_line"];
	        this.trigger = source["trigger"];
	        this.trigger_label = source["trigger_label"];
	        this.start_interval = source["start_interval"];
	        this.enabled = source["enabled"];
	        this.running = source["running"];
	        this.pid = source["pid"];
	        this.process_count = source["process_count"];
	        this.memory_bytes = source["memory_bytes"];
	        this.cpu_percent = source["cpu_percent"];
	        this.is_zombie = source["is_zombie"];
	        this.zombie_reason = source["zombie_reason"];
	        this.requires_sudo = source["requires_sudo"];
	        this.can_toggle = source["can_toggle"];
	        this.can_trash = source["can_trash"];
	        this.is_aera_self = source["is_aera_self"];
	    }
	}
	export class StartupScanResult {
	    items: StartupItem[];
	    total_count: number;
	    running_count: number;
	    enabled_count: number;
	    zombie_count: number;
	    total_memory_bytes: number;
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new StartupScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], StartupItem);
	        this.total_count = source["total_count"];
	        this.running_count = source["running_count"];
	        this.enabled_count = source["enabled_count"];
	        this.zombie_count = source["zombie_count"];
	        this.total_memory_bytes = source["total_memory_bytes"];
	        this.duration_ms = source["duration_ms"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class UninstallApp {
	    name: string;
	    path: string;
	    bundle_id: string;
	    size_bytes: number;
	    size_display: string;
	    last_used: string;
	    last_used_epoch: number;
	    icon_data_url?: string;
	
	    static createFrom(source: any = {}) {
	        return new UninstallApp(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.bundle_id = source["bundle_id"];
	        this.size_bytes = source["size_bytes"];
	        this.size_display = source["size_display"];
	        this.last_used = source["last_used"];
	        this.last_used_epoch = source["last_used_epoch"];
	        this.icon_data_url = source["icon_data_url"];
	    }
	}
	export class UninstallExecuteRequest {
	    app_path: string;
	    bundle_id: string;
	    app_name: string;
	    paths: string[];
	    delete_mode: string;
	    brew_cask?: string;
	    requires_sudo: boolean;
	    dry_run: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UninstallExecuteRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.app_path = source["app_path"];
	        this.bundle_id = source["bundle_id"];
	        this.app_name = source["app_name"];
	        this.paths = source["paths"];
	        this.delete_mode = source["delete_mode"];
	        this.brew_cask = source["brew_cask"];
	        this.requires_sudo = source["requires_sudo"];
	        this.dry_run = source["dry_run"];
	    }
	}
	export class UninstallExecuteResult {
	    freed_bytes: number;
	    items_removed: number;
	    failed_count: number;
	    config_refs?: string[];
	    duration_ms: number;
	
	    static createFrom(source: any = {}) {
	        return new UninstallExecuteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.freed_bytes = source["freed_bytes"];
	        this.items_removed = source["items_removed"];
	        this.failed_count = source["failed_count"];
	        this.config_refs = source["config_refs"];
	        this.duration_ms = source["duration_ms"];
	    }
	}
	export class UninstallLeftover {
	    id: string;
	    kind: string;
	    path: string;
	    size_bytes: number;
	    requires_sudo: boolean;
	    default_selected: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UninstallLeftover(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.path = source["path"];
	        this.size_bytes = source["size_bytes"];
	        this.requires_sudo = source["requires_sudo"];
	        this.default_selected = source["default_selected"];
	    }
	}
	export class UninstallInspectResult {
	    name: string;
	    path: string;
	    bundle_id: string;
	    icon_data_url?: string;
	    running: boolean;
	    brew_cask?: string;
	    config_refs?: string[];
	    items: UninstallLeftover[];
	    total_bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new UninstallInspectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.bundle_id = source["bundle_id"];
	        this.icon_data_url = source["icon_data_url"];
	        this.running = source["running"];
	        this.brew_cask = source["brew_cask"];
	        this.config_refs = source["config_refs"];
	        this.items = this.convertValues(source["items"], UninstallLeftover);
	        this.total_bytes = source["total_bytes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class WhitelistConfig {
	    clean_file_path: string;
	    clean_patterns: string[];
	    optimize_file_path: string;
	    optimize_patterns: string[];
	    purge_file_path: string;
	    purge_paths: string[];
	
	    static createFrom(source: any = {}) {
	        return new WhitelistConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clean_file_path = source["clean_file_path"];
	        this.clean_patterns = source["clean_patterns"];
	        this.optimize_file_path = source["optimize_file_path"];
	        this.optimize_patterns = source["optimize_patterns"];
	        this.purge_file_path = source["purge_file_path"];
	        this.purge_paths = source["purge_paths"];
	    }
	}

}

export namespace statuscore {
	
	export class BatteryStatus {
	    percent: number;
	    status: string;
	    time_left: string;
	    health: string;
	    cycle_count: number;
	    capacity: number;
	
	    static createFrom(source: any = {}) {
	        return new BatteryStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.percent = source["percent"];
	        this.status = source["status"];
	        this.time_left = source["time_left"];
	        this.health = source["health"];
	        this.cycle_count = source["cycle_count"];
	        this.capacity = source["capacity"];
	    }
	}
	export class BluetoothDevice {
	    name: string;
	    connected: boolean;
	    battery: string;
	
	    static createFrom(source: any = {}) {
	        return new BluetoothDevice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.connected = source["connected"];
	        this.battery = source["battery"];
	    }
	}
	export class CPUStatus {
	    usage: number;
	    per_core: number[];
	    per_core_estimated: boolean;
	    load1: number;
	    load5: number;
	    load15: number;
	    core_count: number;
	    logical_cpu: number;
	    p_core_count: number;
	    e_core_count: number;
	
	    static createFrom(source: any = {}) {
	        return new CPUStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.usage = source["usage"];
	        this.per_core = source["per_core"];
	        this.per_core_estimated = source["per_core_estimated"];
	        this.load1 = source["load1"];
	        this.load5 = source["load5"];
	        this.load15 = source["load15"];
	        this.core_count = source["core_count"];
	        this.logical_cpu = source["logical_cpu"];
	        this.p_core_count = source["p_core_count"];
	        this.e_core_count = source["e_core_count"];
	    }
	}
	export class DiskIOStatus {
	    read_rate: number;
	    write_rate: number;
	
	    static createFrom(source: any = {}) {
	        return new DiskIOStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.read_rate = source["read_rate"];
	        this.write_rate = source["write_rate"];
	    }
	}
	export class DiskStatus {
	    mount: string;
	    device: string;
	    used: number;
	    total: number;
	    used_percent: number;
	    fstype: string;
	    external: boolean;
	    smart_status: string;
	    purgeable?: number;
	
	    static createFrom(source: any = {}) {
	        return new DiskStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mount = source["mount"];
	        this.device = source["device"];
	        this.used = source["used"];
	        this.total = source["total"];
	        this.used_percent = source["used_percent"];
	        this.fstype = source["fstype"];
	        this.external = source["external"];
	        this.smart_status = source["smart_status"];
	        this.purgeable = source["purgeable"];
	    }
	}
	export class GPUStatus {
	    name: string;
	    usage: number;
	    memory_used: number;
	    memory_total: number;
	    core_count: number;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new GPUStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.usage = source["usage"];
	        this.memory_used = source["memory_used"];
	        this.memory_total = source["memory_total"];
	        this.core_count = source["core_count"];
	        this.note = source["note"];
	    }
	}
	export class HardwareInfo {
	    model: string;
	    cpu_model: string;
	    total_ram: string;
	    disk_size: string;
	    os_version: string;
	    refresh_rate: string;
	
	    static createFrom(source: any = {}) {
	        return new HardwareInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.cpu_model = source["cpu_model"];
	        this.total_ram = source["total_ram"];
	        this.disk_size = source["disk_size"];
	        this.os_version = source["os_version"];
	        this.refresh_rate = source["refresh_rate"];
	    }
	}
	export class MemoryStatus {
	    used: number;
	    total: number;
	    available: number;
	    used_percent: number;
	    swap_used: number;
	    swap_total: number;
	    cached: number;
	    pressure: string;
	
	    static createFrom(source: any = {}) {
	        return new MemoryStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.used = source["used"];
	        this.total = source["total"];
	        this.available = source["available"];
	        this.used_percent = source["used_percent"];
	        this.swap_used = source["swap_used"];
	        this.swap_total = source["swap_total"];
	        this.cached = source["cached"];
	        this.pressure = source["pressure"];
	    }
	}
	export class ProcessAlert {
	    pid: number;
	    name: string;
	    command?: string;
	    cpu: number;
	    threshold: number;
	    window: string;
	    // Go type: time
	    triggered_at: any;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new ProcessAlert(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.cpu = source["cpu"];
	        this.threshold = source["threshold"];
	        this.window = source["window"];
	        this.triggered_at = this.convertValues(source["triggered_at"], null);
	        this.status = source["status"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProcessWatchConfig {
	    enabled: boolean;
	    cpu_threshold: number;
	    window: string;
	
	    static createFrom(source: any = {}) {
	        return new ProcessWatchConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.cpu_threshold = source["cpu_threshold"];
	        this.window = source["window"];
	    }
	}
	export class ZombieParent {
	    pid: number;
	    name: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new ZombieParent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.name = source["name"];
	        this.count = source["count"];
	    }
	}
	export class ProcessInfo {
	    pid: number;
	    ppid: number;
	    name: string;
	    command: string;
	    cpu: number;
	    memory: number;
	    memory_bytes?: number;
	
	    static createFrom(source: any = {}) {
	        return new ProcessInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.ppid = source["ppid"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.cpu = source["cpu"];
	        this.memory = source["memory"];
	        this.memory_bytes = source["memory_bytes"];
	    }
	}
	export class SensorReading {
	    label: string;
	    value: number;
	    unit: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new SensorReading(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.value = source["value"];
	        this.unit = source["unit"];
	        this.note = source["note"];
	    }
	}
	export class ThermalStatus {
	    cpu_temp: number;
	    gpu_temp: number;
	    battery_temp: number;
	    fan_speed: number;
	    fan_count: number;
	    system_power: number;
	    adapter_power: number;
	    battery_power: number;
	
	    static createFrom(source: any = {}) {
	        return new ThermalStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cpu_temp = source["cpu_temp"];
	        this.gpu_temp = source["gpu_temp"];
	        this.battery_temp = source["battery_temp"];
	        this.fan_speed = source["fan_speed"];
	        this.fan_count = source["fan_count"];
	        this.system_power = source["system_power"];
	        this.adapter_power = source["adapter_power"];
	        this.battery_power = source["battery_power"];
	    }
	}
	export class ProxyStatus {
	    enabled: boolean;
	    type: string;
	    host: string;
	
	    static createFrom(source: any = {}) {
	        return new ProxyStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.type = source["type"];
	        this.host = source["host"];
	    }
	}
	export class NetworkHistory {
	    rx_history: number[];
	    tx_history: number[];
	
	    static createFrom(source: any = {}) {
	        return new NetworkHistory(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rx_history = source["rx_history"];
	        this.tx_history = source["tx_history"];
	    }
	}
	export class NetworkStatus {
	    name: string;
	    rx_rate_mbs: number;
	    tx_rate_mbs: number;
	    ip: string;
	
	    static createFrom(source: any = {}) {
	        return new NetworkStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.rx_rate_mbs = source["rx_rate_mbs"];
	        this.tx_rate_mbs = source["tx_rate_mbs"];
	        this.ip = source["ip"];
	    }
	}
	export class MetricsSnapshot {
	    // Go type: time
	    collected_at: any;
	    host: string;
	    platform: string;
	    uptime: string;
	    uptime_seconds: number;
	    procs: number;
	    hardware: HardwareInfo;
	    health_score: number;
	    health_score_msg: string;
	    cpu: CPUStatus;
	    gpu: GPUStatus[];
	    memory: MemoryStatus;
	    disks: DiskStatus[];
	    trash_size: number;
	    trash_approx: boolean;
	    disk_io: DiskIOStatus;
	    network: NetworkStatus[];
	    network_history: NetworkHistory;
	    proxy: ProxyStatus;
	    batteries: BatteryStatus[];
	    thermal: ThermalStatus;
	    sensors: SensorReading[];
	    bluetooth: BluetoothDevice[];
	    top_processes: ProcessInfo[];
	    // Go type: time
	    process_collected_at?: any;
	    process_stale?: boolean;
	    zombie_count?: number;
	    zombie_parents: ZombieParent[];
	    zombie_parents_complete?: boolean;
	    process_watch: ProcessWatchConfig;
	    process_alerts: ProcessAlert[];
	
	    static createFrom(source: any = {}) {
	        return new MetricsSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.collected_at = this.convertValues(source["collected_at"], null);
	        this.host = source["host"];
	        this.platform = source["platform"];
	        this.uptime = source["uptime"];
	        this.uptime_seconds = source["uptime_seconds"];
	        this.procs = source["procs"];
	        this.hardware = this.convertValues(source["hardware"], HardwareInfo);
	        this.health_score = source["health_score"];
	        this.health_score_msg = source["health_score_msg"];
	        this.cpu = this.convertValues(source["cpu"], CPUStatus);
	        this.gpu = this.convertValues(source["gpu"], GPUStatus);
	        this.memory = this.convertValues(source["memory"], MemoryStatus);
	        this.disks = this.convertValues(source["disks"], DiskStatus);
	        this.trash_size = source["trash_size"];
	        this.trash_approx = source["trash_approx"];
	        this.disk_io = this.convertValues(source["disk_io"], DiskIOStatus);
	        this.network = this.convertValues(source["network"], NetworkStatus);
	        this.network_history = this.convertValues(source["network_history"], NetworkHistory);
	        this.proxy = this.convertValues(source["proxy"], ProxyStatus);
	        this.batteries = this.convertValues(source["batteries"], BatteryStatus);
	        this.thermal = this.convertValues(source["thermal"], ThermalStatus);
	        this.sensors = this.convertValues(source["sensors"], SensorReading);
	        this.bluetooth = this.convertValues(source["bluetooth"], BluetoothDevice);
	        this.top_processes = this.convertValues(source["top_processes"], ProcessInfo);
	        this.process_collected_at = this.convertValues(source["process_collected_at"], null);
	        this.process_stale = source["process_stale"];
	        this.zombie_count = source["zombie_count"];
	        this.zombie_parents = this.convertValues(source["zombie_parents"], ZombieParent);
	        this.zombie_parents_complete = source["zombie_parents_complete"];
	        this.process_watch = this.convertValues(source["process_watch"], ProcessWatchConfig);
	        this.process_alerts = this.convertValues(source["process_alerts"], ProcessAlert);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	
	
	
	export class StreamUpdate {
	    snapshot: MetricsSnapshot;
	    diagnosis: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new StreamUpdate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.snapshot = this.convertValues(source["snapshot"], MetricsSnapshot);
	        this.diagnosis = source["diagnosis"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

