import React, { useEffect, useMemo, useState } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import {
  AppWindow,
  Check,
  ChevronDown,
  ChevronRight,
  Code2,
  Folder,
  FolderOpen,
  Globe,
  HardDrive,
  Lock,
  MessageCircle,
  Package,
  RefreshCw,
  Shield,
  ShieldCheck,
  ShieldPlus,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react';
import { services } from '../../wailsjs/go/models';
import { Dict, Lang } from '../i18n';
import { formatBytes, shortenHome } from '../utils/format';
import { ActiveWeather } from '../utils/weather';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { MascotStage, MascotState } from '../components/MascotStage';

export interface CleanScanStageStatus {
  clean: boolean;
  purge: boolean;
  installer: boolean;
}

interface CleanPageProps {
  dict: Dict;
  lang: Lang;
  weather: ActiveWeather;
  healthScore: number;
  homeDir: string;
  scanResult: services.CleanScanResult | null;
  scanning: boolean;
  executing: boolean;
  progressSection: string;
  stageDone: CleanScanStageStatus;
  lastExecResult: services.CleanExecuteResult | null;
  onScan: (includeSystem: boolean) => void;
  onCancel: () => void;
  onPrecheck: (selectedIDs: string[]) => Promise<services.CleanPrecheckResult>;
  onExecute: (selectedIDs: string[], includeSystem: boolean, moveToTrash: boolean, dryRun: boolean) => void;
  onOpenTrash: () => void;
  onOpenAudit: () => void;
  onReveal: (path: string) => void;
  onAddWhitelist: (path: string) => Promise<void>;
}

const PATH_PAGE_SIZE = 40;

function categoryIcon(id: string) {
  switch (id) {
    case 'system':
      return <HardDrive className="h-4 w-4" />;
    case 'ai':
      return <Sparkles className="h-4 w-4" />;
    case 'dev':
      return <Code2 className="h-4 w-4" />;
    case 'comm':
      return <MessageCircle className="h-4 w-4" />;
    case 'browser':
      return <Globe className="h-4 w-4" />;
    case 'apps':
      return <AppWindow className="h-4 w-4" />;
    case 'installer':
      return <Package className="h-4 w-4" />;
    default:
      return <Folder className="h-4 w-4" />;
  }
}

export const CleanPage: React.FC<CleanPageProps> = ({
  dict,
  lang,
  weather,
  healthScore,
  homeDir,
  scanResult,
  scanning,
  executing,
  progressSection,
  stageDone,
  lastExecResult,
  onScan,
  onCancel,
  onPrecheck,
  onExecute,
  onOpenTrash,
  onOpenAudit,
  onReveal,
  onAddWhitelist,
}) => {
  const prefersReduced = Boolean(useReducedMotion());
  const [includeSystem, setIncludeSystem] = useState(false);
  const [moveToTrash, setMoveToTrash] = useState(true);
  const [precheck, setPrecheck] = useState<services.CleanPrecheckResult | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [expandedCats, setExpandedCats] = useState<Set<string>>(new Set());
  const [expandedApps, setExpandedApps] = useState<Set<string>>(new Set());
  const [pathLimits, setPathLimits] = useState<Record<string, number>>({});
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [toastMsg, setToastMsg] = useState<string | null>(null);

  // Sync checkboxes whenever a new unified scan completes (honoring Stage 1 default rules).
  useEffect(() => {
    if (!scanResult) return;
    const next = new Set<string>();
    const openFirst = new Set<string>();
    scanResult.categories.forEach((cat, idx) => {
      if (idx === 0) openFirst.add(cat.id);
      for (const app of cat.apps) {
        for (const item of app.items) {
          if (item.default_selected) next.add(item.id);
        }
      }
    });
    setSelectedIds(next);
    setExpandedCats(openFirst);
    setExpandedApps(new Set()); // Level 3 file paths default collapsed
    setPathLimits({});
  }, [scanResult]);

  const stats = useMemo(() => {
    if (!scanResult) return { selectedBytes: 0, selectedCount: 0, hasSudo: false, allIds: [] as string[] };
    let selectedBytes = 0;
    let selectedCount = 0;
    let hasSudo = false;
    const allIds: string[] = [];

    for (const cat of scanResult.categories) {
      for (const app of cat.apps) {
        for (const item of app.items) {
          allIds.push(item.id);
          if (selectedIds.has(item.id)) {
            if (item.requires_sudo) hasSudo = true;
            if (!item.covered_by) {
              if (item.size_known && item.size_bytes > 0) selectedBytes += item.size_bytes;
              selectedCount += item.count > 0 ? item.count : 1;
            }
          }
        }
      }
    }
    return { selectedBytes, selectedCount, hasSudo, allIds };
  }, [scanResult, selectedIds]);

  const toggleIDs = (ids: string[], checkAll: boolean) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      for (const id of ids) {
        if (checkAll) next.add(id);
        else next.delete(id);
      }
      return next;
    });
  };

  const toggleItem = (id: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSet = (setter: React.Dispatch<React.SetStateAction<Set<string>>>, id: string) => {
    setter((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const handleWhitelist = async (item: services.CleanItem) => {
    await onAddWhitelist(item.path);
    setSelectedIds((prev) => {
      const next = new Set(prev);
      next.delete(item.id);
      return next;
    });
    setToastMsg(`${dict.clean.whitelisted} · ${shortenHome(item.path, homeDir)}`);
    setTimeout(() => setToastMsg(null), 3000);
  };

  const riskBadge = (risk: string) => {
    if (risk === 'safe') {
      return { label: dict.clean.riskSafe, color: 'var(--status-ok)', bg: 'var(--status-ok-bg)' };
    }
    if (risk === 'rebuild') {
      return { label: dict.clean.riskRebuild, color: 'var(--status-ok)', bg: 'var(--status-ok-bg)' };
    }
    if (risk === 'admin') {
      return { label: dict.clean.riskAdmin, color: 'var(--status-warn)', bg: 'var(--status-warn-bg)' };
    }
    return { label: dict.clean.riskReview, color: 'var(--status-warn)', bg: 'var(--status-warn-bg)' };
  };

  const busy = scanning || executing;
  const scanSize = (bytes: number, items: number) =>
    bytes === 0 && items > 0 ? dict.clean.sizeUnknown : formatBytes(bytes);
  const cornerMascotState: MascotState = busy ? 'scanning' : lastExecResult ? 'done' : 'idle';

  return (
    <div className="mx-auto flex h-full w-full max-w-5xl flex-col gap-3.5">
      {/* Top Hero Summary Bar: Reclaimable Total + Selected Size + ONE Primary Clean Button + Corner Mascot */}
      <div className="aera-card relative flex flex-wrap items-center justify-between gap-4 rounded-3xl px-5 py-4">
        <div className="flex flex-wrap items-center gap-6">
          <div>
            <div className="text-[11px] font-medium" style={{ color: 'var(--text-secondary)' }}>
              {dict.clean.reclaimableTotal}
            </div>
            <div className="mt-0.5 text-2xl font-semibold tracking-tight tabular-nums">
              {scanResult ? scanSize(scanResult.total_bytes, scanResult.total_items) : '—'}
            </div>
          </div>

          <div className="h-8 w-px" style={{ background: 'var(--border-hairline)' }} />

          <div>
            <div className="text-[11px] font-medium" style={{ color: 'var(--text-secondary)' }}>
              {dict.clean.selectedSize}
            </div>
            <div className="mt-0.5 flex items-baseline gap-2 tabular-nums">
              <span className="text-xl font-semibold" style={{ color: 'var(--status-ok)' }}>
                {scanResult ? scanSize(stats.selectedBytes, stats.selectedCount) : '—'}
              </span>
              {scanResult && (
                <span className="text-xs" style={{ color: 'var(--text-muted)' }}>
                  {stats.selectedCount} {dict.clean.items}
                </span>
              )}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-3">
          {busy ? (
            <button
              type="button"
              onClick={onCancel}
              className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-5 py-2.5 text-xs font-medium"
            >
              <X className="h-3.5 w-3.5" />
              {dict.clean.cancel}
            </button>
          ) : scanResult && scanResult.categories.length > 0 ? (
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={selectedIds.size === 0}
                onClick={() => onExecute(Array.from(selectedIds), includeSystem, moveToTrash, true)}
                title="只做五重安全护栏与运行中应用预检，不删除任何文件"
                className="aera-btn-secondary cursor-pointer rounded-full px-3.5 py-2.5 text-xs font-medium transition hover:bg-[var(--bg-hover)] disabled:cursor-not-allowed disabled:opacity-35"
              >
                模拟试跑
              </button>
              <button
                type="button"
                disabled={selectedIds.size === 0}
                onClick={async () => {
                  try {
                    const p = await onPrecheck(Array.from(selectedIds));
                    setPrecheck(p);
                  } catch {
                    setPrecheck(null);
                  }
                  setConfirmOpen(true);
                }}
                className="aera-btn-primary cursor-pointer rounded-full px-6 py-2.5 text-xs font-semibold tabular-nums transition hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-35"
              >
                {moveToTrash ? '移入废纸篓' : dict.clean.cleanButton}（{scanSize(stats.selectedBytes, stats.selectedCount)}）
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => onScan(includeSystem)}
              className="aera-btn-primary cursor-pointer rounded-full px-6 py-2.5 text-xs font-semibold transition hover:opacity-90"
            >
              {dict.clean.scan}
            </button>
          )}

          {/* Compact celestial emblem tucked cleanly in the corner when not occupying center stage */}
          {!busy && (
            <div className="hidden sm:block">
              <MascotStage state={cornerMascotState} weather={weather} healthScore={healthScore} compact />
            </div>
          )}
        </div>
      </div>

      {/* Secondary Quiet Control Row: Rescan + Include System + Select All/None + Deep Audit Advanced Entry */}
      <div className="flex flex-wrap items-center justify-between gap-2 px-1 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          {scanResult && !busy && (
            <>
              <button
                type="button"
                onClick={() => onScan(includeSystem)}
                className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 font-medium transition hover:opacity-90"
              >
                <RefreshCw className="h-3 w-3" />
                {dict.clean.rescan}
              </button>
              <button
                type="button"
                onClick={() => toggleIDs(stats.allIds, true)}
                className="cursor-pointer rounded-full px-2.5 py-1 font-medium transition hover:bg-[var(--bg-hover)]"
                style={{ color: 'var(--text-secondary)' }}
              >
                {dict.clean.selectAll}
              </button>
              <button
                type="button"
                onClick={() => toggleIDs(stats.allIds, false)}
                className="cursor-pointer rounded-full px-2.5 py-1 font-medium transition hover:bg-[var(--bg-hover)]"
                style={{ color: 'var(--text-secondary)' }}
              >
                {dict.clean.deselectAll}
              </button>
            </>
          )}

          <button
            type="button"
            disabled={busy}
            onClick={() => setMoveToTrash((v) => !v)}
            title={
              moveToTrash
                ? '安全模式（推荐）：仅处理你勾选的精确路径，全部先移入 macOS 废纸篓，确认无误后可清空或右键放回原处'
                : '直接彻底删除模式：立即释放空间，删除后无法从废纸篓恢复'
            }
            className="flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 font-medium transition hover:opacity-90 disabled:opacity-40"
            style={{
              background: moveToTrash ? 'var(--status-ok-bg)' : 'var(--status-warn-bg)',
              color: moveToTrash ? 'var(--status-ok)' : 'var(--status-warn)',
            }}
          >
            {moveToTrash ? <ShieldCheck className="h-3.5 w-3.5" /> : <Trash2 className="h-3.5 w-3.5" />}
            <span>{moveToTrash ? '移入废纸篓 · 可放回原处' : '彻底删除 · 不可恢复'}</span>
          </button>

          <label
            className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 font-medium"
            style={{ color: 'var(--text-secondary)' }}
          >
            <input
              type="checkbox"
              checked={includeSystem}
              disabled={busy}
              onChange={(e) => setIncludeSystem(e.target.checked)}
              className="h-3 w-3 cursor-pointer"
            />
            <Lock className="h-3 w-3" />
            <span>{dict.clean.includeSystem}</span>
          </label>
        </div>

        {/* Flagship Shortcut: AI Residual Audit */}
        <button
          type="button"
          onClick={onOpenAudit}
          className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 font-medium transition hover:bg-[var(--bg-hover)]"
          style={{ color: 'var(--text-secondary)' }}
        >
          <Shield className="h-3.5 w-3.5" />
          <span>{lang === 'zh-CN' ? 'AI 残留审计' : 'AI Residual Audit'}</span>
          <ChevronRight className="h-3 w-3 opacity-60" />
        </button>
      </div>

      {/* Inline feedback banners */}
      {!busy && scanResult?.partial && scanResult.categories.length > 0 && (
        <div role="status" className="text-center text-xs" style={{ color: 'var(--status-warn)' }}>
          {dict.home.partial}
        </div>
      )}
      {toastMsg && (
        <div
          className="flex items-center gap-2 rounded-2xl px-4 py-2 text-xs font-medium"
          style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
        >
          <Check className="h-3.5 w-3.5 shrink-0" />
          <span className="truncate">{toastMsg}</span>
        </div>
      )}

      {lastExecResult && !busy && (
        <div className="aera-card flex flex-wrap items-center justify-between gap-3 rounded-2xl px-4 py-2.5 text-xs tabular-nums">
          <div className="flex flex-wrap items-center gap-2.5">
            <span
              className="h-2 w-2 rounded-full"
              style={{ background: lastExecResult.dry_run ? 'var(--status-warn)' : 'var(--status-ok)' }}
            />
            <span
              className="font-semibold"
              style={{ color: lastExecResult.dry_run ? 'var(--status-warn)' : 'var(--status-ok)' }}
            >
              {lastExecResult.dry_run
                ? `模拟试跑通过（未删任何文件）· ${lastExecResult.move_to_trash ? '预计移入废纸篓' : '预计释放'} ${formatBytes(lastExecResult.freed_bytes)}`
                : lastExecResult.move_to_trash
                  ? `已移入废纸篓 ${formatBytes(lastExecResult.freed_bytes)}（清空后释放空间）`
                  : `${dict.clean.freed} ${formatBytes(lastExecResult.freed_bytes)}`}
            </span>
            <span style={{ color: 'var(--text-secondary)' }}>
              {lastExecResult.items_cleaned} {dict.clean.items}
            </span>
            {(lastExecResult.skipped_running ?? 0) > 0 && (
              <span
                className="rounded-full px-2 py-0.5 text-[10.5px]"
                style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
              >
                跳过运行中 {lastExecResult.skipped_running} 项（{(lastExecResult.running_apps ?? []).join('、')}）
              </span>
            )}
            {(lastExecResult.blocked_safe ?? 0) > 0 && (
              <span
                className="rounded-full px-2 py-0.5 text-[10.5px]"
                style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
              >
                红线护栏保护 {lastExecResult.blocked_safe} 项
              </span>
            )}
          </div>

          {!lastExecResult.dry_run && lastExecResult.move_to_trash && lastExecResult.items_cleaned > 0 && (
            <button
              type="button"
              onClick={onOpenTrash}
              className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 text-[11px] font-medium transition hover:bg-[var(--bg-hover)]"
            >
              <Trash2 className="h-3 w-3" />
              打开废纸篓检查 / 放回原处
            </button>
          )}
        </div>
      )}

      {/* Busy Center Stage: Living 2.5D Plush Bird + Soft Radar Pulse + 3-Engine Live Status */}
      {busy && (
        <div className="aera-card relative flex flex-1 flex-col items-center justify-center overflow-hidden rounded-3xl p-8 text-center">
          {/* Expanding translucent radar pulse rings behind the centered 2.5D bird */}
          <div className="relative flex items-center justify-center">
            {!prefersReduced && (
              <>
                <motion.div
                  aria-hidden="true"
                  className="pointer-events-none absolute h-44 w-44 rounded-full"
                  style={{ border: '1px solid rgba(244, 246, 250, 0.22)' }}
                  initial={{ scale: 0.78, opacity: 0.55 }}
                  animate={{ scale: 1.48, opacity: 0 }}
                  transition={{ duration: 2.2, repeat: Infinity, ease: 'easeOut' }}
                />
                <motion.div
                  aria-hidden="true"
                  className="pointer-events-none absolute h-44 w-44 rounded-full"
                  style={{ border: '1px solid rgba(95, 184, 154, 0.26)' }}
                  initial={{ scale: 0.78, opacity: 0.55 }}
                  animate={{ scale: 1.48, opacity: 0 }}
                  transition={{ duration: 2.2, delay: 1.1, repeat: Infinity, ease: 'easeOut' }}
                />
              </>
            )}
            <MascotStage state="scanning" weather={weather} healthScore={healthScore} medium />
          </div>

          <div className="mt-3 text-base font-semibold tracking-tight text-[#F4F6FA]">
            {scanning ? dict.clean.scanning : dict.clean.cleaning}
          </div>

          {/* 3-Stage Concurrent Engine Pulse Pills during scan */}
          {scanning && (
            <div className="mt-4 flex flex-wrap items-center justify-center gap-2">
              {(
                [
                  { id: 'clean', label: dict.clean.stageCache, done: stageDone.clean },
                  { id: 'purge', label: dict.clean.stagePurge, done: stageDone.purge },
                  { id: 'installer', label: dict.clean.stageInstaller, done: stageDone.installer },
                ] as const
              ).map((st) => (
                <div
                  key={st.id}
                  className="flex items-center gap-2 rounded-full px-3.5 py-1.5 text-xs font-medium transition-colors"
                  style={{
                    background: st.done ? 'var(--status-ok-bg)' : 'rgba(244, 246, 250, 0.08)',
                    color: st.done ? 'var(--status-ok)' : 'var(--text-primary)',
                    border: `1px solid ${st.done ? 'rgba(95, 184, 154, 0.35)' : 'var(--border-hairline)'}`,
                  }}
                >
                  {st.done ? (
                    <Check className="h-3.5 w-3.5 shrink-0" />
                  ) : (
                    <span
                      className="h-2 w-2 shrink-0 rounded-full animate-pulse"
                      style={{ background: '#F4F6FA' }}
                    />
                  )}
                  <span>{st.label}</span>
                </div>
              ))}
            </div>
          )}

          {/* Live current section / directory readout */}
          <div
            className="mt-3 max-w-md truncate font-mono text-[11.5px]"
            style={{ color: 'var(--text-secondary)' }}
          >
            {progressSection || dict.clean.scanningHint}
          </div>
        </div>
      )}

      {!busy && !scanResult && (
        <div className="aera-card flex flex-1 flex-col items-center justify-center rounded-3xl p-8 text-center">
          <div className="text-sm font-medium" style={{ color: 'var(--text-secondary)' }}>
            {dict.clean.empty}
          </div>
        </div>
      )}

      {!busy && scanResult && scanResult.categories.length === 0 && (
        <div className="aera-card flex flex-1 flex-col items-center justify-center rounded-3xl p-8 text-center">
          <div role="status" className="text-sm font-semibold" style={{ color: scanResult.partial ? 'var(--status-warn)' : 'var(--status-ok)' }}>
            {scanResult.partial ? dict.home.partial : dict.home.cleanState}
          </div>
        </div>
      )}

      {/* Three-Tier Expansion List: Category -> App (icon + Chinese name) -> File Paths (default collapsed) */}
      {!busy && scanResult && scanResult.categories.length > 0 && (
        <div className="aera-scroll flex-1 space-y-2.5 overflow-y-auto pr-1 pb-2">
          {scanResult.categories.map((cat) => {
            const catItemIds: string[] = [];
            for (const app of cat.apps) {
              for (const item of app.items) catItemIds.push(item.id);
            }
            const catCheckedCount = catItemIds.filter((id) => selectedIds.has(id)).length;
            const catAllChecked = catCheckedCount === catItemIds.length && catItemIds.length > 0;
            const catPartial = catCheckedCount > 0 && !catAllChecked;
            const catOpen = expandedCats.has(cat.id);
            const badge = riskBadge(cat.risk);

            return (
              <div key={cat.id} className="aera-card overflow-hidden rounded-2xl">
                {/* Level 1: Category Card Header */}
                <div className="flex items-center justify-between gap-3 px-4 py-3.5">
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <input
                      type="checkbox"
                      checked={catAllChecked}
                      ref={(el) => {
                        if (el) el.indeterminate = catPartial;
                      }}
                      onChange={() => toggleIDs(catItemIds, !catAllChecked)}
                      className="h-4 w-4 shrink-0 cursor-pointer"
                    />
                    <button
                      type="button"
                      onClick={() => toggleSet(setExpandedCats, cat.id)}
                      className="flex min-w-0 flex-1 cursor-pointer items-center gap-3 text-left"
                    >
                      <span
                        className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl"
                        style={{ background: 'var(--bg-subtle)', color: 'var(--text-primary)' }}
                      >
                        {categoryIcon(cat.id)}
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="text-[13.5px] font-semibold">
                            {lang === 'zh-CN' ? cat.name_zh : cat.name_en}
                          </span>
                          <span
                            className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                            style={{ background: badge.bg, color: badge.color }}
                          >
                            {badge.label}
                          </span>
                          <span className="text-[11px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                            {cat.apps.length} {dict.clean.appsUnit}
                          </span>
                        </div>
                        <div className="mt-0.5 truncate text-xs" style={{ color: 'var(--text-secondary)' }}>
                          {lang === 'zh-CN' ? cat.desc_zh : cat.desc_en}
                        </div>
                      </div>
                    </button>
                  </div>

                  <button
                    type="button"
                    onClick={() => toggleSet(setExpandedCats, cat.id)}
                    className="flex shrink-0 cursor-pointer items-center gap-2"
                  >
                    <span className="text-sm font-semibold tabular-nums">{scanSize(cat.total_bytes, cat.item_count)}</span>
                    {catOpen ? (
                      <ChevronDown className="h-4 w-4" style={{ color: 'var(--text-muted)' }} />
                    ) : (
                      <ChevronRight className="h-4 w-4" style={{ color: 'var(--text-muted)' }} />
                    )}
                  </button>
                </div>

                {/* Level 2: App / Project Rows */}
                {catOpen && (
                  <div className="divide-y border-t" style={{ borderColor: 'var(--border-hairline)' }}>
                    {cat.apps.map((app) => {
                      const appIds = app.items.map((i) => i.id);
                      const appChecked = appIds.filter((id) => selectedIds.has(id)).length;
                      const appAll = appChecked === appIds.length && appIds.length > 0;
                      const appPartial = appChecked > 0 && !appAll;
                      const appOpen = expandedApps.has(app.id);
                      const limit = pathLimits[app.id] ?? PATH_PAGE_SIZE;
                      const visibleItems = app.items.slice(0, limit);
                      const remaining = app.items.length - visibleItems.length;

                      return (
                        <div key={app.id} style={{ borderColor: 'var(--border-hairline)' }}>
                          <div className="flex items-center justify-between gap-3 py-2.5 pl-10 pr-4 transition hover:bg-[var(--bg-subtle)]">
                            <div className="flex min-w-0 flex-1 items-center gap-3">
                              <input
                                type="checkbox"
                                checked={appAll}
                                ref={(el) => {
                                  if (el) el.indeterminate = appPartial;
                                }}
                                onChange={() => toggleIDs(appIds, !appAll)}
                                className="h-3.5 w-3.5 shrink-0 cursor-pointer"
                              />
                              <button
                                type="button"
                                onClick={() => toggleSet(setExpandedApps, app.id)}
                                className="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 text-left"
                              >
                                {app.icon_data_url ? (
                                  <img
                                    src={app.icon_data_url}
                                    alt=""
                                    className="h-6 w-6 shrink-0 rounded-md object-contain"
                                  />
                                ) : (
                                  <span
                                    className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md"
                                    style={{ background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }}
                                  >
                                    {categoryIcon(cat.id)}
                                  </span>
                                )}
                                <span className="truncate text-[13px] font-medium">
                                  {lang === 'zh-CN' ? app.name_zh : app.name_en}
                                </span>
                                {app.badge && (
                                  <span
                                    className="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium"
                                    style={{
                                      background: app.badge.includes('7天内')
                                        ? 'var(--status-danger-bg)'
                                        : 'var(--status-ok-bg)',
                                      color: app.badge.includes('7天内')
                                        ? 'var(--status-danger)'
                                        : 'var(--status-ok)',
                                    }}
                                  >
                                    {app.badge.includes('7天内') ? '不建议 · 7天内活跃' : '建议清理 · ' + app.badge}
                                  </span>
                                )}
                                <span className="text-[11px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                                  {app.items.length} {dict.clean.items}
                                </span>
                              </button>
                            </div>

                            <button
                              type="button"
                              onClick={() => toggleSet(setExpandedApps, app.id)}
                              className="flex shrink-0 cursor-pointer items-center gap-2 text-xs tabular-nums"
                              style={{ color: 'var(--text-secondary)' }}
                            >
                              <span className="font-semibold" style={{ color: 'var(--text-primary)' }}>
                                {scanSize(app.total_bytes, app.item_count)}
                              </span>
                              {appOpen ? (
                                <ChevronDown className="h-3.5 w-3.5" style={{ color: 'var(--text-muted)' }} />
                              ) : (
                                <ChevronRight className="h-3.5 w-3.5" style={{ color: 'var(--text-muted)' }} />
                              )}
                            </button>
                          </div>

                          {/* Level 3: File Paths (collapsed by default; paginated for smooth long lists) */}
                          {appOpen && (
                            <div
                              className="space-y-0.5 border-t py-1.5 pl-16 pr-4"
                              style={{
                                background: 'rgba(13, 18, 32, 0.32)',
                                borderColor: 'var(--border-hairline)',
                              }}
                            >
                              {visibleItems.map((item) => (
                                <div
                                  key={item.id}
                                  className="group flex items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-xs hover:bg-[var(--bg-subtle)]"
                                >
                                  <div className="flex min-w-0 flex-1 items-center gap-2.5">
                                    <input
                                      type="checkbox"
                                      checked={selectedIds.has(item.id)}
                                      onChange={() => toggleItem(item.id)}
                                      className="h-3.5 w-3.5 shrink-0 cursor-pointer"
                                    />
                                    <span className="selectable truncate font-mono text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                                      {shortenHome(item.path, homeDir)}
                                    </span>
                                    {item.covered_by && (
                                      <span
                                        className="shrink-0 rounded px-1.5 py-0.5 text-[10px]"
                                        style={{ background: 'var(--bg-subtle)', color: 'var(--text-muted)' }}
                                      >
                                        {dict.clean.covered}
                                      </span>
                                    )}
                                  </div>

                                  <div className="flex shrink-0 items-center gap-1">
                                    <button
                                      type="button"
                                      title={dict.clean.reveal}
                                      onClick={() => onReveal(item.path)}
                                      className="cursor-pointer rounded p-1 opacity-0 transition group-hover:opacity-80 hover:!opacity-100"
                                      style={{ color: 'var(--text-secondary)' }}
                                    >
                                      <FolderOpen className="h-3.5 w-3.5" />
                                    </button>
                                    <button
                                      type="button"
                                      title={dict.clean.whitelist}
                                      onClick={() => handleWhitelist(item)}
                                      className="cursor-pointer rounded p-1 opacity-0 transition group-hover:opacity-80 hover:!opacity-100"
                                      style={{ color: 'var(--text-secondary)' }}
                                    >
                                      <ShieldPlus className="h-3.5 w-3.5" />
                                    </button>
                                    <span className="w-20 text-right font-medium tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                                      {item.size_known ? formatBytes(item.size_bytes) : dict.clean.sizeUnknown}
                                    </span>
                                  </div>
                                </div>
                              ))}

                              {remaining > 0 && (
                                <button
                                  type="button"
                                  onClick={() =>
                                    setPathLimits((prev) => ({ ...prev, [app.id]: limit + PATH_PAGE_SIZE }))
                                  }
                                  className="mt-1 cursor-pointer rounded-lg px-2 py-1 text-[11px] font-medium hover:underline"
                                  style={{ color: 'var(--text-secondary)' }}
                                >
                                  {dict.clean.showMore} {remaining} {dict.clean.items}
                                </button>
                              )}
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <ConfirmDialog
        open={confirmOpen}
        title={moveToTrash ? '安全移入废纸篓？' : dict.clean.confirmTitle}
        description={
          moveToTrash
            ? '仅移动你勾选的精确缓存路径至 macOS 废纸篓，不碰钥匙串、登录凭证、文档与网盘。确认各应用运行正常后再清空废纸篓，随时可右键「放回原处」。'
            : dict.clean.confirmDesc
        }
        statsLabel={
          precheck
            ? `通过五重安全校验 ${precheck.safe_count} 项 · ${scanSize(precheck.safe_bytes, precheck.safe_count)}`
            : `${stats.selectedCount} ${dict.clean.items} · ${scanSize(stats.selectedBytes, stats.selectedCount)}`
        }
        note={
          [
            precheck && precheck.skipped_running > 0
              ? `检测到 ${(precheck.running_apps ?? []).join('、')} 正在运行，将自动跳过其 ${precheck.skipped_running} 项活跃缓存以防损坏。`
              : '',
            precheck && precheck.blocked_safe > 0
              ? `Go 安全红线已自动拦下 ${precheck.blocked_safe} 项高敏路径。`
              : '',
            moveToTrash && includeSystem && precheck && precheck.sudo_count > 0
              ? `「移入废纸篓」模式暂不支持系统级路径，本次将自动跳过 ${precheck.sudo_count} 项系统级缓存（如需清理系统级项请切到「彻底删除」）。`
              : !moveToTrash && includeSystem && stats.hasSudo
                ? dict.clean.confirmSudo
                : '',
          ]
            .filter(Boolean)
            .join(' ') || undefined
        }
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={moveToTrash ? '移入废纸篓（可恢复）' : dict.clean.confirmProceed}
        tone={moveToTrash ? 'safe' : 'danger'}
        onCancel={() => setConfirmOpen(false)}
        onConfirm={() => {
          setConfirmOpen(false);
          onExecute(Array.from(selectedIds), includeSystem, moveToTrash, false);
        }}
      />
    </div>
  );
};
