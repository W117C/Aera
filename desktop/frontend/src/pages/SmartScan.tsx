import React from 'react';
import { motion } from 'framer-motion';
import { ArrowRight, ChevronRight, X } from 'lucide-react';
import { services, statuscore } from '../../wailsjs/go/models';
import { Dict, Lang } from '../i18n';
import { formatBytes } from '../utils/format';
import { isSleepyHour, localizeDiagnosis, ActiveWeather } from '../utils/weather';
import { MascotStage, MascotState } from '../components/MascotStage';
import { ViewRoute } from '../components/TopNav';

interface SmartScanProps {
  dict: Dict;
  lang: Lang;
  weather: ActiveWeather;
  status: statuscore.StreamUpdate | null;
  scanning: boolean;
  scanBusy: boolean;
  scanError: 'failed' | 'canceled' | null;
  progress: { stage: string; percent: number; detail: string } | null;
  result: services.SmartScanResult | null;
  onStartScan: () => void;
  onCancelScan: () => void;
  onNavigate: (route: ViewRoute) => void;
}

export const SmartScanPage: React.FC<SmartScanProps> = ({
  dict,
  lang,
  weather,
  status,
  scanning,
  scanBusy,
  scanError,
  progress,
  result,
  onStartScan,
  onCancelScan,
  onNavigate,
}) => {
  const snap = status?.snapshot ?? result?.status?.snapshot;
  const rootDisk = snap?.disks?.find((d) => d.mount === '/' || !d.external) ?? snap?.disks?.[0];
  const freeDiskBytes = rootDisk ? Math.max(0, rootDisk.total - rootDisk.used) : 0;

  const cpuPct = snap?.cpu?.usage ?? 0;
  const memPct = snap?.memory?.used_percent ?? 0;
  const diskPct = rootDisk?.used_percent ?? 0;

  const cpuHot = cpuPct >= 85;
  const cpuWarm = cpuPct >= 65 && !cpuHot;
  const memHot = memPct >= 88 || snap?.memory?.pressure === 'critical';
  const memWarm = (memPct >= 75 || snap?.memory?.pressure === 'warn') && !memHot;
  const diskHot = diskPct >= 90;
  const diskWarm = diskPct >= 80 && !diskHot;

  const isAlert = cpuHot || memHot || diskHot || (snap !== undefined && snap.health_score < 60);
  const outcome = scanError ?? result?.scan_status;
  const hasItems = Boolean(result && !result.clean_error && result.clean.total_items > 0);
  const sleepy = !scanning && !isAlert && !outcome && isSleepyHour();

  const mascotState: MascotState = scanning
    ? 'scanning'
    : isAlert || outcome === 'failed'
      ? 'alert'
      : outcome === 'complete'
        ? 'done'
        : sleepy
          ? 'sleepy'
          : 'idle';

  const stageLabel = () => {
    switch (progress?.stage) {
      case 'status':
        return dict.home.stageStatus;
      case 'clean':
        return dict.home.stageClean;
      case 'disk':
        return dict.home.stageDisk;
      default:
        return dict.home.scanning;
    }
  };

  const localizedDiag = localizeDiagnosis(status?.diagnosis, lang);

  const statusLine = () => {
    if (scanning) return stageLabel();
    if (outcome === 'failed' || outcome === 'canceled') return dict.home[outcome];
    if (result) {
      const count = `${result.clean.total_items} ${dict.clean.items}`;
      if (outcome !== 'complete') return hasItems ? `${dict.home.partial} · ${count}` : dict.home.partial;
      if (!hasItems) return dict.home.cleanState;
      return result.clean.total_bytes > 0 ? `${dict.home.reclaimable} · ${formatBytes(result.clean.total_bytes)}` : count;
    }
    if (sleepy) return dict.home.sleepyState;
    return localizedDiag;
  };

  const scoreColor = () => {
    if (!snap) return 'var(--text-primary)';
    if (snap.health_score < 60) return 'var(--status-danger)';
    if (snap.health_score < 80) return 'var(--status-warn)';
    return 'var(--text-primary)';
  };

  return (
    <div className="relative z-30 flex h-full flex-col items-center justify-between pb-4 pt-1">
      {/* Center Single-Focus Hero: Celestial Astrolabe -> Score -> Status -> Checkup CTA */}
      <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2">
        <MascotStage
          state={mascotState}
          weather={weather}
          healthScore={snap?.health_score ?? 95}
        />

        {/* Score */}
        <div className="aera-legible flex items-baseline gap-1.5 tabular-nums">
          <span className="text-5xl font-semibold tracking-tight leading-none" style={{ color: scoreColor() }}>
            {scanning ? `${progress?.percent ?? 12}%` : snap ? snap.health_score : '—'}
          </span>
          {!scanning && snap && (
            <span className="text-sm font-medium" style={{ color: 'var(--text-muted)' }}>
              / 100
            </span>
          )}
        </div>

        {/* Concise Localized Status Line */}
        <div
          role="status"
          className="aera-legible max-w-md truncate px-4 text-center text-[13px] font-medium"
          style={{
            color: isAlert || outcome === 'failed'
              ? 'var(--status-danger)'
              : outcome === 'partial'
                ? 'var(--status-warn)'
                : outcome === 'complete' ? 'var(--status-ok)' : 'var(--text-secondary)',
          }}
        >
          {statusLine()}
        </div>

        {/* Scanning progress hairline */}
        {scanning && (
          <div className="mt-0.5 h-1 w-44 overflow-hidden rounded-full" style={{ background: 'var(--bg-subtle)' }}>
            <motion.div
              className="h-full rounded-full"
              style={{ background: 'var(--c-snow)' }}
              initial={{ width: '8%' }}
              animate={{ width: `${Math.max(10, progress?.percent ?? 12)}%` }}
              transition={{ type: 'spring', stiffness: 120, damping: 20 }}
            />
          </div>
        )}

        {/* Primary Action Pill */}
        <div className="mt-4 flex items-center gap-2.5">
          {scanning ? (
            <motion.button
              type="button"
              whileTap={{ scale: 0.97 }}
              onClick={onCancelScan}
              className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-6 py-2.5 text-[13px] font-medium"
            >
              <X className="h-3.5 w-3.5" />
              {dict.home.cancel}
            </motion.button>
          ) : hasItems ? (
            <>
              <motion.button
                type="button"
                whileHover={{ scale: 1.02 }}
                whileTap={{ scale: 0.97 }}
                onClick={() => onNavigate('clean')}
                className="aera-btn-primary flex cursor-pointer items-center gap-2 rounded-full px-7 py-2.5 text-[13.5px] font-semibold shadow-md"
              >
                {dict.home.reviewClean}
                <ArrowRight className="h-4 w-4" />
              </motion.button>
              <motion.button
                type="button"
                whileTap={{ scale: 0.97 }}
                onClick={onStartScan}
                disabled={scanBusy}
                className="aera-btn-secondary cursor-pointer rounded-full px-5 py-2.5 text-[13px] font-medium"
              >
                {dict.home.rescan}
              </motion.button>
            </>
          ) : (
            <>
              <motion.button
                type="button"
                whileHover={{ scale: 1.02 }}
                whileTap={{ scale: 0.97 }}
                onClick={onStartScan}
                disabled={scanBusy}
                className="aera-btn-primary cursor-pointer rounded-full px-7 py-2.5 text-[13.5px] font-semibold shadow-md"
              >
                {outcome ? dict.home.rescan : dict.home.scan}
              </motion.button>
              <motion.button
                type="button"
                whileHover={{ scale: 1.02 }}
                whileTap={{ scale: 0.97 }}
                onClick={() => onNavigate('audit')}
                className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-5 py-2.5 text-[13px] font-medium"
              >
                {lang === 'zh-CN' ? 'AI 残留审计' : 'AI Audit'}
                <ArrowRight className="h-3.5 w-3.5" />
              </motion.button>
            </>
          )}
        </div>
      </div>

      {/* Bottom Quiet Status Capsule -> Full Hardware Monitor */}
      <motion.button
        type="button"
        whileHover={{ y: -1 }}
        whileTap={{ scale: 0.99 }}
        title={dict.home.statusPillTitle}
        onClick={() => onNavigate('monitor')}
        className="aera-card flex shrink-0 cursor-pointer items-center gap-4 rounded-full px-5 py-2 text-xs font-medium tabular-nums"
      >
        <span className="flex items-center gap-2">
          <span
            className="h-2 w-2 rounded-full"
            style={{
              background: isAlert
                ? 'var(--status-danger)'
                : cpuWarm || memWarm || diskWarm
                  ? 'var(--status-warn)'
                  : 'var(--status-ok)',
            }}
          />
          <span style={{ color: 'var(--text-secondary)' }}>CPU</span>
          <span
            className="font-semibold"
            style={{
              color: cpuHot
                ? 'var(--status-danger)'
                : cpuWarm
                  ? 'var(--status-warn)'
                  : 'var(--text-primary)',
            }}
          >
            {snap ? `${cpuPct.toFixed(0)}%` : '—'}
          </span>
        </span>

        <span className="h-3 w-px" style={{ background: 'var(--border-hairline)' }} />

        <span className="flex items-center gap-1.5">
          <span style={{ color: 'var(--text-secondary)' }}>{dict.monitor.memory}</span>
          <span
            className="font-semibold"
            style={{
              color: memHot
                ? 'var(--status-danger)'
                : memWarm
                  ? 'var(--status-warn)'
                  : 'var(--text-primary)',
            }}
          >
            {snap ? `${memPct.toFixed(0)}%` : '—'}
          </span>
        </span>

        <span className="h-3 w-px" style={{ background: 'var(--border-hairline)' }} />

        <span className="flex items-center gap-1.5">
          <span style={{ color: 'var(--text-secondary)' }}>{dict.home.free}</span>
          <span
            className="font-semibold"
            style={{
              color: diskHot
                ? 'var(--status-danger)'
                : diskWarm
                  ? 'var(--status-warn)'
                  : 'var(--text-primary)',
            }}
          >
            {rootDisk ? formatBytes(freeDiskBytes) : '—'}
          </span>
        </span>

        <ChevronRight className="h-3.5 w-3.5" style={{ color: 'var(--text-muted)' }} />
      </motion.button>
    </div>
  );
};
