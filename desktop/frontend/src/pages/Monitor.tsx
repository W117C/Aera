import React, { useEffect, useId, useMemo, useState } from 'react';
import {
  Activity,
  ArrowLeft,
  Bluetooth,
  Check,
  ChevronRight,
  Copy,
  Cpu,
  Fan,
  Globe,
  HardDrive,
  MemoryStick,
  Monitor as MonitorIcon,
  Search,
  Thermometer,
  Wifi,
  X,
  Zap,
} from 'lucide-react';
import { hwdetail, statuscore } from '../../wailsjs/go/models';
import { GetHardwareDetail, GetProcessDetails, LookupPublicIP } from '../../wailsjs/go/main/App';
import { Dict, Lang } from '../i18n';
import { formatBytes, formatRAMBytes, formatRateMBs } from '../utils/format';

export interface MonitorHistory {
  cpu: number[];
  mem: number[];
  diskRead: number[];
  diskWrite: number[];
}

export type MonitorDetailTab =
  | 'cpu'
  | 'gpu'
  | 'memory'
  | 'disk'
  | 'network'
  | 'thermal'
  | 'power'
  | 'processes';

interface MonitorPageProps {
  dict: Dict;
  lang?: Lang;
  status: statuscore.StreamUpdate | null;
  history: MonitorHistory;
  onBack: () => void;
  onOpenSpacePath?: (path: string) => void;
}

function levelColor(pct: number, warn = 70, danger = 88): string {
  if (pct >= danger) return 'var(--status-danger)';
  if (pct >= warn) return 'var(--status-warn)';
  return 'var(--c-pine)';
}

function tempColor(c: number): string {
  if (c >= 82) return 'var(--status-danger)';
  if (c >= 65) return 'var(--status-warn)';
  return 'var(--c-pine)';
}

function formatInterfaceName(name: string | undefined): string {
  if (!name) return '—';
  if (name === 'en0') return 'Wi-Fi · en0';
  if (name.startsWith('en')) return `网络接口 · ${name}`;
  if (name.startsWith('utun')) return `隧道 · ${name}`;
  return name;
}

function formatTB(tb: number): string {
  if (tb <= 0) return '—';
  if (tb >= 10) return `${tb.toFixed(1)} TB`;
  if (tb >= 1) return `${tb.toFixed(2)} TB`;
  return `${(tb * 1000).toFixed(0)} GB`;
}

/** Precision real-time SVG area chart with instrument gridlines, gradient fill & glowing live tip. */
const TelemetryWave: React.FC<{
  primary: number[];
  secondary?: number[];
  maxScale?: number;
  strokeColor: string;
  secondaryColor?: string;
  height?: number;
  rightTopLabel?: string;
}> = ({
  primary,
  secondary,
  maxScale,
  strokeColor,
  secondaryColor = '#67A7F5',
  height = 72,
  rightTopLabel,
}) => {
  const gradId = useId();
  const w = 320;
  const h = height;
  const padTop = 5;
  const padBot = 4;
  const usableH = h - padTop - padBot;

  const seriesA = primary.length > 1 ? primary : [0, primary[0] ?? 0];
  const seriesB = secondary && secondary.length > 1 ? secondary : null;

  const autoMax = Math.max(
    maxScale ?? 0,
    ...seriesA,
    ...(seriesB ?? [0]),
    maxScale ? maxScale : 0.05
  );
  const ceil = maxScale ?? autoMax * 1.15;

  const buildPath = (vals: number[]) => {
    const step = w / Math.max(1, vals.length - 1);
    const pts = vals.map((v, i) => {
      const x = i * step;
      const ratio = Math.max(0, Math.min(1, v / ceil));
      const y = padTop + (1 - ratio) * usableH;
      return { x, y };
    });
    const line = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
    const area = `${line} L${w},${h} L0,${h} Z`;
    return { line, area, last: pts[pts.length - 1] };
  };

  const a = buildPath(seriesA);
  const b = seriesB ? buildPath(seriesB) : null;

  return (
    <div className="relative w-full overflow-hidden rounded-xl" style={{ height, background: 'rgba(13, 18, 32, 0.36)' }}>
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" className="h-full w-full">
        <defs>
          <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={strokeColor} stopOpacity="0.34" />
            <stop offset="100%" stopColor={strokeColor} stopOpacity="0.02" />
          </linearGradient>
        </defs>

        {[0.25, 0.5, 0.75].map((r) => (
          <line
            key={r}
            x1="0"
            x2={w}
            y1={(padTop + r * usableH).toFixed(1)}
            y2={(padTop + r * usableH).toFixed(1)}
            stroke="rgba(244, 246, 250, 0.07)"
            strokeWidth="1"
          />
        ))}

        {b && (
          <path
            d={b.line}
            fill="none"
            stroke={secondaryColor}
            strokeOpacity="0.72"
            strokeWidth="1.4"
            strokeDasharray="3.5 2.5"
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
          />
        )}

        <path d={a.area} fill={`url(#${gradId})`} />
        <path
          d={a.line}
          fill="none"
          stroke={strokeColor}
          strokeWidth="1.75"
          strokeLinejoin="round"
          vectorEffect="non-scaling-stroke"
        />

        <circle cx={a.last.x} cy={a.last.y} r="2.6" fill={strokeColor} />
      </svg>

      {rightTopLabel && (
        <span
          className="pointer-events-none absolute right-2 top-1 font-mono text-[9.5px] tabular-nums"
          style={{ color: 'var(--text-muted)' }}
        >
          {rightTopLabel}
        </span>
      )}
    </div>
  );
};

