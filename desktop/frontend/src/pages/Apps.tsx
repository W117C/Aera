import React, { useEffect, useMemo, useState } from 'react';
import { motion } from 'framer-motion';
import {
  AlertTriangle,
  AppWindow,
  Check,
  Cpu,
  FolderOpen,
  Lock,
  RefreshCw,
  Search,
  Sparkles,
  Trash2,
  Wrench,
} from 'lucide-react';
import { services } from '../../wailsjs/go/models';
import {
  ExecuteOptimizeTasks,
  ExecuteSlimApps,
  ExecuteUninstall,
  InspectAppForUninstall,
  ListInstalledApps,
  ListOptimizeTasks,
  RefreshInstalledApps,
  ScanSlimApps,
} from '../../wailsjs/go/main/App';
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime';
import { Dict, Lang } from '../i18n';
import { formatBytes, shortenHome } from '../utils/format';
import { ActiveWeather } from '../utils/weather';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { MascotStage } from '../components/MascotStage';

export type AppsSubTab = 'uninstall' | 'slim' | 'optimize';

interface AppsPageProps {
  dict: Dict;
  lang: Lang;
  homeDir: string;
  weather: ActiveWeather;
  healthScore: number;
  subTab: AppsSubTab;
  onChangeSubTab: (tab: AppsSubTab) => void;
  onReveal: (path: string) => void;
}