export const MonitorPage: React.FC<MonitorPageProps> = ({
  dict,
  lang = 'zh-CN',
  status,
  history,
  onBack,
  onOpenSpacePath,
}) => {
  const snap = status?.snapshot;
  const [activeDetail, setActiveDetail] = useState<MonitorDetailTab | null>(null);
  const [procSort, setProcSort] = useState<'cpu' | 'memory'>('memory');
  const [procQuery, setProcQuery] = useState('');
  const [detailedProcs, setDetailedProcs] = useState<statuscore.ProcessInfo[]>([]);
  const [hw, setHw] = useState<hwdetail.HardwareDetail | null>(null);
  const [gpuHist, setGpuHist] = useState<number[]>([]);
  const [copiedKey, setCopiedKey] = useState<string>('');
  const [lastTickTime, setLastTickTime] = useState<string>('');
  const [ipQuerying, setIpQuerying] = useState(false);

  const handleLookupPublicIP = async () => {
    if (ipQuerying) return;
    setIpQuerying(true);
    try {
      const d = await LookupPublicIP();
      if (d) setHw(d);
    } catch {
      /* ignore */
    } finally {
      setIpQuerying(false);
    }
  };

  const handleCopy = (key: string, value: string) => {
    if (!value) return;
    void navigator.clipboard?.writeText(value);
    setCopiedKey(key);
    window.setTimeout(() => {
      setCopiedKey((prev) => (prev === key ? '' : prev));
    }, 1500);
  };

  // Poll high-precision native hardware detail every 1.0s (SMC, IOReport, NVMe SMART, CoreWLAN)
  useEffect(() => {
    let cancelled = false;
    let inFlight = false;
    const poll = async () => {
      if (inFlight) return;
      inFlight = true;
      try {
        const d = await GetHardwareDetail(false);
        if (cancelled || !d) return;
        setHw(d);
        const now = new Date();
        setLastTickTime(now.toTimeString().slice(0, 8));
        setGpuHist((prev) => {
          const next = [...prev, d.gpu_usage_pct ?? 0];
          return next.length > 42 ? next.slice(next.length - 42) : next;
        });
      } catch {
        /* ignore */
      } finally {
        inFlight = false;
      }
    };
    void poll();
    const id = window.setInterval(() => void poll(), 1000);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, []);

  // Escape closes detail inspector
  useEffect(() => {
    if (!activeDetail) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setActiveDetail(null);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [activeDetail]);

  // On-demand fast process details (~8ms) ONLY when inspecting CPU / Memory / Processes
  useEffect(() => {
    if (activeDetail !== 'cpu' && activeDetail !== 'memory' && activeDetail !== 'processes') {
      return;
    }
    const desiredSort: 'cpu' | 'memory' =
      activeDetail === 'memory' ? 'memory' : activeDetail === 'cpu' ? 'cpu' : procSort;

    let cancelled = false;
    const fetchProcs = async () => {
      try {
        const list = await GetProcessDetails(desiredSort, 24);
        if (!cancelled) setDetailedProcs(list ?? []);
      } catch {
        /* ignore */
      }
    };
    void fetchProcs();
    const id = window.setInterval(() => void fetchProcs(), 1500);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, [activeDetail, procSort]);

  const filteredDetailProcs = useMemo(() => {
    const base = detailedProcs.length > 0 ? detailedProcs : (snap?.top_processes ?? []);
    const q = procQuery.trim().toLowerCase();
    if (!q) return base;
    return base.filter(
      (p) =>
        p.name.toLowerCase().includes(q) ||
        (p.command && p.command.toLowerCase().includes(q)) ||
        String(p.pid).includes(q)
    );
  }, [detailedProcs, snap?.top_processes, procQuery]);

  const rootDisk = snap?.disks?.find((d) => d.mount === '/' || !d.external) ?? snap?.disks?.[0];
  const primaryNet =
    snap?.network?.find((n) => n.rx_rate_mbs > 0 || n.tx_rate_mbs > 0) ??
    snap?.network?.find((n) => n.name === 'en0') ??
    snap?.network?.[0];
  const primaryBat = snap?.batteries?.[0];
  const primaryGpu = snap?.gpu?.[0];
  const primaryFan = hw?.fans?.[0];

  const cpuPct = snap?.cpu.usage ?? 0;
  const gpuPct = hw && (hw.gpu_usage_pct > 0 || hw.gpu_freq_mhz > 0 || hw.gpu_power_w > 0)
    ? hw.gpu_usage_pct
    : (primaryGpu?.usage ?? 0);
  const memPct = snap?.memory.used_percent ?? 0;
  const diskPct = rootDisk?.used_percent ?? 0;

  const cpuTemp = hw?.cpu_temp_c || snap?.thermal.cpu_temp || 0;
  const cpuPeakTemp = hw?.cpu_peak_temp_c || cpuTemp;
  const gpuTemp = hw?.gpu_temp_c || snap?.thermal.gpu_temp || 0;
  const storageTemp = hw?.storage_temp_c || hw?.nvme_temp_c || 0;
  const wifiTemp = hw?.wifi_temp_c || 0;
  const batTemp = hw?.battery_temp_c || snap?.thermal.battery_temp || 0;
  const sysPowerW = hw?.system_power_w || snap?.thermal.system_power || 0;
  const batPowerW = hw ? hw.battery_power_w : Math.abs(snap?.thermal.battery_power ?? 0);
  const batHealthPct = primaryBat?.capacity || hw?.battery_health_pct || 0;
  const batCycles = primaryBat?.cycle_count || hw?.battery_cycle_count || 0;
  const adapterRatedW = hw?.adapter_rated_w || Math.round(snap?.thermal.adapter_power ?? 0);

  const cpuStroke = levelColor(cpuPct, 65, 85);
  const gpuStroke = levelColor(gpuPct, 65, 88);
  const memStroke =
    snap?.memory.pressure === 'critical'
      ? 'var(--status-danger)'
      : snap?.memory.pressure === 'warn'
        ? 'var(--status-warn)'
        : levelColor(memPct, 78, 92);
  const diskStroke = levelColor(diskPct, 80, 90);

  const pressureText = (p: string | undefined) => {
    if (p === 'critical') return dict.monitor.pressureCritical;
    if (p === 'warn') return dict.monitor.pressureWarn;
    return dict.monitor.pressureNormal;
  };

  const batteryStatusLabel = (st: string | undefined) => {
    if (hw?.external_connected && !hw.is_charging && !hw.fully_charged) return '已接电，未充电';
    const low = (st || '').toLowerCase();
    if (low.includes('charg') && !low.includes('discharg')) return dict.monitor.batteryCharging;
    if (low.includes('full') || low.includes('charged')) return dict.monitor.batteryFull;
    return dict.monitor.batteryDischarging;
  };

  const memTotal = snap?.memory.total ?? 1;
  const memCached = snap?.memory.cached ?? 0;
  const memActive = Math.max(0, (snap?.memory.used ?? 0) - memCached);
  const memActivePct = Math.min(100, (memActive / memTotal) * 100);
  const memCachedPct = Math.min(100 - memActivePct, (memCached / memTotal) * 100);

  const diskTotal = rootDisk?.total ?? 1;
  const diskFree = rootDisk ? Math.max(0, rootDisk.total - rootDisk.used) : 0;
  const diskPurgeable = rootDisk?.purgeable ?? 0;
  const diskPurgePct = Math.min(100 - diskPct, (diskPurgeable / diskTotal) * 100);

  const netRxHist = snap?.network_history?.rx_history ?? [];
  const netTxHist = snap?.network_history?.tx_history ?? [];
  const netPeakMBs = Math.max(...netRxHist, ...netTxHist, primaryNet?.rx_rate_mbs ?? 0, primaryNet?.tx_rate_mbs ?? 0);

  const localIPv4 = hw?.local_ipv4 || primaryNet?.ip || '';
  const proxySummary =
    hw?.proxy_summary ||
    (snap?.proxy?.enabled ? `${snap.proxy.type || 'PROXY'} · ${snap.proxy.host || '系统配置'}` : '');
  const proxyCopyVal = hw?.proxy_addr || snap?.proxy?.host || proxySummary;

  const wifiLinkSummary = hw?.wifi_connected
    ? [
        hw.wifi_phy_mode,
        hw.wifi_band,
        hw.wifi_tx_rate_mbps > 0 ? `${hw.wifi_tx_rate_mbps.toFixed(0)} Mbps` : '',
      ]
        .filter(Boolean)
        .join(' · ')
    : '';

  const perCore = snap?.cpu.per_core ?? [];
  const pCount = snap?.cpu.p_core_count ?? 0;
  const eCount = snap?.cpu.e_core_count ?? 0;
  const hasCoreTiers = pCount > 0 && eCount > 0 && pCount + eCount === perCore.length;

  const memStats = useMemo(() => {
    const arr = history.mem.length > 0 ? history.mem : [memPct];
    const min = Math.min(...arr);
    const max = Math.max(...arr);
    const avg = arr.reduce((a, b) => a + b, 0) / arr.length;
    return { min, max, avg };
  }, [history.mem, memPct]);

  const detailTabs: Array<{ id: MonitorDetailTab; label: string; icon: React.ReactNode }> = [
    { id: 'cpu', label: 'CPU', icon: <Cpu className="h-3.5 w-3.5" /> },
    { id: 'gpu', label: 'GPU', icon: <MonitorIcon className="h-3.5 w-3.5" /> },
    { id: 'memory', label: dict.monitor.memory, icon: <MemoryStick className="h-3.5 w-3.5" /> },
    { id: 'disk', label: dict.monitor.disk, icon: <HardDrive className="h-3.5 w-3.5" /> },
    { id: 'network', label: dict.monitor.network, icon: <Wifi className="h-3.5 w-3.5" /> },
    { id: 'thermal', label: '风扇与温控', icon: <Fan className="h-3.5 w-3.5" /> },
    { id: 'power', label: dict.monitor.power, icon: <Zap className="h-3.5 w-3.5" /> },
    { id: 'processes', label: dict.monitor.processes, icon: <Activity className="h-3.5 w-3.5" /> },
  ];

  const CardTitleButton: React.FC<{
    tab: MonitorDetailTab;
    icon: React.ReactNode;
    title: string;
    extra?: React.ReactNode;
  }> = ({ tab, icon, title, extra }) => (
    <button
      type="button"
      onClick={() => setActiveDetail(tab)}
      title={lang === 'zh-CN' ? `点击查看${title}完整详情` : `View ${title} details`}
      className="group -mx-1.5 flex min-w-0 cursor-pointer items-center gap-2 rounded-xl px-1.5 py-0.5 text-left transition hover:bg-[rgba(244,246,250,0.08)]"
    >
      {icon}
      <span className="truncate text-xs font-semibold text-[#F4F6FA]">{title}</span>
      {extra}
      <ChevronRight
        className="h-3.5 w-3.5 shrink-0 opacity-40 transition group-hover:translate-x-0.5 group-hover:opacity-100"
        style={{ color: 'var(--text-secondary)' }}
      />
    </button>
  );

  const CopyBtn: React.FC<{ id: string; text: string }> = ({ id, text }) => {
    if (!text) return null;
    const ok = copiedKey === id;
    return (
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          handleCopy(id, text);
        }}
        title="点击复制"
        className="inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-[10px] transition hover:bg-[rgba(244,246,250,0.12)]"
        style={{ color: ok ? 'var(--c-pine)' : 'var(--text-muted)' }}
      >
        {ok ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
        {ok ? '已复制' : ''}
      </button>
    );
  };

  return (
    <div className="mx-auto flex h-full w-full max-w-[1180px] flex-col gap-3">
      {/* Top Hardware Identity Strip */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={activeDetail ? () => setActiveDetail(null) : onBack}
            className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium transition hover:bg-[var(--bg-hover)]"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            {activeDetail ? '返回硬件总览' : dict.nav.back}
          </button>
          <span className="aera-legible text-sm font-semibold">{dict.monitor.title}</span>
          <span
            className="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 font-mono text-[10.5px] tabular-nums"
            style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
          >
            <span className="h-1.5 w-1.5 animate-pulse rounded-full" style={{ background: 'var(--c-pine)' }} />
            实时{lastTickTime ? ` · ${lastTickTime}` : ''}
          </span>
          {!activeDetail && (
            <span className="hidden text-[11px] lg:inline" style={{ color: 'var(--text-muted)' }}>
              点击卡片标题查看详情
            </span>
          )}
        </div>

        {snap && (
          <div className="aera-pill-bar flex flex-wrap items-center gap-2.5 rounded-full px-3.5 py-1 text-[11.5px] tabular-nums">
            <span className="font-medium text-[#F4F6FA]">{snap.hardware.cpu_model || snap.hardware.model}</span>
            <span style={{ color: 'var(--text-muted)' }}>·</span>
            <span style={{ color: 'var(--text-secondary)' }}>{formatRAMBytes(snap.memory.total)}</span>
            <span style={{ color: 'var(--text-muted)' }}>·</span>
            <span style={{ color: 'var(--text-secondary)' }}>{snap.hardware.os_version}</span>
            <span style={{ color: 'var(--text-muted)' }}>·</span>
            <span style={{ color: 'var(--text-secondary)' }}>
              {dict.monitor.uptime} {snap.uptime}
            </span>
            <span
              className="rounded-full px-2 py-0.5 text-[11px] font-semibold"
              style={{
                background: snap.health_score < 65 ? 'var(--status-danger-bg)' : 'var(--status-ok-bg)',
                color: snap.health_score < 65 ? 'var(--status-danger)' : 'var(--status-ok)',
              }}
            >
              {snap.health_score}/100
            </span>
          </div>
        )}
      </div>

      {!snap ? (
        <div className="aera-card flex flex-1 items-center justify-center rounded-3xl text-xs" style={{ color: 'var(--text-muted)' }}>
          正在采集硬件传感器数据…
        </div>
      ) : activeDetail ? (
        /* ==================== 8-DOMAIN RICH DETAIL INSPECTOR ==================== */
        <div className="flex min-h-0 flex-1 flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="aera-pill-bar flex flex-wrap items-center gap-0.5 rounded-full p-0.5 text-xs">
              {detailTabs.map((t) => {
                const active = activeDetail === t.id;
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => setActiveDetail(t.id)}
                    className="flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 font-medium transition"
                    style={{
                      background: active ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                      color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                    }}
                  >
                    {t.icon}
                    <span>{t.label}</span>
                  </button>
                );
              })}
            </div>

            <button
              type="button"
              onClick={() => setActiveDetail(null)}
              aria-label="Close detail"
              className="aera-btn-secondary flex h-8 w-8 cursor-pointer items-center justify-center rounded-full"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>

          <div className="aera-scroll flex-1 space-y-3 overflow-y-auto pr-1 pb-2">
            {/* ---------- 1. CPU DETAIL ---------- */}
            {activeDetail === 'cpu' && (
              <>
                <div className="aera-card space-y-4 rounded-3xl p-5">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div>
                      <div className="text-sm font-semibold text-[#F4F6FA]">
                        {snap.hardware.cpu_model || dict.monitor.cpu}
                      </div>
                      <div className="mt-0.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
                        {hasCoreTiers ? `${pCount} 性能核 + ${eCount} 能效核` : `${snap.cpu.core_count} 物理 / ${snap.cpu.logical_cpu} 逻辑核`}
                        {' · '}
                        {snap.procs} 个活跃进程
                      </div>
                    </div>
                    <span className="text-3xl font-semibold tabular-nums" style={{ color: cpuStroke }}>
                      {cpuPct.toFixed(1)}%
                    </span>
                  </div>

                  <TelemetryWave primary={history.cpu} maxScale={100} strokeColor={cpuStroke} height={104} rightTopLabel="100%" />

                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 text-xs tabular-nums">
                    <div className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                      <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>CPU 温度</div>
                      <div className="mt-1 flex items-baseline gap-1.5 font-semibold">
                        <span style={{ color: cpuTemp > 0 ? tempColor(cpuTemp) : 'var(--text-primary)' }}>
                          {cpuTemp > 0 ? `${cpuTemp.toFixed(0)}°C` : '—'}
                        </span>
                        {cpuPeakTemp > 0 && (
                          <span className="text-[11px] font-normal" style={{ color: 'var(--text-secondary)' }}>
                            · 最高 {cpuPeakTemp.toFixed(0)}°C
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                      <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>性能核心频率</div>
                      <div className="mt-1 font-mono font-semibold text-[#F4F6FA]">
                        {hw && hw.p_core_freq_ghz > 0 ? `${hw.p_core_freq_ghz.toFixed(2)} GHz` : '—'}
                        {hw && hw.p_core_max_ghz > 0 && (
                          <span className="ml-1.5 text-[10.5px] font-normal" style={{ color: 'var(--text-muted)' }}>
                            / {hw.p_core_max_ghz.toFixed(2)}
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                      <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>能效核心频率</div>
                      <div className="mt-1 font-mono font-semibold text-[#F4F6FA]">
                        {hw && hw.e_core_freq_ghz > 0 ? `${hw.e_core_freq_ghz.toFixed(2)} GHz` : '—'}
                        {hw && hw.e_core_max_ghz > 0 && (
                          <span className="ml-1.5 text-[10.5px] font-normal" style={{ color: 'var(--text-muted)' }}>
                            / {hw.e_core_max_ghz.toFixed(2)}
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                      <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>平均负载 (1 / 5 / 15m)</div>
                      <div className="mt-1 font-mono font-semibold text-[#F4F6FA]">
                        {snap.cpu.load1.toFixed(2)} · {snap.cpu.load5.toFixed(2)} · {snap.cpu.load15.toFixed(2)}
                      </div>
                    </div>
                  </div>
                </div>

                {perCore.length > 0 && (
                  <div className="aera-card rounded-3xl p-5">
                    <div className="mb-3 text-xs font-semibold text-[#F4F6FA]">每核实时负载明细</div>
                    <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                      {perCore.map((pct, idx) => {
                        const isP = hasCoreTiers && idx < pCount;
                        const label = hasCoreTiers
                          ? isP
                            ? `性能核 P${idx + 1}`
                            : `能效核 E${idx - pCount + 1}`
                          : `核心 #${idx + 1}`;
                        const barColor =
                          pct >= 85 ? 'var(--status-danger)' : isP ? '#67A7F5' : 'var(--c-pine)';
                        return (
                          <div
                            key={label}
                            className="rounded-2xl p-3 text-xs tabular-nums"
                            style={{ background: 'rgba(244, 246, 250, 0.04)', border: '1px solid var(--border-hairline)' }}
                          >
                            <div className="flex items-center justify-between">
                              <span style={{ color: 'var(--text-secondary)' }}>{label}</span>
                              <span className="font-semibold text-[#F4F6FA]">{pct.toFixed(1)}%</span>
                            </div>
                            <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244,246,250,0.08)' }}>
                              <div className="h-full rounded-full transition-all duration-300" style={{ width: `${Math.max(2, Math.min(100, pct))}%`, background: barColor }} />
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                )}

                <div className="aera-card rounded-3xl p-5">
                  <div className="mb-2.5 text-xs font-semibold text-[#F4F6FA]">CPU 占用排行（Top 12）</div>
                  <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                    {filteredDetailProcs.slice(0, 12).map((p) => (
                      <div key={`cpu-${p.pid}`} className="flex items-center justify-between gap-3 py-2 text-xs" style={{ borderColor: 'var(--border-hairline)' }}>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2">
                            <span className="truncate font-medium text-[#F4F6FA]">{p.name}</span>
                            <span className="font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>PID {p.pid}</span>
                          </div>
                          {p.command && (
                            <div className="truncate font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>{p.command}</div>
                          )}
                        </div>
                        <div className="flex shrink-0 items-center gap-4 tabular-nums">
                          <span className="font-semibold" style={{ color: p.cpu >= 80 ? 'var(--status-danger)' : '#67A7F5' }}>
                            {p.cpu.toFixed(1)}%
                          </span>
                          <span className="w-16 text-right" style={{ color: 'var(--text-secondary)' }}>
                            {formatRAMBytes(p.memory_bytes ?? 0)}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              </>
            )}

            {/* ---------- 2. GPU DETAIL ---------- */}
            {activeDetail === 'gpu' && (
              <div className="aera-card space-y-4 rounded-3xl p-5">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <div className="text-sm font-semibold text-[#F4F6FA]">
                      {primaryGpu ? `${primaryGpu.name}${primaryGpu.core_count ? ` · ${primaryGpu.core_count} 核` : ''}` : '图形处理器 (GPU)'}
                    </div>
                    <div className="mt-0.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
                      {primaryGpu?.note || 'Apple Silicon 统一内存图形架构 · IOReport 硬件直采'}
                    </div>
                  </div>
                  <span className="text-3xl font-semibold tabular-nums" style={{ color: gpuStroke }}>
                    {gpuPct.toFixed(1)}%
                  </span>
                </div>

                <TelemetryWave primary={gpuHist} maxScale={100} strokeColor="#E9A23B" height={116} rightTopLabel="100%" />

                <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 text-xs tabular-nums">
                  {[
                    { label: 'GPU 功耗', val: hw ? `${hw.gpu_power_w.toFixed(2)} W` : '—' },
                    { label: 'GPU 温度', val: gpuTemp > 0 ? `${gpuTemp.toFixed(1)} °C` : '—', color: gpuTemp > 0 ? tempColor(gpuTemp) : undefined },
                    {
                      label: '当前频率',
                      val: hw && hw.gpu_freq_mhz > 0 ? `${hw.gpu_freq_mhz.toFixed(0)} MHz` : '—',
                    },
                    {
                      label: '峰值频率',
                      val: hw && hw.gpu_max_freq_mhz > 0 ? `${hw.gpu_max_freq_mhz.toFixed(0)} MHz` : '—',
                    },
                  ].map((c) => (
                    <div key={c.label} className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                      <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>{c.label}</div>
                      <div className="mt-1 font-mono text-sm font-semibold" style={{ color: c.color ?? '#F4F6FA' }}>
                        {c.val}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* ---------- 3. MEMORY DETAIL ---------- */}
            {activeDetail === 'memory' && (
              <>
                <div className="aera-card space-y-4 rounded-3xl p-5">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex items-center gap-2.5">
                      <span className="text-sm font-semibold text-[#F4F6FA]">
                        {dict.monitor.memory} · {formatRAMBytes(snap.memory.total)}
                      </span>
                      <span
                        className="rounded-full px-2.5 py-0.5 text-[11px] font-medium"
                        style={{
                          background: snap.memory.pressure === 'critical' ? 'var(--status-danger-bg)' : snap.memory.pressure === 'warn' ? 'var(--status-warn-bg)' : 'var(--status-ok-bg)',
                          color: memStroke,
                        }}
                      >
                        {dict.monitor.pressure}：{pressureText(snap.memory.pressure)}
                      </span>
                    </div>
                    <span className="text-3xl font-semibold tabular-nums" style={{ color: memStroke }}>
                      {memPct.toFixed(1)}%
                    </span>
                  </div>

                  <div className="flex h-3 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244, 246, 250, 0.08)' }}>
                    <div className="h-full transition-all duration-300" style={{ width: `${memActivePct}%`, background: '#67A7F5' }} />
                    <div className="h-full transition-all duration-300" style={{ width: `${memCachedPct}%`, background: 'var(--c-pine)', opacity: 0.78 }} />
                  </div>

                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6 text-xs tabular-nums">
                    {[
                      { label: '物理总量', val: formatRAMBytes(snap.memory.total) },
                      { label: '应用与内核', val: formatRAMBytes(memActive) },
                      { label: '文件缓存', val: formatRAMBytes(snap.memory.cached) },
                      { label: '立即可用', val: formatRAMBytes(snap.memory.available) },
                      { label: '已用交换 (Swap)', val: `${formatRAMBytes(snap.memory.swap_used)}${snap.memory.swap_total ? ' / ' + formatRAMBytes(snap.memory.swap_total) : ''}` },
                      { label: '波动 (低/均/高)', val: `${memStats.min.toFixed(0)}% / ${memStats.avg.toFixed(0)}% / ${memStats.max.toFixed(0)}%` },
                    ].map((cell) => (
                      <div key={cell.label} className="rounded-2xl p-3" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                        <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>{cell.label}</div>
                        <div className="mt-1 font-semibold text-[#F4F6FA]">{cell.val}</div>
                      </div>
                    ))}
                  </div>

                  <TelemetryWave primary={history.mem} maxScale={100} strokeColor={memStroke} height={90} rightTopLabel="100%" />
                </div>

                <div className="aera-card rounded-3xl p-5">
                  <div className="mb-2.5 text-xs font-semibold text-[#F4F6FA]">内存占用排行（Top 15 · 按 RSS 排序）</div>
                  <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                    {filteredDetailProcs.slice(0, 15).map((p) => {
                      const memB = p.memory_bytes ?? 0;
                      const share = memTotal > 0 ? Math.min(100, (memB / memTotal) * 100) : p.memory;
                      return (
                        <div key={`mem-${p.pid}`} className="flex items-center justify-between gap-3 py-2 text-xs" style={{ borderColor: 'var(--border-hairline)' }}>
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-2">
                              <span className="truncate font-medium text-[#F4F6FA]">{p.name}</span>
                              <span className="font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>PID {p.pid}</span>
                            </div>
                            {p.command && (
                              <div className="truncate font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>{p.command}</div>
                            )}
                          </div>
                          <div className="flex shrink-0 items-center gap-3 tabular-nums">
                            <div className="hidden h-1.5 w-20 overflow-hidden rounded-full sm:block" style={{ background: 'rgba(244,246,250,0.08)' }}>
                              <div className="h-full rounded-full bg-[#67A7F5]" style={{ width: `${Math.max(2, Math.min(100, share * 2.5))}%` }} />
                            </div>
                            <span className="w-12 text-right text-[11px]" style={{ color: 'var(--text-muted)' }}>{share.toFixed(1)}%</span>
                            <span className="w-20 text-right font-semibold text-[#F4F6FA]">{formatRAMBytes(memB)}</span>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </div>
              </>
            )}

            {/* ---------- 4. DISK & NVMe S.M.A.R.T. DETAIL ---------- */}
            {activeDetail === 'disk' && (
              <>
                <div className="aera-card space-y-4 rounded-3xl p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <div className="text-sm font-semibold text-[#F4F6FA]">
                        存储与 S.M.A.R.T. 寿命诊断{hw?.nvme_model ? ` · ${hw.nvme_model}` : ''}
                      </div>
                      <div className="mt-0.5 text-xs tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                        可用空间 <strong className="text-[#F4F6FA]">{formatBytes(diskFree)}</strong> · 可清除{' '}
                        <strong className="text-[#F4F6FA]">{formatBytes(diskPurgeable)}</strong>
                      </div>
                    </div>
                    {hw?.nvme_available && (
                      <span
                        className="rounded-full px-3 py-1 text-xs font-semibold tabular-nums"
                        style={{
                          background: hw.nvme_health_pct >= 80 ? 'var(--status-ok-bg)' : 'var(--status-warn-bg)',
                          color: hw.nvme_health_pct >= 80 ? 'var(--status-ok)' : 'var(--status-warn)',
                        }}
                      >
                        硬盘健康度 {hw.nvme_health_pct}%
                      </span>
                    )}
                  </div>

                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 text-xs tabular-nums">
                    {[
                      { label: '废纸篓', val: formatBytes(snap.trash_size) },
                      { label: '读取速度', val: formatRateMBs(snap.disk_io.read_rate) },
                      { label: '写入速度', val: formatRateMBs(snap.disk_io.write_rate) },
                      { label: '硬盘健康度', val: hw?.nvme_available ? `${hw.nvme_health_pct}%` : '—' },
                      { label: '累计写入 (TBW)', val: hw?.nvme_available ? formatTB(hw.nvme_written_tb) : '—' },
                      { label: '累计读取 (TBR)', val: hw?.nvme_available ? formatTB(hw.nvme_read_tb) : '—' },
                      { label: '存储温度', val: storageTemp > 0 ? `${storageTemp.toFixed(0)} °C` : '—' },
                      {
                        label: '通电时长 / 备用块',
                        val: hw?.nvme_available ? `${hw.nvme_power_on_hours} h · ${hw.nvme_spare_pct}%` : '—',
                      },
                    ].map((cell) => (
                      <div key={cell.label} className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                        <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>{cell.label}</div>
                        <div className="mt-1 font-mono font-semibold text-[#F4F6FA]">{cell.val}</div>
                      </div>
                    ))}
                  </div>

                  <TelemetryWave
                    primary={history.diskRead}
                    secondary={history.diskWrite}
                    strokeColor="#67A7F5"
                    secondaryColor="#E9A23B"
                    height={92}
                    rightTopLabel={`${Math.max(1, ...history.diskRead, ...history.diskWrite).toFixed(0)} MB/s`}
                  />
                </div>

                <div className="aera-card rounded-3xl p-5">
                  <div className="mb-3 text-xs font-semibold text-[#F4F6FA]">
                    已挂载存储卷（{snap.disks?.length ?? 0}）
                  </div>
                  <div className="space-y-3">
                    {(snap.disks ?? []).map((d) => {
                      const freeBytes = Math.max(0, d.total - d.used);
                      return (
                        <div
                          key={`${d.device}-${d.mount}`}
                          className="rounded-2xl p-4 text-xs"
                          style={{ background: 'rgba(244, 246, 250, 0.04)', border: '1px solid var(--border-hairline)' }}
                        >
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-2">
                              <HardDrive className="h-4 w-4 text-[#67A7F5]" />
                              <span className="font-semibold text-[#F4F6FA]">{d.mount}</span>
                              <span className="rounded-full px-2 py-0.5 font-mono text-[10px]" style={{ background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }}>
                                {(d.fstype || 'APFS').toUpperCase()}
                              </span>
                              {d.external && (
                                <span className="rounded-full px-2 py-0.5 text-[10px]" style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}>
                                  外置存储
                                </span>
                              )}
                            </div>

                            {onOpenSpacePath && (
                              <button
                                type="button"
                                onClick={() => onOpenSpacePath(d.mount === '/' ? '__overview__' : d.mount)}
                                className="aera-btn-secondary cursor-pointer rounded-full px-3 py-1 text-[11px] font-medium"
                              >
                                前往「空间」可视化分析 →
                              </button>
                            )}
                          </div>

                          <div className="mt-2.5 h-2 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244, 246, 250, 0.08)' }}>
                            <div className="h-full rounded-full bg-[#67A7F5]" style={{ width: `${Math.min(100, d.used_percent)}%` }} />
                          </div>

                          <div className="mt-2 flex flex-wrap justify-between gap-2 text-[11px] tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                            <span>设备：{d.device}</span>
                            <span>
                              已用 {formatBytes(d.used)} / 共 {formatBytes(d.total)}（可用 {formatBytes(freeBytes)} · 可清除 {formatBytes(d.purgeable ?? 0)}）
                            </span>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </div>
              </>
            )}

            {/* ---------- 5. NETWORK, WI-FI LINK & PUBLIC IP DETAIL ---------- */}
            {activeDetail === 'network' && (
              <>
                <div className="aera-card space-y-4 rounded-3xl p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="text-sm font-semibold text-[#F4F6FA]">网络实时吞吐与链路详情</div>
                    <div className="flex flex-wrap items-center gap-3 text-xs tabular-nums">
                      <span>下行 <strong style={{ color: 'var(--c-pine)' }}>{formatRateMBs(primaryNet?.rx_rate_mbs)}</strong></span>
                      <span>上行 <strong className="text-[#67A7F5]">{formatRateMBs(primaryNet?.tx_rate_mbs)}</strong></span>
                      <span style={{ color: 'var(--text-muted)' }}>峰值 {formatRateMBs(netPeakMBs)}</span>
                      <button
                        type="button"
                        disabled={ipQuerying}
                        onClick={() => void handleLookupPublicIP()}
                        title="仅在点击时经 HTTPS 查询 ipwho.is 一次，默认零联网"
                        className="aera-btn-secondary cursor-pointer rounded-full px-3 py-1 text-[11px] font-medium transition hover:bg-[var(--bg-hover)] disabled:opacity-45"
                      >
                        {ipQuerying ? '查询中…' : hw?.public_ip ? '刷新公网 IP' : '查询公网 IP（HTTPS）'}
                      </button>
                    </div>
                  </div>
                  <TelemetryWave primary={netRxHist} secondary={netTxHist} strokeColor="#5FB89A" secondaryColor="#67A7F5" height={102} />

                  {/* Exact Network & Wi-Fi Detail Table (Public IP strictly opt-in over HTTPS) */}
                  <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 text-xs">
                    {[
                      { label: 'IPv4', val: localIPv4 || '未分配', copyId: 'ipv4', copyVal: localIPv4, mono: true },
                      { label: '公网 IP', val: hw?.public_ip || '未查询（点击右上角按需查）', copyId: 'pubip', copyVal: hw?.public_ip || '', mono: Boolean(hw?.public_ip) },
                      { label: '位置', val: hw?.public_geo || '—' },
                      { label: '运营商', val: hw?.public_isp || '—' },
                      { label: '代理', val: proxySummary || '未开启系统代理', copyId: 'proxy', copyVal: proxyCopyVal, mono: Boolean(proxySummary) },
                      {
                        label: '出口归属',
                        val: hw?.public_ip ? `${hw.public_ip}${hw.public_country ? ` · ${hw.public_country}` : ''}` : '—',
                        copyId: 'exit',
                        copyVal: hw?.public_ip || '',
                        mono: true,
                      },
                      {
                        label: 'Wi-Fi 信号',
                        val: hw?.wifi_connected ? `${hw.wifi_quality} · ${hw.wifi_rssi} dBm（底噪 ${hw.wifi_noise} dBm）` : '未连接 Wi-Fi',
                      },
                      {
                        label: '无线链路',
                        val: hw?.wifi_connected
                          ? `${wifiLinkSummary}${hw.wifi_width_mhz ? ` · ${hw.wifi_width_mhz} MHz` : ''}${hw.wifi_channel ? ` · Ch ${hw.wifi_channel}` : ''}`
                          : '—',
                      },
                    ].map((row) => (
                      <div
                        key={row.label}
                        className="flex items-center justify-between gap-3 rounded-2xl px-3.5 py-2.5"
                        style={{ background: 'rgba(244, 246, 250, 0.04)' }}
                      >
                        <span className="shrink-0 text-[11px]" style={{ color: 'var(--text-muted)' }}>
                          {row.label}
                        </span>
                        <div className="flex min-w-0 items-center gap-1.5">
                          <span className={`truncate font-semibold text-[#F4F6FA] ${row.mono ? 'font-mono' : ''}`}>
                            {row.val}
                          </span>
                          {row.copyId && row.copyVal && <CopyBtn id={row.copyId} text={row.copyVal} />}
                        </div>
                      </div>
                    ))}
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                  <div className="aera-card rounded-3xl p-5">
                    <div className="mb-3 flex items-center gap-2 text-xs font-semibold text-[#F4F6FA]">
                      <Globe className="h-4 w-4 text-[#67A7F5]" />
                      <span>活跃网络接口（{snap.network?.length ?? 0}）</span>
                    </div>
                    <div className="space-y-2 text-xs">
                      {(snap.network ?? []).map((n) => (
                        <div key={n.name} className="flex items-center justify-between rounded-2xl p-3" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                          <div>
                            <div className="font-semibold text-[#F4F6FA]">{formatInterfaceName(n.name)}</div>
                            <div className="mt-0.5 font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                              IP: {n.ip || '未分配'}
                            </div>
                          </div>
                          <div className="text-right font-mono text-[11px] tabular-nums">
                            <div style={{ color: 'var(--c-pine)' }}>↓ {formatRateMBs(n.rx_rate_mbs)}</div>
                            <div className="text-[#67A7F5]">↑ {formatRateMBs(n.tx_rate_mbs)}</div>
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>

                  <div className="aera-card rounded-3xl p-5 text-xs">
                    <div className="mb-2.5 flex items-center gap-2 font-semibold text-[#F4F6FA]">
                      <Bluetooth className="h-3.5 w-3.5 text-[#67A7F5]" />
                      <span>蓝牙外设（{snap.bluetooth?.length ?? 0}）</span>
                    </div>
                    {(snap.bluetooth ?? []).length === 0 ? (
                      <div style={{ color: 'var(--text-muted)' }}>暂未检测到已连接的蓝牙外设</div>
                    ) : (
                      <div className="space-y-2">
                        {(snap.bluetooth ?? []).map((bt) => (
                          <div key={bt.name} className="flex items-center justify-between rounded-xl px-3 py-2" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                            <span className="font-medium text-[#F4F6FA]">{bt.name}</span>
                            <span className="tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                              {bt.battery ? `${bt.battery}` : bt.connected ? '已连接' : '未连接'}
                            </span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              </>
            )}

            {/* ---------- 6. FANS & THERMAL DETAIL (READ-ONLY) ---------- */}
            {activeDetail === 'thermal' && (
              <>
                <div className="aera-card space-y-4 rounded-3xl p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <div className="text-sm font-semibold text-[#F4F6FA]">散热风扇与全机温度监测</div>
                      <div className="mt-0.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
                        只读 SMC 硬件传感器采集 · 由 macOS 系统自动温控调节
                      </div>
                    </div>
                    {primaryFan && (
                      <span
                        className="rounded-full px-3 py-1 text-xs font-semibold tabular-nums"
                        style={{
                          background: primaryFan.speed_pct >= 80 ? 'var(--status-warn-bg)' : 'var(--status-ok-bg)',
                          color: primaryFan.speed_pct >= 80 ? 'var(--status-warn)' : 'var(--status-ok)',
                        }}
                      >
                        转速 {primaryFan.speed_pct.toFixed(0)}%
                      </span>
                    )}
                  </div>

                  {/* Physical fans */}
                  {(hw?.fans ?? []).length > 0 ? (
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      {(hw?.fans ?? []).map((fan) => (
                        <div key={fan.index} className="rounded-2xl p-4 text-xs tabular-nums" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                          <div className="flex items-center justify-between">
                            <span className="font-semibold text-[#F4F6FA]">风扇 {fan.index}</span>
                            <span className="font-mono text-lg font-semibold text-[#F4F6FA]">
                              {fan.rpm.toFixed(0)} <span className="text-xs font-normal text-[#F4F6FA]/60">RPM</span>
                            </span>
                          </div>
                          <div className="mt-2.5 h-2 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244, 246, 250, 0.08)' }}>
                            <div
                              className="h-full rounded-full transition-all duration-300"
                              style={{
                                width: `${Math.max(2, Math.min(100, fan.speed_pct))}%`,
                                background: fan.speed_pct >= 80 ? 'var(--status-warn)' : 'var(--c-pine)',
                              }}
                            />
                          </div>
                          <div className="mt-2 flex justify-between text-[11px]" style={{ color: 'var(--text-muted)' }}>
                            <span>最低 {fan.min_rpm.toFixed(0)} RPM</span>
                            <span>转速 {fan.speed_pct.toFixed(0)}%</span>
                            <span>最高 {fan.max_rpm.toFixed(0)} RPM</span>
                          </div>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <div className="rounded-2xl p-4 text-xs" style={{ background: 'rgba(244, 246, 250, 0.04)', color: 'var(--text-secondary)' }}>
                      当前设备为无风扇被动散热架构（或 SMC 未上报风扇通道）。
                    </div>
                  )}

                  {/* Board Thermal Zones */}
                  <div className="grid grid-cols-2 gap-3 sm:grid-cols-5 text-xs tabular-nums">
                    {[
                      { label: 'CPU 温度', val: cpuTemp > 0 ? `${cpuTemp.toFixed(1)}°C` : '—', sub: cpuPeakTemp > 0 ? `最高 ${cpuPeakTemp.toFixed(0)}°C` : '', temp: cpuTemp },
                      { label: 'GPU 温度', val: gpuTemp > 0 ? `${gpuTemp.toFixed(1)}°C` : '—', sub: hw ? `${hw.gpu_power_w.toFixed(2)} W` : '', temp: gpuTemp },
                      { label: '存储温度', val: storageTemp > 0 ? `${storageTemp.toFixed(0)}°C` : '—', sub: 'NVMe / NAND', temp: storageTemp },
                      { label: 'Wi-Fi 温度', val: wifiTemp > 0 ? `${wifiTemp.toFixed(0)}°C` : '—', sub: '无线射频模块', temp: wifiTemp },
                      { label: '电池温度', val: batTemp > 0 ? `${batTemp.toFixed(1)}°C` : '—', sub: '电芯组', temp: batTemp },
                    ].map((z) => (
                      <div key={z.label} className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                        <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>{z.label}</div>
                        <div className="mt-1 font-mono text-base font-semibold" style={{ color: z.temp > 0 ? tempColor(z.temp) : '#F4F6FA' }}>
                          {z.val}
                        </div>
                        {z.sub && <div className="mt-0.5 text-[10px]" style={{ color: 'var(--text-muted)' }}>{z.sub}</div>}
                      </div>
                    ))}
                  </div>
                </div>

                {(snap.sensors ?? []).length > 0 && (
                  <div className="aera-card rounded-3xl p-5">
                    <div className="mb-3 flex items-center gap-2 text-xs font-semibold text-[#F4F6FA]">
                      <Thermometer className="h-4 w-4 text-[#E9A23B]" />
                      <span>其他系统传感器读数（{snap.sensors.length}）</span>
                    </div>
                    <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-4 text-xs tabular-nums">
                      {snap.sensors.map((s) => (
                        <div key={`${s.label}-${s.unit}`} className="rounded-2xl p-3" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                          <div className="truncate text-[10.5px]" style={{ color: 'var(--text-muted)' }}>{s.label}</div>
                          <div className="mt-1 font-semibold text-[#F4F6FA]">
                            {s.value.toFixed(1)} {s.unit}
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </>
            )}

            {/* ---------- 7. BATTERY & POWER DELIVERY DETAIL ---------- */}
            {activeDetail === 'power' && (
              <div className="aera-card space-y-4 rounded-3xl p-5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <div className="text-sm font-semibold text-[#F4F6FA]">电池健康与电源输入详情</div>
                    <div className="mt-0.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
                      {primaryBat ? batteryStatusLabel(primaryBat.status) : '桌面电源供电'}
                      {hw?.adapter_name ? ` · ${hw.adapter_name}` : ''}
                    </div>
                  </div>
                  <div className="flex items-center gap-2.5">
                    {batHealthPct > 0 && (
                      <span
                        className="rounded-full px-2.5 py-1 text-xs font-semibold tabular-nums"
                        style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                      >
                        健康 {batHealthPct.toFixed(0)}%
                      </span>
                    )}
                    {primaryBat && (
                      <span className="text-3xl font-semibold tabular-nums" style={{ color: 'var(--c-pine)' }}>
                        {primaryBat.percent.toFixed(0)}%
                      </span>
                    )}
                  </div>
                </div>

                {/* All 9 power telemetry fields from reference */}
                <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 text-xs tabular-nums">
                  {[
                    { label: '电池循环计数', val: batCycles > 0 ? `${batCycles}` : '—' },
                    {
                      label: '电池满充容量',
                      val: hw && hw.battery_max_cap_mah > 0 ? `${hw.battery_max_cap_mah} mAh` : '—',
                      sub: hw && hw.battery_design_cap_mah > 0 ? `设计容量 ${hw.battery_design_cap_mah} mAh` : '',
                    },
                    { label: '电池温度', val: batTemp > 0 ? `${batTemp.toFixed(1)} °C` : '—' },
                    { label: '电池功率', val: `${batPowerW.toFixed(2)} W` },
                    { label: '整机功耗', val: sysPowerW > 0 ? `${sysPowerW.toFixed(2)} W` : '—' },
                    { label: '电源输入电压', val: hw && hw.adapter_voltage_v > 0 ? `${hw.adapter_voltage_v.toFixed(2)} V` : '—' },
                    { label: '电源输入电流', val: hw && hw.adapter_current_a > 0 ? `${hw.adapter_current_a.toFixed(2)} A` : '—' },
                    { label: '电源输入功率', val: hw && hw.adapter_power_in_w > 0 ? `${hw.adapter_power_in_w.toFixed(2)} W` : '—' },
                    { label: '电源额定功率', val: adapterRatedW > 0 ? `${adapterRatedW} W` : '未接适配器' },
                  ].map((cell) => (
                    <div key={cell.label} className="rounded-2xl p-3.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                      <div className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>{cell.label}</div>
                      <div className="mt-1 font-mono text-sm font-semibold text-[#F4F6FA]">{cell.val}</div>
                      {cell.sub && <div className="mt-0.5 text-[10px]" style={{ color: 'var(--text-muted)' }}>{cell.sub}</div>}
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* ---------- 8. PROCESSES & ZOMBIES DETAIL ---------- */}
            {activeDetail === 'processes' && (
              <>
                {(snap.zombie_parents ?? []).length > 0 && (
                  <div className="aera-card rounded-3xl p-5 text-xs">
                    <div className="mb-2.5 flex items-center justify-between">
                      <span className="font-semibold text-[#F4F6FA]">
                        待回收子进程（僵尸进程）来源明细 · 共 {snap.zombie_count ?? 0} 个
                      </span>
                      <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                        父进程退出或重启后将自动释放
                      </span>
                    </div>
                    <div className="flex flex-wrap gap-2">
                      {snap.zombie_parents.map((zp) => (
                        <div
                          key={`${zp.pid}-${zp.name}`}
                          className="flex items-center gap-2 rounded-full px-3 py-1"
                          style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                        >
                          <span className="font-semibold">{zp.name}</span>
                          <span className="font-mono text-[10.5px]">PID {zp.pid}</span>
                          <span className="font-semibold tabular-nums">×{zp.count}</span>
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                <div className="aera-card rounded-3xl p-5">
                  <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => setProcSort('memory')}
                        className="cursor-pointer rounded-full px-3 py-1 text-xs font-medium transition"
                        style={{
                          background: procSort === 'memory' ? 'rgba(244, 246, 250, 0.16)' : 'rgba(244, 246, 250, 0.05)',
                          color: procSort === 'memory' ? 'var(--text-primary)' : 'var(--text-secondary)',
                        }}
                      >
                        按内存排序
                      </button>
                      <button
                        type="button"
                        onClick={() => setProcSort('cpu')}
                        className="cursor-pointer rounded-full px-3 py-1 text-xs font-medium transition"
                        style={{
                          background: procSort === 'cpu' ? 'rgba(244, 246, 250, 0.16)' : 'rgba(244, 246, 250, 0.05)',
                          color: procSort === 'cpu' ? 'var(--text-primary)' : 'var(--text-secondary)',
                        }}
                      >
                        按 CPU 排序
                      </button>
                    </div>

                    <div
                      className="flex items-center gap-1.5 rounded-full px-3 py-1 text-xs"
                      style={{ background: 'rgba(244, 246, 250, 0.06)', border: '1px solid var(--border-hairline)' }}
                    >
                      <Search className="h-3.5 w-3.5" style={{ color: 'var(--text-muted)' }} />
                      <input
                        type="search"
                        value={procQuery}
                        onChange={(e) => setProcQuery(e.target.value)}
                        placeholder="搜索进程名 / PID / 路径..."
                        className="w-44 bg-transparent text-[#F4F6FA] outline-none placeholder:text-[#F4F6FA]/35"
                      />
                    </div>
                  </div>

                  <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                    {filteredDetailProcs.slice(0, 20).map((p) => (
                      <div key={`all-${p.pid}`} className="flex items-center justify-between gap-3 py-2 text-xs" style={{ borderColor: 'var(--border-hairline)' }}>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2">
                            <span className="truncate font-semibold text-[#F4F6FA]">{p.name}</span>
                            <span className="font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                              PID {p.pid}{p.ppid ? ` · PPID ${p.ppid}` : ''}
                            </span>
                          </div>
                          {p.command && (
                            <div className="truncate font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                              {p.command}
                            </div>
                          )}
                        </div>
                        <div className="flex shrink-0 items-center gap-4 tabular-nums">
                          <span className="w-14 text-right font-semibold" style={{ color: p.cpu >= 80 ? 'var(--status-danger)' : p.cpu >= 40 ? 'var(--status-warn)' : 'var(--text-primary)' }}>
                            {p.cpu.toFixed(1)}%
                          </span>
                          <span className="w-20 text-right font-semibold text-[#F4F6FA]">
                            {p.memory_bytes ? formatRAMBytes(p.memory_bytes) : '—'}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              </>
            )}
          </div>
        </div>
      ) : (
        /* ==================== OVERVIEW DASHBOARD (7 HARDWARE CARDS + PROCESSES) ==================== */
        <div className="aera-scroll flex-1 space-y-3 overflow-y-auto pr-1 pb-2">
          {/* ROW 1: CPU (5 cols) + GPU (3 cols) + Memory (4 cols) */}
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-12">
            {/* CPU Telemetry Card */}
            <section className="aera-card flex flex-col justify-between gap-2.5 rounded-3xl p-4 lg:col-span-5">
              <div className="flex items-center justify-between gap-2">
                <CardTitleButton
                  tab="cpu"
                  icon={<Cpu className="h-4 w-4 shrink-0" style={{ color: cpuStroke }} />}
                  title={dict.monitor.cpu}
                  extra={
                    cpuTemp > 0 ? (
                      <span
                        className="rounded-full px-2 py-0.5 font-mono text-[10.5px] font-medium tabular-nums"
                        style={{ background: 'var(--bg-subtle)', color: tempColor(cpuTemp) }}
                      >
                        {cpuTemp.toFixed(0)}°C{cpuPeakTemp > cpuTemp + 0.5 ? ` · 峰值 ${cpuPeakTemp.toFixed(0)}°C` : ''}
                      </span>
                    ) : null
                  }
                />
                <span className="text-2xl font-semibold tracking-tight tabular-nums" style={{ color: cpuStroke }}>
                  {cpuPct.toFixed(1)}%
                </span>
              </div>

              <TelemetryWave primary={history.cpu} maxScale={100} strokeColor={cpuStroke} height={60} rightTopLabel="100%" />

              {perCore.length > 0 && (
                <div className="flex h-7 items-end gap-1">
                  {perCore.map((pct, idx) => {
                    const isP = hasCoreTiers && idx < pCount;
                    return (
                      <div
                        key={idx}
                        title={hasCoreTiers ? (isP ? `P${idx + 1}: ${pct.toFixed(0)}%` : `E${idx - pCount + 1}: ${pct.toFixed(0)}%`) : `#${idx + 1}: ${pct.toFixed(0)}%`}
                        className="flex h-full flex-1 items-end overflow-hidden rounded-sm"
                        style={{ background: 'rgba(244, 246, 250, 0.06)' }}
                      >
                        <div
                          className="w-full rounded-t-[2px] transition-all duration-300"
                          style={{
                            height: `${Math.max(8, Math.min(100, pct))}%`,
                            background: pct >= 85 ? 'var(--status-danger)' : isP ? '#67A7F5' : 'var(--c-pine)',
                          }}
                        />
                      </div>
                    );
                  })}
                </div>
              )}

              <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-[10.5px] tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                <span>
                  {hw && (hw.p_core_freq_ghz > 0 || hw.e_core_freq_ghz > 0)
                    ? `P ${hw.p_core_freq_ghz.toFixed(2)} GHz · E ${hw.e_core_freq_ghz.toFixed(2)} GHz`
                    : hasCoreTiers
                      ? `${pCount} 性能核 · ${eCount} 能效核`
                      : `${snap.cpu.logical_cpu} 核`}
                </span>
                <span style={{ color: 'var(--text-muted)' }}>
                  负载 {snap.cpu.load1.toFixed(2)} · {snap.cpu.load5.toFixed(2)}
                </span>
              </div>
            </section>

            {/* GPU Telemetry Card [NEW] */}
            <section className="aera-card flex flex-col justify-between gap-2.5 rounded-3xl p-4 lg:col-span-3">
              <div className="flex items-center justify-between gap-2">
                <CardTitleButton
                  tab="gpu"
                  icon={<MonitorIcon className="h-4 w-4 shrink-0 text-[#E9A23B]" />}
                  title="GPU"
                  extra={
                    gpuTemp > 0 ? (
                      <span
                        className="rounded-full px-2 py-0.5 font-mono text-[10.5px] font-medium tabular-nums"
                        style={{ background: 'var(--bg-subtle)', color: tempColor(gpuTemp) }}
                      >
                        {gpuTemp.toFixed(0)}°C
                      </span>
                    ) : null
                  }
                />
                <span className="text-2xl font-semibold tracking-tight tabular-nums" style={{ color: gpuStroke }}>
                  {gpuPct.toFixed(0)}%
                </span>
              </div>

              <TelemetryWave primary={gpuHist} maxScale={100} strokeColor="#E9A23B" height={78} rightTopLabel="100%" />

              <div className="flex items-center justify-between font-mono text-[10.5px] tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                <span>功耗 <strong className="text-[#F4F6FA]">{hw ? `${hw.gpu_power_w.toFixed(2)} W` : '—'}</strong></span>
                <span style={{ color: 'var(--text-muted)' }}>
                  {hw && hw.gpu_freq_mhz > 0 ? `${hw.gpu_freq_mhz.toFixed(0)} MHz` : primaryGpu?.core_count ? `${primaryGpu.core_count} 核` : '—'}
                </span>
              </div>
            </section>

            {/* Memory Telemetry Card */}
            <section className="aera-card flex flex-col justify-between gap-2.5 rounded-3xl p-4 lg:col-span-4">
              <div className="flex items-center justify-between gap-2">
                <CardTitleButton
                  tab="memory"
                  icon={<MemoryStick className="h-4 w-4 shrink-0 text-[#67A7F5]" />}
                  title={`${dict.monitor.memory} · ${formatRAMBytes(snap.memory.total)}`}
                  extra={
                    <span
                      className="rounded-full px-2 py-0.5 text-[10.5px] font-medium"
                      style={{
                        background:
                          snap.memory.pressure === 'critical'
                            ? 'var(--status-danger-bg)'
                            : snap.memory.pressure === 'warn'
                              ? 'var(--status-warn-bg)'
                              : 'var(--status-ok-bg)',
                        color: memStroke,
                      }}
                    >
                      {pressureText(snap.memory.pressure)}
                    </span>
                  }
                />
                <span className="text-2xl font-semibold tracking-tight tabular-nums" style={{ color: memStroke }}>
                  {memPct.toFixed(1)}%
                </span>
              </div>

              <div>
                <div className="flex h-2 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244, 246, 250, 0.08)' }}>
                  <div className="h-full transition-all duration-300" style={{ width: `${memActivePct}%`, background: snap.memory.pressure === 'critical' ? 'var(--status-danger)' : '#67A7F5' }} />
                  <div className="h-full transition-all duration-300" style={{ width: `${memCachedPct}%`, background: 'var(--c-pine)', opacity: 0.78 }} />
                </div>

                <div className="mt-2 grid grid-cols-4 gap-1.5 text-[10.5px] tabular-nums">
                  <div>
                    <div className="text-[9.5px]" style={{ color: 'var(--text-muted)' }}>{dict.monitor.memUsed}</div>
                    <div className="font-semibold text-[#F4F6FA]">{formatRAMBytes(snap.memory.used)}</div>
                  </div>
                  <div>
                    <div className="text-[9.5px]" style={{ color: 'var(--text-muted)' }}>{dict.monitor.cached}</div>
                    <div className="font-semibold text-[#F4F6FA]">{formatRAMBytes(snap.memory.cached)}</div>
                  </div>
                  <div>
                    <div className="text-[9.5px]" style={{ color: 'var(--text-muted)' }}>{dict.monitor.avail}</div>
                    <div className="font-semibold text-[#F4F6FA]">{formatRAMBytes(snap.memory.available)}</div>
                  </div>
                  <div>
                    <div className="text-[9.5px]" style={{ color: 'var(--text-muted)' }}>{dict.monitor.swap}</div>
                    <div className="font-semibold" style={{ color: snap.memory.swap_used > 2 * 1024 ** 3 ? 'var(--status-warn)' : 'var(--text-primary)' }}>
                      {formatRAMBytes(snap.memory.swap_used)}
                    </div>
                  </div>
                </div>
              </div>

              <TelemetryWave primary={history.mem} maxScale={100} strokeColor={memStroke} height={42} />
            </section>
          </div>

          {/* ROW 2: Disk & NVMe SMART (4) + Network & Wi-Fi/Geo (4) + Fans & Thermals (4) */}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            {/* Disk & NVMe SMART */}
            <section className="aera-card flex flex-col justify-between gap-2.5 rounded-3xl p-4">
              <div className="flex items-center justify-between gap-2">
                <CardTitleButton
                  tab="disk"
                  icon={<HardDrive className="h-4 w-4 shrink-0 text-[#67A7F5]" />}
                  title="可用空间"
                  extra={
                    hw?.nvme_available ? (
                      <span
                        className="rounded-full px-2 py-0.5 font-mono text-[10px] font-medium tabular-nums"
                        style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                      >
                        健康 {hw.nvme_health_pct}%
                      </span>
                    ) : null
                  }
                />
                <span className="text-lg font-semibold tabular-nums" style={{ color: diskStroke }}>
                  {rootDisk ? formatBytes(diskFree) : '—'}
                </span>
              </div>

              <div>
                <div className="flex h-2 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244, 246, 250, 0.08)' }}>
                  <div className="h-full transition-all duration-300" style={{ width: `${Math.min(100, diskPct)}%`, background: '#67A7F5' }} />
                  {diskPurgePct > 0.5 && (
                    <div className="h-full transition-all duration-300" style={{ width: `${diskPurgePct}%`, background: 'var(--c-pine)', opacity: 0.72 }} />
                  )}
                </div>
                <div className="mt-1.5 flex justify-between text-[10.5px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                  <span>已用 {diskPct.toFixed(0)}% · 废纸篓 {formatBytes(snap.trash_size)}</span>
                  <span>
                    {hw?.nvme_available ? `写入 ${formatTB(hw.nvme_written_tb)}` : ''}
                    {storageTemp > 0 ? ` · ${storageTemp.toFixed(0)}°C` : ''}
                  </span>
                </div>
              </div>

              <TelemetryWave
                primary={history.diskRead}
                secondary={history.diskWrite}
                strokeColor="#67A7F5"
                secondaryColor="#E9A23B"
                height={48}
                rightTopLabel={`${Math.max(1, ...history.diskRead, ...history.diskWrite).toFixed(0)} MB/s`}
              />

              <div className="flex items-center justify-between font-mono text-[10.5px] tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                <span>读 <strong className="text-[#F4F6FA]">{formatRateMBs(snap.disk_io.read_rate)}</strong></span>
                <span>写 <strong className="text-[#F4F6FA]">{formatRateMBs(snap.disk_io.write_rate)}</strong></span>
              </div>
            </section>

            {/* Network, Wi-Fi Link & Public Geo */}
            <section className="aera-card flex flex-col justify-between gap-2.5 rounded-3xl p-4">
              <div className="flex items-center justify-between gap-2">
                <CardTitleButton
                  tab="network"
                  icon={<Wifi className="h-4 w-4 shrink-0" style={{ color: 'var(--c-pine)' }} />}
                  title={hw?.wifi_connected ? 'Wi-Fi' : formatInterfaceName(primaryNet?.name)}
                  extra={
                    hw?.wifi_connected ? (
                      <span
                        className="rounded-full px-2 py-0.5 font-mono text-[10px] tabular-nums"
                        style={{ background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }}
                      >
                        {hw.wifi_quality} · {hw.wifi_rssi} dBm
                      </span>
                    ) : null
                  }
                />
                <span className="shrink-0 font-mono text-[10.5px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                  峰值 {formatRateMBs(netPeakMBs)}
                </span>
              </div>

              <TelemetryWave
                primary={netRxHist}
                secondary={netTxHist}
                strokeColor="#5FB89A"
                secondaryColor="#67A7F5"
                height={52}
              />

              <div className="space-y-1 text-[10.5px] tabular-nums">
                <div className="flex items-center justify-between">
                  <span style={{ color: 'var(--text-secondary)' }}>
                    ↓ <strong className="text-[#F4F6FA]">{formatRateMBs(primaryNet?.rx_rate_mbs)}</strong> · ↑{' '}
                    <strong className="text-[#F4F6FA]">{formatRateMBs(primaryNet?.tx_rate_mbs)}</strong>
                  </span>
                  <span className="truncate font-mono" style={{ color: 'var(--text-muted)' }}>
                    {wifiLinkSummary || localIPv4 || '—'}
                  </span>
                </div>
                <div className="flex items-center justify-between gap-2" style={{ color: 'var(--text-muted)' }}>
                  <span className="truncate font-mono">
                    {hw?.public_ip ? `${hw.public_ip}${hw.public_geo ? ` · ${hw.public_geo}` : ''}` : localIPv4 ? `IPv4 ${localIPv4}` : '—'}
                  </span>
                  {proxySummary && (
                    <span className="shrink-0 rounded-full px-1.5 py-0.5 text-[9.5px]" style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}>
                      {proxySummary.split(' · ')[0]}
                    </span>
                  )}
                </div>
              </div>
            </section>

            {/* Fans & Board Thermal Zones [NEW - Read-Only] */}
            <section className="aera-card flex flex-col justify-between gap-2.5 rounded-3xl p-4">
              <div className="flex items-center justify-between gap-2">
                <CardTitleButton
                  tab="thermal"
                  icon={<Fan className="h-4 w-4 shrink-0 text-[#E9A23B]" />}
                  title="风扇与温控"
                  extra={
                    primaryFan ? (
                      <span
                        className="rounded-full px-2 py-0.5 font-mono text-[10px] font-medium tabular-nums"
                        style={{
                          background: primaryFan.speed_pct >= 80 ? 'var(--status-warn-bg)' : 'var(--bg-subtle)',
                          color: primaryFan.speed_pct >= 80 ? 'var(--status-warn)' : 'var(--text-secondary)',
                        }}
                      >
                        转速 {primaryFan.speed_pct.toFixed(0)}%
                      </span>
                    ) : null
                  }
                />
                <span className="font-mono text-lg font-semibold tabular-nums text-[#F4F6FA]">
                  {primaryFan ? `${primaryFan.rpm.toFixed(0)}` : '0'}
                  <span className="ml-1 text-[10.5px] font-normal" style={{ color: 'var(--text-muted)' }}>RPM</span>
                </span>
              </div>

              <div>
                <div className="h-2 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244, 246, 250, 0.08)' }}>
                  <div
                    className="h-full rounded-full transition-all duration-300"
                    style={{
                      width: `${primaryFan ? Math.max(2, Math.min(100, primaryFan.speed_pct)) : 0}%`,
                      background: primaryFan && primaryFan.speed_pct >= 80 ? 'var(--status-warn)' : 'var(--c-pine)',
                    }}
                  />
                </div>
                <div className="mt-1 text-[10px]" style={{ color: 'var(--text-muted)' }}>
                  {primaryFan ? `风扇 1 · 系统自动调节（上限 ${primaryFan.max_rpm.toFixed(0)} RPM）` : '被动散热 / 静默待机'}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2 text-[11px] tabular-nums">
                <div className="flex items-center justify-between rounded-xl px-2.5 py-1.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                  <span style={{ color: 'var(--text-muted)' }}>存储温度</span>
                  <span className="font-mono font-semibold text-[#F4F6FA]">{storageTemp > 0 ? `${storageTemp.toFixed(0)}°C` : '—'}</span>
                </div>
                <div className="flex items-center justify-between rounded-xl px-2.5 py-1.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                  <span style={{ color: 'var(--text-muted)' }}>Wi-Fi 温度</span>
                  <span className="font-mono font-semibold text-[#F4F6FA]">{wifiTemp > 0 ? `${wifiTemp.toFixed(0)}°C` : '—'}</span>
                </div>
                <div className="flex items-center justify-between rounded-xl px-2.5 py-1.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                  <span style={{ color: 'var(--text-muted)' }}>CPU 温度</span>
                  <span className="font-mono font-semibold" style={{ color: cpuTemp > 0 ? tempColor(cpuTemp) : '#F4F6FA' }}>
                    {cpuTemp > 0 ? `${cpuTemp.toFixed(0)}°C` : '—'}
                  </span>
                </div>
                <div className="flex items-center justify-between rounded-xl px-2.5 py-1.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                  <span style={{ color: 'var(--text-muted)' }}>GPU 温度</span>
                  <span className="font-mono font-semibold" style={{ color: gpuTemp > 0 ? tempColor(gpuTemp) : '#F4F6FA' }}>
                    {gpuTemp > 0 ? `${gpuTemp.toFixed(0)}°C` : '—'}
                  </span>
                </div>
              </div>
            </section>
          </div>

          {/* ROW 3: Battery & Power Delivery (5 cols) + High-Usage Processes (7 cols) */}
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-12">
            {/* Battery & Power Delivery Card */}
            <section className="aera-card flex flex-col justify-between gap-2.5 rounded-3xl p-4 lg:col-span-5">
              <div className="flex items-center justify-between gap-2">
                <CardTitleButton
                  tab="power"
                  icon={<Zap className="h-4 w-4 shrink-0" style={{ color: 'var(--c-pine)' }} />}
                  title={dict.monitor.power}
                  extra={
                    batHealthPct > 0 ? (
                      <span
                        className="rounded-full px-2 py-0.5 text-[10px] font-medium tabular-nums"
                        style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                      >
                        健康 {batHealthPct.toFixed(0)}%
                      </span>
                    ) : null
                  }
                />
                <div className="flex items-baseline gap-2 tabular-nums">
                  {adapterRatedW > 0 && (
                    <span className="font-mono text-xs text-[#E9A23B]">⚡{adapterRatedW}W</span>
                  )}
                  {primaryBat && (
                    <span
                      className="text-xl font-semibold"
                      style={{
                        color: primaryBat.percent <= 20 ? 'var(--status-danger)' : primaryBat.percent <= 35 ? 'var(--status-warn)' : 'var(--c-pine)',
                      }}
                    >
                      {primaryBat.percent.toFixed(0)}%
                    </span>
                  )}
                </div>
              </div>

              {primaryBat && (
                <div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full" style={{ background: 'rgba(244, 246, 250, 0.08)' }}>
                    <div
                      className="h-full rounded-full transition-all duration-300"
                      style={{
                        width: `${Math.min(100, primaryBat.percent)}%`,
                        background: primaryBat.percent <= 20 ? 'var(--status-danger)' : primaryBat.percent <= 35 ? 'var(--status-warn)' : 'var(--c-pine)',
                      }}
                    />
                  </div>
                  <div className="mt-1 flex justify-between text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                    <span>{batteryStatusLabel(primaryBat.status)}</span>
                    <span>循环 {batCycles} 次{hw && hw.battery_max_cap_mah > 0 ? ` · ${hw.battery_max_cap_mah} mAh` : ''}</span>
                  </div>
                </div>
              )}

              <div className="grid grid-cols-3 gap-2 text-[10.5px] tabular-nums">
                {[
                  { k: '整机功耗', v: sysPowerW > 0 ? `${sysPowerW.toFixed(2)} W` : '—' },
                  { k: '电池功率', v: `${batPowerW.toFixed(2)} W` },
                  { k: '电池温度', v: batTemp > 0 ? `${batTemp.toFixed(0)}°C` : '—' },
                  { k: '输入电压', v: hw && hw.adapter_voltage_v > 0 ? `${hw.adapter_voltage_v.toFixed(2)} V` : '—' },
                  { k: '输入电流', v: hw && hw.adapter_current_a > 0 ? `${hw.adapter_current_a.toFixed(2)} A` : '—' },
                  { k: '输入功率', v: hw && hw.adapter_power_in_w > 0 ? `${hw.adapter_power_in_w.toFixed(2)} W` : '—' },
                ].map((m) => (
                  <div key={m.k} className="rounded-xl px-2.5 py-1.5" style={{ background: 'rgba(244, 246, 250, 0.04)' }}>
                    <div className="text-[9.5px]" style={{ color: 'var(--text-muted)' }}>{m.k}</div>
                    <div className="mt-0.5 font-mono font-semibold text-[#F4F6FA]">{m.v}</div>
                  </div>
                ))}
              </div>
            </section>

            {/* High-Usage Processes Card */}
            <section className="aera-card flex flex-col justify-between rounded-3xl p-4 lg:col-span-7">
              <div className="mb-2 flex items-center justify-between text-xs">
                <CardTitleButton
                  tab="processes"
                  icon={<Activity className="h-4 w-4 shrink-0 text-[#67A7F5]" />}
                  title={dict.monitor.processes}
                />
                <button
                  type="button"
                  onClick={() => setActiveDetail('processes')}
                  className="cursor-pointer rounded-full px-2.5 py-0.5 text-[10.5px] font-medium tabular-nums transition hover:opacity-85"
                  style={{
                    background: (snap.zombie_count ?? 0) >= 25 ? 'var(--status-warn-bg)' : 'var(--bg-subtle)',
                    color: (snap.zombie_count ?? 0) >= 25 ? 'var(--status-warn)' : 'var(--text-secondary)',
                  }}
                >
                  {(snap.zombie_count ?? 0) > 0
                    ? `${dict.monitor.zombies} ${snap.zombie_count}`
                    : dict.monitor.noZombies}
                </button>
              </div>

              <div className="space-y-1">
                {(snap.top_processes ?? []).slice(0, 6).map((p) => {
                  const barWidth = Math.min(100, Math.max(2, p.cpu));
                  const procColor =
                    p.cpu >= 80 ? 'var(--status-danger)' : p.cpu >= 40 ? 'var(--status-warn)' : '#67A7F5';
                  return (
                    <div
                      key={`${p.pid}-${p.name}`}
                      className="flex items-center justify-between gap-3 rounded-xl px-2.5 py-1.5 text-xs transition hover:bg-[var(--bg-subtle)]"
                    >
                      <div className="flex min-w-0 flex-1 items-center gap-2">
                        <span className="truncate font-medium text-[#F4F6FA]">{p.name}</span>
                        <span className="shrink-0 font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                          {p.pid}
                        </span>
                      </div>

                      <div className="flex shrink-0 items-center gap-3 tabular-nums">
                        <div className="hidden h-1.5 w-14 overflow-hidden rounded-full sm:block" style={{ background: 'rgba(244,246,250,0.08)' }}>
                          <div className="h-full rounded-full" style={{ width: `${barWidth}%`, background: procColor }} />
                        </div>
                        <span className="w-12 text-right font-semibold" style={{ color: p.cpu >= 80 ? 'var(--status-danger)' : 'var(--text-primary)' }}>
                          {p.cpu.toFixed(1)}%
                        </span>
                        <span className="w-16 text-right" style={{ color: 'var(--text-secondary)' }}>
                          {p.memory_bytes ? formatRAMBytes(p.memory_bytes) : '—'}
                        </span>
                      </div>
                    </div>
                  );
                })}
              </div>
            </section>
          </div>
        </div>
      )}
    </div>
  );
};