export const AppsPage: React.FC<AppsPageProps> = ({
  dict,
  lang,
  homeDir,
  weather,
  healthScore,
  subTab,
  onChangeSubTab,
  onReveal,
}) => {
  // --- Sub-tab 1: Uninstaller State ---
  const [apps, setApps] = useState<services.UninstallApp[]>([]);
  const [appsLoaded, setAppsLoaded] = useState(false);
  const [appsLoading, setAppsLoading] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [sortBy, setSortBy] = useState<'size' | 'name' | 'recent'>('size');
  const [selectedApp, setSelectedApp] = useState<services.UninstallApp | null>(null);
  const [inspecting, setInspecting] = useState(false);
  const [inspection, setInspection] = useState<services.UninstallInspectResult | null>(null);
  const [checkedPaths, setCheckedPaths] = useState<Set<string>>(new Set());
  const [deleteMode, setDeleteMode] = useState<'trash' | 'permanent'>('trash');
  const [uninstalling, setUninstalling] = useState(false);
  const [uninstallConfirm, setUninstallConfirm] = useState(false);
  const [uninstallBanner, setUninstallBanner] = useState<{ text: string; refs?: string[] } | null>(null);

  // --- Sub-tab 2: App Slim State ---
  const [slimResult, setSlimResult] = useState<services.SlimScanResult | null>(null);
  const [slimScanning, setSlimScanning] = useState(false);
  const [slimExecuting, setSlimExecuting] = useState(false);
  const [slimProgressName, setSlimProgressName] = useState('');
  const [slimSelected, setSlimSelected] = useState<Set<string>>(new Set());
  const [slimConfirm, setSlimConfirm] = useState(false);
  const [slimExecResult, setSlimExecResult] = useState<services.SlimExecuteResult | null>(null);

  // --- Sub-tab 3: Optimize State ---
  const [optScan, setOptScan] = useState<services.OptimizeScanResult | null>(null);
  const [optLoading, setOptLoading] = useState(false);
  const [optRunning, setOptRunning] = useState(false);
  const [optProgressName, setOptProgressName] = useState('');
  const [optSelected, setOptSelected] = useState<Set<string>>(new Set());
  const [optConfirm, setOptConfirm] = useState(false);
  const [optExecResult, setOptExecResult] = useState<services.OptimizeExecuteResult | null>(null);

  useEffect(() => {
    EventsOn('aera:slim:progress', (ev: { name?: string }) => {
      if (ev?.name) setSlimProgressName(ev.name);
    });
    EventsOn('aera:optimize:progress', (ev: { name?: string }) => {
      if (ev?.name) setOptProgressName(ev.name);
    });
    return () => {
      EventsOff('aera:slim:progress');
      EventsOff('aera:optimize:progress');
    };
  }, []);

  const loadInstalledApps = async (force = false) => {
    setAppsLoading(true);
    try {
      const list = force ? await RefreshInstalledApps() : await ListInstalledApps();
      setApps(list ?? []);
      setAppsLoaded(true);
    } catch {
      /* canceled */
    } finally {
      setAppsLoading(false);
    }
  };

  const loadOptimizeTasks = async () => {
    setOptLoading(true);
    try {
      const res = await ListOptimizeTasks();
      setOptScan(res);
      const defaults = new Set<string>();
      for (const t of res?.tasks ?? []) {
        if (t.default_selected) defaults.add(t.action);
      }
      setOptSelected(defaults);
    } catch {
      /* ignore */
    } finally {
      setOptLoading(false);
    }
  };

  useEffect(() => {
    if (subTab === 'uninstall' && !appsLoaded && !appsLoading) {
      void loadInstalledApps();
    }
    if (subTab === 'optimize' && !optScan && !optLoading) {
      void loadOptimizeTasks();
    }
  }, [subTab, appsLoaded, appsLoading, optScan, optLoading]);

  const handleInspectApp = async (app: services.UninstallApp) => {
    setSelectedApp(app);
    setInspection(null);
    setUninstallBanner(null);
    setInspecting(true);
    try {
      const res = await InspectAppForUninstall(app.path, app.bundle_id, app.name);
      setInspection(res);
      const initial = new Set<string>();
      for (const it of res?.items ?? []) {
        if (it.default_selected) initial.add(it.path);
      }
      setCheckedPaths(initial);
    } catch {
      /* canceled */
    } finally {
      setInspecting(false);
    }
  };

  const filteredApps = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    const list = q
      ? apps.filter(
          (a) =>
            a.name.toLowerCase().includes(q) ||
            a.bundle_id.toLowerCase().includes(q) ||
            a.path.toLowerCase().includes(q)
        )
      : [...apps];
    list.sort((a, b) => {
      if (sortBy === 'name') return a.name.localeCompare(b.name);
      if (sortBy === 'recent') return (b.last_used_epoch ?? 0) - (a.last_used_epoch ?? 0);
      return (b.size_bytes ?? 0) - (a.size_bytes ?? 0);
    });
    return list;
  }, [apps, searchQuery, sortBy]);

  const uninstallStats = useMemo(() => {
    let bytes = 0;
    let count = 0;
    let needsSudo = false;
    for (const it of inspection?.items ?? []) {
      if (checkedPaths.has(it.path)) {
        bytes += it.size_bytes;
        count++;
        if (it.requires_sudo) needsSudo = true;
      }
    }
    return { bytes, count, needsSudo };
  }, [inspection, checkedPaths]);

  const handleExecuteUninstall = async () => {
    if (!inspection || uninstallStats.count === 0) return;
    setUninstallConfirm(false);
    setUninstalling(true);
    try {
      const req = services.UninstallExecuteRequest.createFrom({
        app_path: inspection.path,
        bundle_id: inspection.bundle_id,
        app_name: inspection.name,
        paths: Array.from(checkedPaths),
        delete_mode: deleteMode,
        brew_cask: inspection.brew_cask || '',
        requires_sudo: uninstallStats.needsSudo,
        dry_run: false,
      });
      const res = await ExecuteUninstall(req);
      setUninstallBanner({
        text: `${dict.apps.uninstallDone} · ${inspection.name}（${formatBytes(res.freed_bytes)}，${res.items_removed} ${dict.clean.items}）`,
        refs: res.config_refs,
      });
      setInspection(null);
      setSelectedApp(null);
      await loadInstalledApps();
    } catch {
      /* canceled */
    } finally {
      setUninstalling(false);
    }
  };

  // --- Slim handlers ---
  const handleScanSlim = async () => {
    setSlimScanning(true);
    setSlimExecResult(null);
    try {
      const res = await ScanSlimApps();
      setSlimResult(res);
      const next = new Set<string>();
      for (const app of res?.apps ?? []) {
        if (!app.running) next.add(app.path);
      }
      setSlimSelected(next);
    } catch {
      /* canceled */
    } finally {
      setSlimScanning(false);
    }
  };

  const slimStats = useMemo(() => {
    let bytes = 0;
    let count = 0;
    for (const a of slimResult?.apps ?? []) {
      if (slimSelected.has(a.path)) {
        bytes += a.reclaimable_bytes;
        count++;
      }
    }
    return { bytes, count };
  }, [slimResult, slimSelected]);

  const handleExecuteSlim = async () => {
    if (slimStats.count === 0) return;
    setSlimConfirm(false);
    setSlimExecuting(true);
    setSlimProgressName('');
    try {
      const res = await ExecuteSlimApps(Array.from(slimSelected), false);
      setSlimExecResult(res);
      const refreshed = await ScanSlimApps();
      setSlimResult(refreshed);
      setSlimSelected(new Set());
    } catch {
      /* canceled */
    } finally {
      setSlimExecuting(false);
    }
  };

  // --- Optimize handlers ---
  const sortedOptTasks = useMemo(() => {
    const rank = (rec: string) => (rec === 'recommended' ? 0 : rec === 'optional' ? 1 : 2);
    return [...(optScan?.tasks ?? [])].sort((a, b) => rank(a.recommendation) - rank(b.recommendation));
  }, [optScan]);

  const optStats = useMemo(() => {
    let count = 0;
    let needsSudo = false;
    let hasNonRecommended = false;
    for (const t of optScan?.tasks ?? []) {
      if (optSelected.has(t.action)) {
        count++;
        if (t.requires_sudo) needsSudo = true;
        if (t.recommendation !== 'recommended') hasNonRecommended = true;
      }
    }
    return { count, needsSudo, hasNonRecommended, isPureSafeOneClick: count > 0 && !needsSudo && !hasNonRecommended };
  }, [optScan, optSelected]);

  const optOutcomeByAction = useMemo(() => {
    const m = new Map<string, services.OptimizeTaskResult>();
    for (const r of optExecResult?.results ?? []) m.set(r.action, r);
    return m;
  }, [optExecResult]);

  const handleExecuteOptimize = async () => {
    if (optStats.count === 0) return;
    setOptConfirm(false);
    setOptRunning(true);
    setOptProgressName('');
    try {
      const res = await ExecuteOptimizeTasks(Array.from(optSelected), optStats.needsSudo, false);
      setOptExecResult(res);
    } catch {
      /* canceled */
    } finally {
      setOptRunning(false);
    }
  };

  const outcomeBadge = (outcome: string) => {
    switch (outcome) {
      case 'applied':
        return { label: dict.apps.outcomeApplied, color: 'var(--status-ok)', bg: 'var(--status-ok-bg)' };
      case 'attention':
        return { label: dict.apps.outcomeAttention, color: 'var(--status-warn)', bg: 'var(--status-warn-bg)' };
      case 'failed':
        return { label: dict.apps.outcomeFailed, color: 'var(--status-danger)', bg: 'var(--status-danger-bg)' };
      case 'skipped':
      case 'unavailable':
        return { label: dict.apps.outcomeSkipped, color: 'var(--text-muted)', bg: 'var(--bg-subtle)' };
      default:
        return { label: dict.apps.outcomeUnchanged, color: 'var(--text-secondary)', bg: 'var(--bg-subtle)' };
    }
  };

  return (
    <div className="mx-auto flex h-full w-full max-w-[1160px] flex-col gap-3">
      {/* Sub-navigation Pill Bar: Uninstall · Slim · Optimize */}
      <div className="flex items-center justify-between gap-3">
        <div className="aera-pill-bar inline-flex items-center gap-0.5 rounded-full p-1">
          {(
            [
              { id: 'uninstall', label: dict.subtabs.appsUninstall, icon: <Trash2 className="h-3.5 w-3.5" /> },
              { id: 'slim', label: dict.subtabs.appsSlim, icon: <Cpu className="h-3.5 w-3.5" /> },
              { id: 'optimize', label: dict.subtabs.appsOptimize, icon: <Wrench className="h-3.5 w-3.5" /> },
            ] as const
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => onChangeSubTab(t.id)}
              className="relative flex cursor-pointer items-center gap-1.5 rounded-full px-4 py-1 text-xs font-medium"
              style={{ color: subTab === t.id ? 'var(--text-primary)' : 'var(--text-secondary)' }}
            >
              {subTab === t.id && (
                <motion.span
                  layoutId="aera-apps-subtab"
                  transition={{ type: 'spring', stiffness: 460, damping: 34 }}
                  className="absolute inset-0 rounded-full"
                  style={{ background: 'rgba(244, 246, 250, 0.16)', boxShadow: 'var(--shadow-pill)' }}
                />
              )}
              <span className="relative z-10 flex items-center gap-1.5">
                {t.icon}
                {t.label}
              </span>
            </button>
          ))}
        </div>

        {subTab === 'uninstall' && (
          <button
            type="button"
            disabled={appsLoading}
            onClick={() => void loadInstalledApps(true)}
            className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium transition hover:bg-[var(--bg-hover)] disabled:opacity-45"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${appsLoading ? 'animate-spin' : ''}`} />
            {dict.apps.refresh}
          </button>
        )}
      </div>

      {/* ==================== TAB 1: UNINSTALLER ==================== */}
      {subTab === 'uninstall' && (
        <div className="grid min-h-0 flex-1 grid-cols-1 gap-3.5 md:grid-cols-[310px_1fr]">
          {/* Left: Installed Applications List */}
          <section className="aera-card flex min-h-0 flex-col overflow-hidden rounded-3xl">
            <div className="space-y-2 border-b p-3" style={{ borderColor: 'var(--border-hairline)' }}>
              <div
                className="flex items-center gap-2 rounded-xl px-2.5 py-1.5"
                style={{ background: 'rgba(13, 18, 32, 0.45)', border: '1px solid var(--border-hairline)' }}
              >
                <Search className="h-3.5 w-3.5 shrink-0" style={{ color: 'var(--text-muted)' }} />
                <input
                  type="text"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder={dict.apps.searchPlaceholder}
                  className="w-full bg-transparent text-xs text-[#F4F6FA] outline-none placeholder:text-[#F4F6FA]/35"
                />
              </div>

              <div className="flex items-center justify-between text-[11px]">
                <div className="flex items-center gap-1">
                  {(
                    [
                      { id: 'size', label: dict.apps.sortSize },
                      { id: 'name', label: dict.apps.sortName },
                      { id: 'recent', label: dict.apps.sortRecent },
                    ] as const
                  ).map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setSortBy(opt.id)}
                      className="cursor-pointer rounded-full px-2 py-0.5 font-medium transition"
                      style={{
                        background: sortBy === opt.id ? 'rgba(244, 246, 250, 0.14)' : 'transparent',
                        color: sortBy === opt.id ? 'var(--text-primary)' : 'var(--text-muted)',
                      }}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
                <span className="tabular-nums" style={{ color: 'var(--text-muted)' }}>
                  {filteredApps.length}
                </span>
              </div>
            </div>

            <div className="aera-scroll min-h-0 flex-1 overflow-y-auto divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
              {appsLoading ? (
                <div className="flex h-full flex-col items-center justify-center p-6 text-center">
                  <MascotStage state="scanning" weather={weather} healthScore={healthScore} compact />
                  <div className="mt-3 text-xs" style={{ color: 'var(--text-secondary)' }}>
                    {dict.apps.loadingApps}
                  </div>
                </div>
              ) : (
                filteredApps.map((app) => {
                  const active = selectedApp?.path === app.path;
                  return (
                    <button
                      key={app.path}
                      type="button"
                      onClick={() => void handleInspectApp(app)}
                      className="flex w-full cursor-pointer items-center justify-between gap-2.5 px-3 py-2.5 text-left text-xs transition"
                      style={{
                        borderColor: 'var(--border-hairline)',
                        background: active ? 'rgba(244, 246, 250, 0.12)' : 'transparent',
                      }}
                    >
                      <div className="flex min-w-0 flex-1 items-center gap-2.5">
                        {app.icon_data_url ? (
                          <img src={app.icon_data_url} alt="" className="h-7 w-7 shrink-0 rounded-lg object-contain" />
                        ) : (
                          <span
                            className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg"
                            style={{ background: 'var(--bg-subtle)' }}
                          >
                            <AppWindow className="h-4 w-4" style={{ color: 'var(--text-secondary)' }} />
                          </span>
                        )}
                        <div className="min-w-0 flex-1">
                          <div className="truncate font-medium text-[#F4F6FA]">{app.name}</div>
                          <div className="truncate text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                            {app.last_used || app.bundle_id}
                          </div>
                        </div>
                      </div>
                      <span className="shrink-0 font-semibold tabular-nums text-[#F4F6FA]/85">
                        {app.size_bytes > 0 ? formatBytes(app.size_bytes) : app.size_display || '—'}
                      </span>
                    </button>
                  );
                })
              )}
            </div>
          </section>

          {/* Right: App Inspection & Granular Leftover Selection */}
          <section className="aera-card flex min-h-0 flex-col overflow-hidden rounded-3xl">
            {uninstalling || inspecting ? (
              <div className="flex flex-1 flex-col items-center justify-center p-8 text-center">
                <MascotStage state="scanning" weather={weather} healthScore={healthScore} medium />
                <div className="mt-3 text-sm font-semibold text-[#F4F6FA]">
                  {uninstalling ? dict.apps.uninstalling : dict.apps.inspectingApp}
                </div>
                {selectedApp && (
                  <div className="mt-1 text-xs" style={{ color: 'var(--text-secondary)' }}>
                    {selectedApp.name}
                  </div>
                )}
              </div>
            ) : !inspection ? (
              <div className="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center">
                {uninstallBanner ? (
                  <div className="max-w-md space-y-3">
                    <div
                      className="inline-flex items-center gap-2 rounded-full px-4 py-2 text-xs font-semibold"
                      style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                    >
                      <Check className="h-4 w-4" />
                      {uninstallBanner.text}
                    </div>
                    {uninstallBanner.refs && uninstallBanner.refs.length > 0 && (
                      <div
                        className="rounded-2xl p-3.5 text-left text-xs"
                        style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
                      >
                        <div className="mb-1.5 font-semibold" style={{ color: 'var(--status-warn)' }}>
                          {dict.apps.configRefsTitle}
                        </div>
                        <div className="space-y-1 font-mono text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                          {uninstallBanner.refs.map((r) => (
                            <div key={r} className="truncate">
                              {r}
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                ) : (
                  <>
                    <MascotStage state="idle" weather={weather} healthScore={healthScore} compact />
                    <div className="max-w-xs text-xs" style={{ color: 'var(--text-secondary)' }}>
                      {dict.apps.selectAppHint}
                    </div>
                  </>
                )}
              </div>
            ) : (
              <>
                {/* App Header + Mode Toggle + Primary Uninstall CTA */}
                <div
                  className="flex flex-wrap items-center justify-between gap-3 border-b p-4"
                  style={{ borderColor: 'var(--border-hairline)' }}
                >
                  <div className="flex min-w-0 items-center gap-3">
                    {inspection.icon_data_url ? (
                      <img src={inspection.icon_data_url} alt="" className="h-11 w-11 shrink-0 rounded-2xl object-contain" />
                    ) : (
                      <div
                        className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl"
                        style={{ background: 'var(--bg-subtle)' }}
                      >
                        <AppWindow className="h-5 w-5" />
                      </div>
                    )}
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="truncate text-sm font-semibold text-[#F4F6FA]">{inspection.name}</span>
                        {inspection.running && (
                          <span
                            className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                            style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                          >
                            {dict.apps.runningBadge}
                          </span>
                        )}
                        {inspection.brew_cask && (
                          <span
                            className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                            style={{ background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }}
                          >
                            {dict.apps.brewBadge}: {inspection.brew_cask}
                          </span>
                        )}
                      </div>
                      <div className="mt-0.5 truncate font-mono text-[11px]" style={{ color: 'var(--text-muted)' }}>
                        {inspection.bundle_id}
                      </div>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <div className="aera-pill-bar flex rounded-full p-0.5 text-[11px]">
                      <button
                        type="button"
                        onClick={() => setDeleteMode('trash')}
                        className="cursor-pointer rounded-full px-2.5 py-1 font-medium transition"
                        style={{
                          background: deleteMode === 'trash' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                          color: deleteMode === 'trash' ? 'var(--text-primary)' : 'var(--text-secondary)',
                        }}
                      >
                        {dict.apps.modeTrash}
                      </button>
                      <button
                        type="button"
                        onClick={() => setDeleteMode('permanent')}
                        className="cursor-pointer rounded-full px-2.5 py-1 font-medium transition"
                        style={{
                          background: deleteMode === 'permanent' ? 'var(--status-danger-bg)' : 'transparent',
                          color: deleteMode === 'permanent' ? 'var(--status-danger)' : 'var(--text-secondary)',
                        }}
                      >
                        {dict.apps.modePermanent}
                      </button>
                    </div>

                    <button
                      type="button"
                      disabled={uninstallStats.count === 0}
                      onClick={() => setUninstallConfirm(true)}
                      className="cursor-pointer rounded-full px-4 py-1.5 text-xs font-semibold text-white tabular-nums transition hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-35"
                      style={{
                        background: deleteMode === 'permanent' ? 'var(--status-danger)' : 'var(--btn-primary-bg)',
                        color: deleteMode === 'permanent' ? '#131A2B' : 'var(--btn-primary-fg)',
                      }}
                    >
                      {dict.apps.uninstallBtn}（{formatBytes(uninstallStats.bytes)}）
                    </button>
                  </div>
                </div>

                {/* Grouped Leftovers Checklist */}
                <div className="aera-scroll min-h-0 flex-1 space-y-4 overflow-y-auto p-4">
                  {(
                    [
                      { kind: 'bundle', label: dict.apps.groupBundle },
                      { kind: 'leftover', label: dict.apps.groupLeftover },
                      { kind: 'personal', label: dict.apps.groupPersonal },
                      { kind: 'system', label: dict.apps.groupSystem },
                    ] as const
                  ).map((grp) => {
                    const rows = inspection.items.filter((it) => it.kind === grp.kind);
                    if (rows.length === 0) return null;
                    return (
                      <div key={grp.kind} className="space-y-1.5">
                        <div className="flex items-center justify-between px-1 text-[11px] font-semibold">
                          <span
                            style={{
                              color:
                                grp.kind === 'personal' || grp.kind === 'system'
                                  ? 'var(--status-warn)'
                                  : 'var(--text-secondary)',
                            }}
                          >
                            {grp.label} · {rows.length}
                          </span>
                          <span className="tabular-nums" style={{ color: 'var(--text-muted)' }}>
                            {formatBytes(rows.reduce((a, b) => a + b.size_bytes, 0))}
                          </span>
                        </div>

                        <div
                          className="overflow-hidden rounded-2xl divide-y"
                          style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
                        >
                          {rows.map((it) => (
                            <label
                              key={it.id}
                              className="group flex cursor-pointer items-center justify-between gap-2.5 px-3 py-2 text-xs hover:bg-[var(--bg-hover)]"
                              style={{ borderColor: 'var(--border-hairline)' }}
                            >
                              <div className="flex min-w-0 flex-1 items-center gap-2.5">
                                <input
                                  type="checkbox"
                                  checked={checkedPaths.has(it.path)}
                                  onChange={() =>
                                    setCheckedPaths((prev) => {
                                      const next = new Set(prev);
                                      if (next.has(it.path)) next.delete(it.path);
                                      else next.add(it.path);
                                      return next;
                                    })
                                  }
                                  className="h-3.5 w-3.5 shrink-0 cursor-pointer"
                                />
                                {it.requires_sudo && (
                                  <Lock className="h-3 w-3 shrink-0" style={{ color: 'var(--status-warn)' }} />
                                )}
                                <span className="selectable truncate font-mono text-[11px] text-[#F4F6FA]/85">
                                  {shortenHome(it.path, homeDir)}
                                </span>
                              </div>
                              <div className="flex shrink-0 items-center gap-1.5">
                                <button
                                  type="button"
                                  onClick={(e) => {
                                    e.preventDefault();
                                    onReveal(it.path);
                                  }}
                                  className="cursor-pointer rounded p-1 opacity-45 transition group-hover:opacity-100"
                                  style={{ color: 'var(--text-secondary)' }}
                                >
                                  <FolderOpen className="h-3.5 w-3.5" />
                                </button>
                                <span className="w-16 text-right font-medium tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                                  {formatBytes(it.size_bytes)}
                                </span>
                              </div>
                            </label>
                          ))}
                        </div>
                      </div>
                    );
                  })}

                  {inspection.config_refs && inspection.config_refs.length > 0 && (
                    <div
                      className="rounded-2xl p-3.5 text-xs"
                      style={{ background: 'var(--status-warn-bg)', border: '1px solid rgba(233, 162, 59, 0.25)' }}
                    >
                      <div className="flex items-center gap-1.5 font-semibold" style={{ color: 'var(--status-warn)' }}>
                        <AlertTriangle className="h-3.5 w-3.5" />
                        {dict.apps.configRefsTitle}
                      </div>
                      <div className="mt-1.5 space-y-1 font-mono text-[11px] text-[#F4F6FA]/85">
                        {inspection.config_refs.map((r) => (
                          <div key={r} className="truncate">
                            {r}
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              </>
            )}
          </section>
        </div>
      )}

      {/* ==================== TAB 2: APP SLIM ==================== */}
      {subTab === 'slim' && (
        <div className="flex min-h-0 flex-1 flex-col gap-3">
          <div className="aera-card flex flex-wrap items-center justify-between gap-4 rounded-3xl px-5 py-4">
            <div className="min-w-0 flex-1">
              <div className="text-sm font-semibold text-[#F4F6FA]">{dict.apps.slimTitle}</div>
              <div className="mt-0.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
                {dict.apps.slimSafetyHint}
              </div>
            </div>

            <div className="flex items-center gap-2.5">
              {slimResult && slimResult.apps.length > 0 && !slimScanning && !slimExecuting && (
                <button
                  type="button"
                  disabled={slimStats.count === 0}
                  onClick={() => setSlimConfirm(true)}
                  className="aera-btn-primary cursor-pointer rounded-full px-5 py-2 text-xs font-semibold tabular-nums transition hover:opacity-90 disabled:opacity-35"
                >
                  {dict.apps.slimBtn}（{formatBytes(slimStats.bytes)}）
                </button>
              )}
              <button
                type="button"
                disabled={slimScanning || slimExecuting}
                onClick={() => void handleScanSlim()}
                className={`${slimResult?.apps.length ? 'aera-btn-secondary' : 'aera-btn-primary'} flex cursor-pointer items-center gap-1.5 rounded-full px-5 py-2 text-xs font-semibold transition hover:opacity-90 disabled:opacity-45`}
              >
                <RefreshCw className={`h-3.5 w-3.5 ${slimScanning ? 'animate-spin' : ''}`} />
                {dict.apps.slimScan}
              </button>
            </div>
          </div>

          {slimExecResult && !slimExecuting && (
            <div className="aera-card flex flex-wrap items-center gap-3 rounded-2xl px-4 py-2.5 text-xs tabular-nums">
              <span className="h-2 w-2 rounded-full" style={{ background: 'var(--status-ok)' }} />
              <span className="font-semibold" style={{ color: 'var(--status-ok)' }}>
                {dict.apps.slimDone} · {slimExecResult.slimmed_count} · {formatBytes(slimExecResult.freed_bytes)}
              </span>
              {slimExecResult.failed && slimExecResult.failed.length > 0 && (
                <span style={{ color: 'var(--status-warn)' }}>
                  {slimExecResult.failed.map((f) => `${f.name}: ${f.reason}`).join(' · ')}
                </span>
              )}
            </div>
          )}

          {slimScanning || slimExecuting ? (
            <div className="aera-card flex flex-1 flex-col items-center justify-center rounded-3xl p-8 text-center">
              <MascotStage state="scanning" weather={weather} healthScore={healthScore} medium />
              <div className="mt-3 text-sm font-semibold text-[#F4F6FA]">
                {slimExecuting ? dict.apps.slimRunning : dict.apps.slimScanning}
              </div>
              {slimProgressName && (
                <div className="mt-1 text-xs" style={{ color: 'var(--text-secondary)' }}>
                  {slimProgressName}
                </div>
              )}
            </div>
          ) : !slimResult ? (
            <div className="aera-card flex flex-1 flex-col items-center justify-center gap-3 rounded-3xl p-8 text-center">
              <MascotStage state="idle" weather={weather} healthScore={healthScore} compact />
              <div className="text-xs" style={{ color: 'var(--text-secondary)' }}>
                {dict.apps.slimSafetyHint}
              </div>
            </div>
          ) : !slimResult.supported ? (
            <div className="aera-card flex flex-1 items-center justify-center rounded-3xl p-8 text-xs" style={{ color: 'var(--status-warn)' }}>
              {dict.apps.slimUnsupported}
            </div>
          ) : slimResult.apps.length === 0 ? (
            <div className="aera-card flex flex-1 items-center justify-center rounded-3xl p-8 text-xs font-medium" style={{ color: 'var(--status-ok)' }}>
              {dict.apps.slimEmpty}
            </div>
          ) : (
            <div className="aera-card aera-scroll min-h-0 flex-1 overflow-y-auto rounded-3xl divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
              {slimResult.apps.map((app) => (
                <label
                  key={app.path}
                  className="group flex cursor-pointer items-center justify-between gap-3 px-4 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                  style={{ borderColor: 'var(--border-hairline)' }}
                >
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <input
                      type="checkbox"
                      checked={slimSelected.has(app.path)}
                      onChange={() =>
                        setSlimSelected((prev) => {
                          const next = new Set(prev);
                          if (next.has(app.path)) next.delete(app.path);
                          else next.add(app.path);
                          return next;
                        })
                      }
                      className="h-3.5 w-3.5 shrink-0 cursor-pointer"
                    />
                    {app.icon_data_url ? (
                      <img src={app.icon_data_url} alt="" className="h-7 w-7 shrink-0 rounded-lg object-contain" />
                    ) : (
                      <AppWindow className="h-5 w-5 shrink-0" style={{ color: 'var(--text-secondary)' }} />
                    )}
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="truncate font-semibold text-[#F4F6FA]">{app.name}</span>
                        {app.running && (
                          <span
                            className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                            style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                          >
                            {dict.apps.runningBadge}
                          </span>
                        )}
                        {app.team_id && (
                          <span className="font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            Team {app.team_id}
                          </span>
                        )}
                      </div>
                      <div className="truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                        {shortenHome(app.path, homeDir)}
                      </div>
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    <button
                      type="button"
                      onClick={(e) => {
                        e.preventDefault();
                        onReveal(app.path);
                      }}
                      className="cursor-pointer rounded p-1 opacity-45 transition group-hover:opacity-100"
                      style={{ color: 'var(--text-secondary)' }}
                    >
                      <FolderOpen className="h-3.5 w-3.5" />
                    </button>
                    <span className="w-20 text-right font-semibold tabular-nums" style={{ color: 'var(--status-ok)' }}>
                      -{formatBytes(app.reclaimable_bytes)}
                    </span>
                  </div>
                </label>
              ))}
            </div>
          )}
        </div>
      )}

      {/* ==================== TAB 3: SYSTEM OPTIMIZE ==================== */}
      {subTab === 'optimize' && (
        <div className="flex min-h-0 flex-1 flex-col gap-3">
          <div className="aera-card flex flex-wrap items-center justify-between gap-3 rounded-3xl px-5 py-3.5">
            <div className="flex items-center gap-3">
              <Sparkles className="h-4 w-4" style={{ color: 'var(--c-pine)' }} />
              <span className="text-sm font-semibold text-[#F4F6FA]">{dict.apps.optTitle}</span>
              <div className="flex items-center gap-1.5 text-xs">
                <button
                  type="button"
                  disabled={optRunning}
                  onClick={() => {
                    const next = new Set<string>();
                    for (const t of optScan?.tasks ?? []) {
                      if (t.default_selected) next.add(t.action);
                    }
                    setOptSelected(next);
                  }}
                  className="cursor-pointer rounded-full px-2.5 py-0.5 font-medium transition hover:bg-[var(--bg-hover)]"
                  style={{ color: 'var(--status-ok)' }}
                >
                  {dict.apps.optSelectSafe}
                </button>
                <button
                  type="button"
                  disabled={optRunning}
                  onClick={() => setOptSelected(new Set())}
                  className="cursor-pointer rounded-full px-2.5 py-0.5 font-medium transition hover:bg-[var(--bg-hover)]"
                  style={{ color: 'var(--text-muted)' }}
                >
                  {dict.apps.optClear}
                </button>
              </div>
            </div>

            <button
              type="button"
              disabled={optRunning || optStats.count === 0}
              onClick={() => {
                // Safe passwordless recommended tasks execute immediately in 1 click without modal or password!
                if (optStats.isPureSafeOneClick) {
                  void handleExecuteOptimize();
                } else {
                  setOptConfirm(true);
                }
              }}
              className="aera-btn-primary cursor-pointer rounded-full px-5 py-2 text-xs font-semibold tabular-nums transition hover:opacity-90 disabled:opacity-35"
            >
              {optStats.isPureSafeOneClick
                ? `${dict.apps.optSafeRunBtn}（${optStats.count}）`
                : `${dict.apps.optRunBtn}（${optStats.count}）`}
            </button>
          </div>

          {optRunning ? (
            <div className="aera-card flex flex-1 flex-col items-center justify-center rounded-3xl p-8 text-center">
              <MascotStage state="scanning" weather={weather} healthScore={healthScore} medium />
              <div className="mt-3 text-sm font-semibold text-[#F4F6FA]">{dict.apps.optRunning}</div>
              {optProgressName && (
                <div className="mt-1 text-xs" style={{ color: 'var(--text-secondary)' }}>
                  {optProgressName}
                </div>
              )}
            </div>
          ) : (
            <div className="aera-scroll grid min-h-0 flex-1 grid-cols-1 gap-2.5 overflow-y-auto pr-1 pb-2 md:grid-cols-2">
              {sortedOptTasks.map((task) => {
                const checked = optSelected.has(task.action);
                const result = optOutcomeByAction.get(task.action);
                const badge = result ? outcomeBadge(result.outcome) : null;
                const recStyle =
                  task.recommendation === 'recommended'
                    ? { bg: 'var(--status-ok-bg)', color: 'var(--status-ok)' }
                    : task.recommendation === 'caution'
                      ? { bg: 'var(--status-danger-bg)', color: 'var(--status-danger)' }
                      : { bg: 'var(--status-warn-bg)', color: 'var(--status-warn)' };
                return (
                  <label
                    key={task.action}
                    className="aera-card flex cursor-pointer items-start gap-3 rounded-2xl p-3.5 text-xs transition hover:bg-[var(--bg-hover)]"
                  >
                    <input
                      type="checkbox"
                      disabled={task.whitelisted}
                      checked={checked}
                      onChange={() =>
                        setOptSelected((prev) => {
                          const next = new Set(prev);
                          if (next.has(task.action)) next.delete(task.action);
                          else next.add(task.action);
                          return next;
                        })
                      }
                      className="mt-0.5 h-3.5 w-3.5 shrink-0 cursor-pointer"
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-semibold text-[#F4F6FA]">
                          {lang === 'zh-CN' ? task.name_zh : task.name}
                        </span>
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span
                            className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                            style={{ background: recStyle.bg, color: recStyle.color }}
                          >
                            {lang === 'zh-CN' ? task.advice_zh : task.advice_en}
                          </span>
                          {task.whitelisted && (
                            <span
                              className="rounded-full px-2 py-0.5 text-[10px]"
                              style={{ background: 'var(--bg-subtle)', color: 'var(--text-muted)' }}
                            >
                              {dict.apps.optWhitelisted}
                            </span>
                          )}
                          {badge && (
                            <span
                              className="rounded-full px-2 py-0.5 text-[10px] font-semibold"
                              style={{ background: badge.bg, color: badge.color }}
                            >
                              {badge.label}
                            </span>
                          )}
                        </div>
                      </div>
                      <div className="mt-1 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                        {lang === 'zh-CN' ? task.desc_zh : task.description}
                      </div>
                      {result?.detail && (
                        <div className="mt-1.5 truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                          {result.detail}
                        </div>
                      )}
                    </div>
                  </label>
                );
              })}
            </div>
          )}
        </div>
      )}

      {/* Confirm Dialogs */}
      <ConfirmDialog
        open={uninstallConfirm}
        title={dict.apps.confirmUninstallTitle}
        description={deleteMode === 'permanent' ? dict.apps.confirmUninstallPermDesc : dict.apps.confirmUninstallTrashDesc}
        statsLabel={`${inspection?.name ?? ''} · ${uninstallStats.count} ${dict.clean.items} · ${formatBytes(uninstallStats.bytes)}`}
        note={uninstallStats.needsSudo ? dict.apps.confirmUninstallSudo : undefined}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={dict.apps.uninstallBtn}
        tone={deleteMode === 'permanent' ? 'danger' : 'warn'}
        onCancel={() => setUninstallConfirm(false)}
        onConfirm={() => void handleExecuteUninstall()}
      />

      <ConfirmDialog
        open={slimConfirm}
        title={dict.apps.slimConfirmTitle}
        description={dict.apps.slimConfirmDesc}
        statsLabel={`${slimStats.count} · -${formatBytes(slimStats.bytes)}`}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={dict.apps.slimBtn}
        tone="warn"
        onCancel={() => setSlimConfirm(false)}
        onConfirm={() => void handleExecuteSlim()}
      />

      <ConfirmDialog
        open={optConfirm}
        title={dict.apps.optConfirmTitle}
        description={dict.apps.optConfirmDesc}
        statsLabel={`${optStats.count} ${dict.clean.items}`}
        note={optStats.needsSudo ? dict.apps.optConfirmSudo : undefined}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={dict.apps.optRunBtn}
        tone="warn"
        onCancel={() => setOptConfirm(false)}
        onConfirm={() => void handleExecuteOptimize()}
      />
    </div>
  );
};
