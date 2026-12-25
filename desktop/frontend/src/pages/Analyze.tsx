import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowLeft,
  Check,
  ChevronRight,
  Copy,
  Disc3,
  FileText,
  Folder,
  FolderOpen,
  HardDrive,
  LayoutGrid,
  List,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react';
import { analyzecore } from '../../wailsjs/go/models';
import { Dict, Lang } from '../i18n';
import { formatBytes, shortenHome } from '../utils/format';
import { copyPathToClipboard, formatSpaceName, getSpaceColor } from '../utils/spaceColors';
import { SunburstChart } from '../components/SunburstChart';
import { TreemapChart } from '../components/TreemapChart';
import { ConfirmDialog } from '../components/ConfirmDialog';

interface AnalyzePageProps {
  dict: Dict;
  lang: Lang;
  homeDir: string;
  viewMode: 'sunburst' | 'treemap' | 'list';
  output: analyzecore.ScanOutput | null;
  volumes: analyzecore.Entry[];
  scanning: boolean;
  progress: {
    path: string;
    files_scanned: number;
    dirs_scanned: number;
    bytes_scanned: number;
    current_path: string;
    phase: string;
    completed?: number;
    total?: number;
  } | null;
  onChangeViewMode: (m: 'sunburst' | 'treemap' | 'list') => void;
  onScanOverview: () => void;
  onScanDirectory: (path: string) => void;
  onRefreshOverview?: () => void;
  onRefreshDirectory?: (path: string) => void;
  onCancel: () => void;
  onReveal: (path: string) => void;
  onTrash: (paths: string[], sizes: Record<string, number>) => Promise<analyzecore.TrashResult | null>;
}

interface PendingTrashTarget {
  paths: string[];
  sizes: Record<string, number>;
  totalBytes: number;
  label?: string;
}

export const AnalyzePage: React.FC<AnalyzePageProps> = ({
  dict,
  lang,
  homeDir,
  viewMode,
  output,
  volumes,
  scanning,
  progress,
  onChangeViewMode,
  onScanOverview,
  onScanDirectory,
  onRefreshOverview,
  onRefreshDirectory,
  onCancel,
  onReveal,
  onTrash,
}) => {
  const [tab, setTab] = useState<'entries' | 'large'>('entries');
  const [selectedPaths, setSelectedPaths] = useState<Set<string>>(new Set());
  const [hoveredPath, setHoveredPath] = useState<string | null>(null);
  const [selectedFilePath, setSelectedFilePath] = useState<string | null>(null);
  const [copiedPath, setCopiedPath] = useState<string | null>(null);
  const [copyStatusText, setCopyStatusText] = useState('');
  const [visibleLimit, setVisibleLimit] = useState(100);
  const [pendingTrash, setPendingTrash] = useState<PendingTrashTarget | null>(null);
  const [trashBanner, setTrashBanner] = useState<{ ok: boolean; text: string } | null>(null);

  // Resizable left file-list pane (default compact 308px, persisted across sessions)
  const DEFAULT_LEFT_WIDTH = 308;
  const MIN_LEFT_WIDTH = 236;
  const [leftWidth, setLeftWidth] = useState<number>(() => {
    try {
      const saved = Number(window.localStorage.getItem('aera.space.leftWidth'));
      if (Number.isFinite(saved) && saved >= MIN_LEFT_WIDTH && saved <= 620) return saved;
    } catch {
      /* ignore */
    }
    return DEFAULT_LEFT_WIDTH;
  });
  const [draggingSplit, setDraggingSplit] = useState(false);

  const splitContainerRef = useRef<HTMLDivElement | null>(null);
  const copyTimerRef = useRef<number | null>(null);
  const bannerTimerRef = useRef<number | null>(null);
  const lastLiveMsgRef = useRef<string>('');
  const rowRefs = useRef<Map<string, HTMLDivElement>>(new Map());

  useEffect(() => {
    if (!draggingSplit) return;
    const onMove = (e: PointerEvent) => {
      const container = splitContainerRef.current;
      if (!container) return;
      const rect = container.getBoundingClientRect();
      const maxW = Math.max(MIN_LEFT_WIDTH + 40, Math.round(rect.width * 0.55));
      const next = Math.max(MIN_LEFT_WIDTH, Math.min(maxW, Math.round(e.clientX - rect.left)));
      setLeftWidth(next);
    };
    const onUp = () => setDraggingSplit(false);
    document.body.style.cursor = 'col-resize';
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onUp);
    return () => {
      document.body.style.cursor = '';
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onUp);
    };
  }, [draggingSplit]);

  useEffect(() => {
    if (draggingSplit) return;
    try {
      window.localStorage.setItem('aera.space.leftWidth', String(leftWidth));
    } catch {
      /* ignore */
    }
  }, [leftWidth, draggingSplit]);

  const visibleEntries = useMemo(() => {
    const raw = output?.entries ?? [];
    return output?.overview ? raw.filter((e) => e.size > 0) : raw;
  }, [output]);

  const largeFileEntries = useMemo<analyzecore.Entry[]>(() => {
    return (output?.large_files ?? [])
      .filter((f) => f.size > 0)
      .map(
        (f) =>
          new analyzecore.Entry({
            name: f.name,
            path: f.path,
            size: f.size,
            is_dir: false,
            cleanable: false,
            scan_status: '',
          })
      );
  }, [output]);

  const largeFilesTotal = useMemo(
    () => largeFileEntries.reduce((acc, item) => acc + Math.max(0, item.size), 0),
    [largeFileEntries]
  );

  // Right chart entries & total sync dynamically with the active left tab (entries vs large files)
  const activeChartEntries = tab === 'large' && !output?.overview ? largeFileEntries : visibleEntries;
  const activeChartTotal =
    tab === 'large' && !output?.overview ? largeFilesTotal : (output?.total_size ?? 0);

  useEffect(() => {
    setSelectedPaths(new Set());
    setHoveredPath(null);
    setSelectedFilePath(null);
    setVisibleLimit(100);
    if (output?.overview) setTab('entries');
  }, [output?.path, output?.overview]);

  useEffect(() => {
    setHoveredPath(null);
    setSelectedFilePath(null);
  }, [tab]);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current) window.clearTimeout(copyTimerRef.current);
      if (bannerTimerRef.current) window.clearTimeout(bannerTimerRef.current);
    };
  }, []);

  const breadcrumbs = useMemo(() => {
    if (!output || output.overview) return [];
    const parts = output.path.split('/').filter(Boolean);
    const acc: Array<{ label: string; path: string }> = [];
    let cur = '';
    for (const part of parts) {
      cur += '/' + part;
      acc.push({ label: part, path: cur });
    }
    return acc;
  }, [output]);

  const parentPath = useMemo(() => {
    if (!output || output.overview) return null;
    if (breadcrumbs.length <= 1) return '__overview__';
    return breadcrumbs[breadcrumbs.length - 2].path;
  }, [output, breadcrumbs]);

  const handleGoUp = () => {
    if (!parentPath || scanning) return;
    if (parentPath === '__overview__') onScanOverview();
    else onScanDirectory(parentPath);
  };

  // Consistent color mapping keyed by path matching the active chart (entries OR large files)
  const colorMap = useMemo(() => {
    const map = new Map<string, ReturnType<typeof getSpaceColor>>();
    const valid = activeChartEntries.filter((e) => e.size > 0);
    valid.forEach((entry, idx) => {
      map.set(entry.path, getSpaceColor(idx));
    });
    return map;
  }, [activeChartEntries]);

  const inspectedEntry = useMemo(() => {
    if (!selectedFilePath) return null;
    return activeChartEntries.find((e) => e.path === selectedFilePath) ?? null;
  }, [selectedFilePath, activeChartEntries]);

  const selectedSummary = useMemo(() => {
    const sizes: Record<string, number> = {};
    let total = 0;
    const allItems = [
      ...(output?.entries ?? []).map((e) => ({ path: e.path, size: e.size })),
      ...(output?.large_files ?? []).map((f) => ({ path: f.path, size: f.size })),
    ];
    for (const item of allItems) {
      if (selectedPaths.has(item.path)) {
        sizes[item.path] = Math.max(0, item.size);
        total += Math.max(0, item.size);
      }
    }
    return { sizes, total, count: selectedPaths.size };
  }, [output, selectedPaths]);

  const toggleSelect = (path: string) => {
    setSelectedPaths((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  const handleCopyPath = async (path: string) => {
    if (copyTimerRef.current) window.clearTimeout(copyTimerRef.current);
    const ok = await copyPathToClipboard(path);
    let msg = ok ? dict.space.copied : dict.space.copyFailed;
    if (msg === lastLiveMsgRef.current) msg += '\u00A0';
    lastLiveMsgRef.current = msg;
    setCopiedPath(ok ? path : null);
    setCopyStatusText(msg);
    copyTimerRef.current = window.setTimeout(() => {
      setCopiedPath(null);
      setCopyStatusText('');
    }, 1800);
  };

  const handleClickLeftItem = (entry: analyzecore.Entry) => {
    if (entry.is_dir) {
      onScanDirectory(entry.path);
      return;
    }
    // Clicking a file focuses/highlights it live on the right chart and opens the right-side File Inspector
    setSelectedFilePath((cur) => (cur === entry.path ? null : entry.path));
  };

  const handleSelectChartEntry = (entry: analyzecore.Entry) => {
    if (entry.is_dir) {
      onScanDirectory(entry.path);
      return;
    }
    setSelectedFilePath((cur) => (cur === entry.path ? null : entry.path));
    const node = rowRefs.current.get(entry.path);
    node?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  };

  const requestSingleTrash = (path: string, name: string, size: number) => {
    setPendingTrash({
      paths: [path],
      sizes: { [path]: Math.max(0, size) },
      totalBytes: Math.max(0, size),
      label: `${name} · ${formatBytes(size)}`,
    });
  };

  const requestBatchTrash = () => {
    if (selectedSummary.count === 0) return;
    setPendingTrash({
      paths: Array.from(selectedPaths),
      sizes: selectedSummary.sizes,
      totalBytes: selectedSummary.total,
      label: `${selectedSummary.count} · ${formatBytes(selectedSummary.total)}`,
    });
  };

  const handleConfirmTrash = async () => {
    const target = pendingTrash;
    setPendingTrash(null);
    if (!target) return;
    const res = await onTrash(target.paths, target.sizes);
    setSelectedPaths(new Set());
    if (selectedFilePath && target.paths.includes(selectedFilePath)) {
      setSelectedFilePath(null);
    }
    if (bannerTimerRef.current) window.clearTimeout(bannerTimerRef.current);
    if (res && res.failed && Object.keys(res.failed).length > 0) {
      const firstErr = Object.values(res.failed)[0];
      setTrashBanner({ ok: false, text: `${dict.space.trashFailed}: ${firstErr}` });
    } else {
      setTrashBanner({ ok: true, text: `${dict.space.trashedToast} (${formatBytes(target.totalBytes)})` });
    }
    bannerTimerRef.current = window.setTimeout(() => setTrashBanner(null), 3200);
  };

  const quickLocations = useMemo(() => {
    const base = [
      { label: dict.space.overview, path: '__overview__' },
      ...(homeDir
        ? [
            { label: dict.space.home, path: homeDir },
            { label: dict.space.library, path: `${homeDir}/Library` },
          ]
        : []),
      { label: dict.space.applications, path: '/Applications' },
    ];
    for (const vol of volumes) base.push({ label: vol.name, path: vol.path });
    return base;
  }, [dict, homeDir, volumes]);

  const handleRefresh = () => {
    if (!output || output.overview) {
      if (onRefreshOverview) onRefreshOverview();
      else onScanOverview();
    } else {
      if (onRefreshDirectory) onRefreshDirectory(output.path);
      else onScanDirectory(output.path);
    }
  };

  const currentRegionTitle = useMemo(() => {
    if (!output || output.overview) return dict.space.overview;
    return output.path.split('/').pop() || '/';
  }, [output, dict.space.overview]);

  const showChart = viewMode !== 'list';
  const isCompactList = showChart && leftWidth < 304;
  const inspectedSwatch = inspectedEntry ? colorMap.get(inspectedEntry.path) : undefined;
  const inspectedSharePct =
    inspectedEntry && output && output.total_size > 0
      ? (inspectedEntry.size / output.total_size) * 100
      : 0;

  return (
    <div className="mx-auto flex h-full w-full max-w-[1260px] flex-col gap-3">
      {/* Screen-reader live region for copy feedback */}
      <span className="sr-only" role="status">
        {copyStatusText}
      </span>

      {/* Compact single-row toolbar: roots on left, actions + view switcher on right */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-center gap-1.5">
          {quickLocations.map((loc) => {
            const isActive =
              (loc.path === '__overview__' && (!output || output.overview)) ||
              (output && !output.overview && output.path === loc.path);
            return (
              <button
                key={loc.path}
                type="button"
                disabled={scanning}
                onClick={() => (loc.path === '__overview__' ? onScanOverview() : onScanDirectory(loc.path))}
                className="flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium transition disabled:opacity-50"
                style={{
                  background: isActive ? 'var(--btn-primary-bg)' : 'rgba(244, 246, 250, 0.08)',
                  color: isActive ? 'var(--btn-primary-fg)' : 'var(--text-secondary)',
                  border: `1px solid ${isActive ? 'transparent' : 'var(--border-hairline)'}`,
                }}
              >
                {loc.path.startsWith('/Volumes/') && <HardDrive className="h-3 w-3" />}
                {loc.label}
              </button>
            );
          })}
        </div>

        <div className="flex items-center gap-2">
          {selectedSummary.count > 0 && !output?.overview && (
            <button
              type="button"
              onClick={requestBatchTrash}
              className="flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium text-white transition hover:opacity-90"
              style={{ background: 'var(--status-danger)' }}
            >
              <Trash2 className="h-3.5 w-3.5" />
              {dict.space.trash} ({formatBytes(selectedSummary.total)})
            </button>
          )}

          <div className="aera-pill-bar flex items-center rounded-full p-0.5 text-xs">
            {(
              [
                { id: 'treemap', label: dict.space.treemap, icon: <LayoutGrid className="h-3.5 w-3.5" /> },
                { id: 'sunburst', label: dict.space.sunburst, icon: <Disc3 className="h-3.5 w-3.5" /> },
                { id: 'list', label: dict.space.list, icon: <List className="h-3.5 w-3.5" /> },
              ] as const
            ).map((opt) => (
              <button
                key={opt.id}
                type="button"
                title={opt.label}
                onClick={() => onChangeViewMode(opt.id)}
                className="flex cursor-pointer items-center gap-1 rounded-full px-2.5 py-1 font-medium transition"
                style={{
                  background: viewMode === opt.id ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                  color: viewMode === opt.id ? 'var(--text-primary)' : 'var(--text-secondary)',
                }}
              >
                {opt.icon}
                <span className="hidden sm:inline">{opt.label}</span>
              </button>
            ))}
          </div>

          {scanning ? (
            <button
              type="button"
              onClick={onCancel}
              className="aera-btn-secondary flex cursor-pointer items-center gap-1 rounded-full px-3 py-1.5 text-xs font-medium"
            >
              <X className="h-3.5 w-3.5" />
              {dict.space.cancel}
            </button>
          ) : (
            <button
              type="button"
              onClick={handleRefresh}
              title={dict.space.refresh}
              className="aera-btn-secondary flex h-8 w-8 cursor-pointer items-center justify-center rounded-full transition hover:opacity-80"
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      </div>

      {/* Breadcrumbs + compact trash status banner */}
      {(breadcrumbs.length > 0 || trashBanner) && (
        <div className="flex flex-wrap items-center justify-between gap-2 px-1 text-xs">
          <div className="flex min-w-0 flex-wrap items-center gap-1">
            {breadcrumbs.length > 0 && (
              <>
                <button
                  type="button"
                  onClick={onScanOverview}
                  className="cursor-pointer font-medium hover:underline"
                  style={{ color: 'var(--text-secondary)' }}
                >
                  {dict.space.overview}
                </button>
                {breadcrumbs.map((bc, idx) => (
                  <React.Fragment key={bc.path}>
                    <ChevronRight className="h-3 w-3 shrink-0" style={{ color: 'var(--text-muted)' }} />
                    <button
                      type="button"
                      disabled={idx === breadcrumbs.length - 1}
                      onClick={() => onScanDirectory(bc.path)}
                      className="cursor-pointer truncate font-medium hover:underline disabled:cursor-default disabled:no-underline"
                      style={{
                        color: idx === breadcrumbs.length - 1 ? 'var(--text-primary)' : 'var(--text-secondary)',
                      }}
                    >
                      {bc.label}
                    </button>
                  </React.Fragment>
                ))}
              </>
            )}
          </div>

          {trashBanner && (
            <div
              className="flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-medium"
              style={{
                background: trashBanner.ok ? 'var(--status-safe-bg)' : 'var(--status-danger-bg)',
                color: trashBanner.ok ? 'var(--status-safe)' : 'var(--status-danger)',
              }}
            >
              {trashBanner.text}
            </div>
          )}
        </div>
      )}

      {/* Compact live scan progress strip */}
      {scanning && (
        <div className="aera-card flex items-center justify-between gap-3 rounded-2xl px-4 py-2 text-xs">
          <div className="flex min-w-0 items-center gap-2.5">
            <RefreshCw className="h-3.5 w-3.5 shrink-0 animate-spin" style={{ color: 'var(--text-secondary)' }} />
            <span className="truncate font-mono text-[11px]" style={{ color: 'var(--text-secondary)' }}>
              {progress?.current_path ? shortenHome(progress.current_path, homeDir) : '...'}
            </span>
          </div>
          <span className="shrink-0 font-semibold tabular-nums">
            {progress?.phase === 'overview'
              ? `${progress.completed ?? 0}/${progress.total ?? '?'}`
              : formatBytes(progress?.bytes_scanned ?? 0)}
          </span>
        </div>
      )}

      {/* Main Resizable Split Workspace: Left = File List, Draggable Divider, Right = Synchronized Chart */}
      <div
        ref={splitContainerRef}
        className={showChart ? 'flex min-h-0 flex-1 flex-col gap-3 md:flex-row md:gap-0' : 'flex min-h-0 flex-1 flex-col'}
      >
        {/* LEFT PANEL: File & Folder List (container-aware clean 2-row header so nothing ever collides) */}
        <section
          className="aera-card flex min-h-0 flex-col overflow-hidden rounded-3xl md:shrink-0"
          style={
            showChart
              ? { containerType: 'inline-size', width: undefined, flexBasis: `${leftWidth}px` }
              : { containerType: 'inline-size' }
          }
        >
          {/* Row 1: Region identity (Back + Title) & Size/Copy — generous breathing room at any width */}
          <div
            className="flex shrink-0 flex-col gap-2 border-b px-3.5 py-2.5 text-xs"
            style={{ borderColor: 'var(--border-hairline)' }}
          >
            <div className="flex min-w-0 items-center justify-between gap-2">
              <div className="flex min-w-0 flex-1 items-center gap-1.5">
                {parentPath && (
                  <button
                    type="button"
                    onClick={handleGoUp}
                    disabled={scanning}
                    title={dict.space.backUp}
                    aria-label={dict.space.backUp}
                    className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-lg transition hover:bg-[var(--bg-subtle)] disabled:opacity-40"
                    style={{ color: 'var(--text-secondary)' }}
                  >
                    <ArrowLeft className="h-3.5 w-3.5" />
                  </button>
                )}
                <span className="truncate text-[13px] font-semibold text-[#F4F6FA]" title={output?.path || currentRegionTitle}>
                  {currentRegionTitle}
                </span>
              </div>

              <div className="flex shrink-0 items-center gap-1.5">
                {output && !output.overview && (
                  <button
                    type="button"
                    onClick={() => void handleCopyPath(output.path)}
                    title={`${dict.space.copyPath}: ${output.path}`}
                    aria-label={`${dict.space.copyPath} ${output.path}`}
                    data-copied={copiedPath === output.path ? '' : undefined}
                    className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-md transition hover:bg-[var(--bg-subtle)]"
                    style={{
                      color: copiedPath === output.path ? 'var(--status-safe)' : 'var(--text-muted)',
                    }}
                  >
                    {copiedPath === output.path ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  </button>
                )}
                {output && (
                  <span className="shrink-0 font-semibold tabular-nums text-[#F4F6FA]/85">
                    {formatBytes(output.total_size)}
                  </span>
                )}
              </div>
            </div>

            {/* Row 2: Clean non-wrapping segmented tablist (Entries vs Large Files) — only inside a folder */}
            {output && !output.overview && (
              <div
                role="tablist"
                aria-label={lang === 'zh-CN' ? '列表视图切换' : 'File list view'}
                className="grid grid-cols-2 gap-1 rounded-xl p-0.5"
                style={{ background: 'rgba(244, 246, 250, 0.05)', border: '1px solid var(--border-hairline)' }}
              >
                <button
                  type="button"
                  role="tab"
                  aria-selected={tab === 'entries'}
                  onClick={() => setTab('entries')}
                  className="relative flex min-w-0 cursor-pointer items-center justify-center gap-1 rounded-[10px] px-2 py-1 text-[11.5px] font-medium transition"
                  style={{
                    background: tab === 'entries' ? 'rgba(244, 246, 250, 0.14)' : 'transparent',
                    color: tab === 'entries' ? 'var(--text-primary)' : 'var(--text-secondary)',
                  }}
                >
                  <span className="truncate">{lang === 'zh-CN' ? '项目' : 'Items'}</span>
                  <span className="shrink-0 tabular-nums opacity-70">{visibleEntries.length}</span>
                  {tab === 'entries' && (
                    <span
                      aria-hidden="true"
                      className="pointer-events-none absolute right-3 bottom-0 left-3 border-b-2 border-[#F4F6FA]/65"
                    />
                  )}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={tab === 'large'}
                  onClick={() => setTab('large')}
                  className="relative flex min-w-0 cursor-pointer items-center justify-center gap-1 rounded-[10px] px-2 py-1 text-[11.5px] font-medium transition"
                  style={{
                    background: tab === 'large' ? 'rgba(244, 246, 250, 0.14)' : 'transparent',
                    color: tab === 'large' ? 'var(--text-primary)' : 'var(--text-secondary)',
                  }}
                >
                  <span className="truncate">{dict.space.largeFiles}</span>
                  <span className="shrink-0 tabular-nums opacity-70">{largeFileEntries.length}</span>
                  {tab === 'large' && (
                    <span
                      aria-hidden="true"
                      className="pointer-events-none absolute right-3 bottom-0 left-3 border-b-2 border-[#F4F6FA]/65"
                    />
                  )}
                </button>
              </div>
            )}
          </div>

          {/* Scrollable file list body */}
          <div className="aera-scroll min-h-0 flex-1 overflow-y-auto">
            {!output ? (
              <div className="flex h-full items-center justify-center p-8 text-xs" style={{ color: 'var(--text-muted)' }}>
                {scanning ? '...' : dict.space.empty}
              </div>
            ) : tab === 'entries' ? (
              visibleEntries.length === 0 ? (
                <div className="p-8 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
                  {dict.space.empty}
                </div>
              ) : (
                <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                  {visibleEntries.slice(0, visibleLimit).map((entry) => {
                    const pct = output.total_size > 0 ? Math.min(100, (entry.size / output.total_size) * 100) : 0;
                    const swatch = colorMap.get(entry.path);
                    const displayName = formatSpaceName(entry.name, output.overview, lang);
                    const isHovered = hoveredPath === entry.path;
                    const isFocused = selectedFilePath === entry.path;
                    const isCopied = copiedPath === entry.path;
                    const canTrash = !output.overview;

                    return (
                      <div
                        key={entry.path}
                        ref={(el) => {
                          if (el) rowRefs.current.set(entry.path, el);
                          else rowRefs.current.delete(entry.path);
                        }}
                        onMouseEnter={() => setHoveredPath(entry.path)}
                        onMouseLeave={() => setHoveredPath((cur) => (cur === entry.path ? null : cur))}
                        className="group flex items-center justify-between gap-2 px-3 py-2 text-xs transition-colors"
                        style={{
                          borderColor: 'var(--border-hairline)',
                          background: isFocused
                            ? swatch
                              ? `rgba(${swatch.rgb}, 0.22)`
                              : 'rgba(244, 246, 250, 0.14)'
                            : isHovered
                              ? 'rgba(244, 246, 250, 0.08)'
                              : 'transparent',
                          boxShadow: isFocused && swatch ? `inset 3px 0 0 ${swatch.hex}` : undefined,
                        }}
                      >
                        <div className="flex min-w-0 flex-1 items-center gap-2">
                          {canTrash && (
                            <input
                              type="checkbox"
                              checked={selectedPaths.has(entry.path)}
                              onChange={() => toggleSelect(entry.path)}
                              aria-label={displayName}
                              className="h-3.5 w-3.5 shrink-0 cursor-pointer"
                            />
                          )}

                          {/* Color dot matching right chart */}
                          <span
                            className="h-2 w-2 shrink-0 rounded-full"
                            style={{
                              background: swatch ? swatch.hex : 'rgba(244, 246, 250, 0.26)',
                              boxShadow: swatch && (isHovered || isFocused) ? `0 0 8px rgba(${swatch.rgb}, 0.85)` : 'none',
                            }}
                          />

                          {entry.is_dir ? (
                            <Folder
                              className="h-3.5 w-3.5 shrink-0"
                              style={{ color: swatch ? swatch.hex : 'var(--text-secondary)' }}
                            />
                          ) : (
                            <FileText
                              className="h-3.5 w-3.5 shrink-0"
                              style={{ color: swatch ? swatch.hex : 'var(--text-muted)' }}
                            />
                          )}

                          <button
                            type="button"
                            onClick={() => handleClickLeftItem(entry)}
                            title={entry.path}
                            className="flex min-w-0 flex-1 cursor-pointer flex-col text-left"
                          >
                            <div className="flex min-w-0 items-center gap-1.5">
                              <span className="truncate font-medium text-[#F4F6FA]">{displayName}</span>
                              {entry.cleanable && (
                                <span
                                  className="shrink-0 rounded-full px-1.5 py-0.5 text-[9.5px] font-medium"
                                  style={{ background: 'var(--status-safe-bg)', color: 'var(--status-safe)' }}
                                >
                                  {dict.space.cleanable}
                                </span>
                              )}
                              {entry.scan_status === 'partial' && (
                                <span
                                  className="shrink-0 rounded-full px-1.5 py-0.5 text-[9.5px] font-medium"
                                  style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                                >
                                  {dict.space.partial}
                                </span>
                              )}
                            </div>
                            {/* Color-coded proportion bar */}
                            <div
                              className="mt-1 h-[3px] w-full max-w-[140px] overflow-hidden rounded-full"
                              style={{ background: 'rgba(244, 246, 250, 0.08)' }}
                            >
                              <div
                                className="h-full rounded-full transition-all duration-150"
                                style={{
                                  width: `${Math.max(2, pct)}%`,
                                  background: swatch ? swatch.hex : 'rgba(244, 246, 250, 0.45)',
                                  opacity: isHovered || isFocused ? 1 : 0.82,
                                }}
                              />
                            </div>
                          </button>
                        </div>

                        {/* Actions (automatically float on hover when panel is narrow) + size */}
                        <div className="relative flex shrink-0 items-center gap-0.5">
                          <div
                            className={
                              isCompactList
                                ? `flex items-center gap-0.5 rounded-lg px-1 py-0.5 transition-opacity ${
                                    isCopied
                                      ? 'opacity-100'
                                      : 'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100'
                                  }`
                                : 'flex items-center gap-0.5'
                            }
                            style={
                              isCompactList
                                ? {
                                    position: 'absolute',
                                    right: 64,
                                    background: 'rgba(19, 26, 43, 0.92)',
                                    border: '1px solid var(--border-hairline)',
                                    backdropFilter: 'blur(8px)',
                                  }
                                : undefined
                            }
                          >
                            <button
                              type="button"
                              title={isCopied ? dict.space.copied : `${dict.space.copyPath}: ${entry.path}`}
                              aria-label={`${dict.space.copyPath} ${displayName}`}
                              data-copied={isCopied ? '' : undefined}
                              onClick={() => void handleCopyPath(entry.path)}
                              className={`flex min-h-6 min-w-6 cursor-pointer items-center justify-center rounded-md p-1 transition ${
                                isCopied || isCompactList
                                  ? 'opacity-100'
                                  : 'opacity-45 group-hover:opacity-100 group-focus-within:opacity-100 focus-visible:opacity-100'
                              }`}
                              style={{ color: isCopied ? 'var(--status-safe)' : 'var(--text-secondary)' }}
                            >
                              {isCopied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                            </button>

                            <button
                              type="button"
                              title={dict.space.reveal}
                              aria-label={`${dict.space.reveal} ${displayName}`}
                              onClick={() => onReveal(entry.path)}
                              className={`flex min-h-6 min-w-6 cursor-pointer items-center justify-center rounded-md p-1 transition ${
                                isCompactList
                                  ? 'opacity-90 hover:opacity-100'
                                  : 'opacity-45 group-hover:opacity-100 group-focus-within:opacity-100 focus-visible:opacity-100'
                              }`}
                              style={{ color: 'var(--text-secondary)' }}
                            >
                              <FolderOpen className="h-3.5 w-3.5" />
                            </button>

                            {canTrash && (
                              <button
                                type="button"
                                title={dict.space.trash}
                                aria-label={`${dict.space.trash} ${displayName}`}
                                onClick={() => requestSingleTrash(entry.path, displayName, entry.size)}
                                className={`flex min-h-6 min-w-6 cursor-pointer items-center justify-center rounded-md p-1 transition ${
                                  isCompactList
                                    ? 'opacity-90 hover:opacity-100'
                                    : 'opacity-45 group-hover:opacity-100 group-focus-within:opacity-100 focus-visible:opacity-100'
                                }`}
                                style={{ color: 'var(--status-danger)' }}
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                              </button>
                            )}
                          </div>

                          <span className="ml-1 w-[62px] text-right font-semibold tabular-nums text-[#F4F6FA]">
                            {formatBytes(entry.size)}
                            {entry.scan_status === 'partial' ? '+' : ''}
                          </span>
                        </div>
                      </div>
                    );
                  })}
                  {visibleEntries.length > visibleLimit && (
                    <div className="p-2.5 text-center">
                      <button
                        type="button"
                        onClick={() => setVisibleLimit((n) => n + 100)}
                        className="aera-btn-secondary cursor-pointer rounded-full px-3.5 py-1 text-[11px] font-medium"
                      >
                        {dict.clean.showMore} ({visibleEntries.length - visibleLimit})
                      </button>
                    </div>
                  )}
                </div>
              )
            ) : largeFileEntries.length === 0 ? (
              <div className="p-8 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
                {dict.space.noLarge}
              </div>
            ) : (
              <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                {largeFileEntries.map((file) => {
                  const pct = largeFilesTotal > 0 ? Math.min(100, (file.size / largeFilesTotal) * 100) : 0;
                  const swatch = colorMap.get(file.path);
                  const isHovered = hoveredPath === file.path;
                  const isFocused = selectedFilePath === file.path;
                  const isCopied = copiedPath === file.path;

                  return (
                    <div
                      key={file.path}
                      ref={(el) => {
                        if (el) rowRefs.current.set(file.path, el);
                        else rowRefs.current.delete(file.path);
                      }}
                      onMouseEnter={() => setHoveredPath(file.path)}
                      onMouseLeave={() => setHoveredPath((cur) => (cur === file.path ? null : cur))}
                      className="group flex items-center justify-between gap-2 px-3 py-2 text-xs transition-colors"
                      style={{
                        borderColor: 'var(--border-hairline)',
                        background: isFocused
                          ? swatch
                            ? `rgba(${swatch.rgb}, 0.22)`
                            : 'rgba(244, 246, 250, 0.14)'
                          : isHovered
                            ? 'rgba(244, 246, 250, 0.08)'
                            : 'transparent',
                        boxShadow: isFocused && swatch ? `inset 3px 0 0 ${swatch.hex}` : undefined,
                      }}
                    >
                      <div className="flex min-w-0 flex-1 items-center gap-2">
                        <input
                          type="checkbox"
                          checked={selectedPaths.has(file.path)}
                          onChange={() => toggleSelect(file.path)}
                          aria-label={file.name}
                          className="h-3.5 w-3.5 shrink-0 cursor-pointer"
                        />
                        <span
                          className="h-2 w-2 shrink-0 rounded-full"
                          style={{
                            background: swatch ? swatch.hex : 'rgba(244, 246, 250, 0.26)',
                            boxShadow: swatch && (isHovered || isFocused) ? `0 0 8px rgba(${swatch.rgb}, 0.85)` : 'none',
                          }}
                        />
                        <FileText
                          className="h-3.5 w-3.5 shrink-0"
                          style={{ color: swatch ? swatch.hex : 'var(--text-muted)' }}
                        />
                        <button
                          type="button"
                          onClick={() => handleClickLeftItem(file)}
                          title={file.path}
                          className="flex min-w-0 flex-1 cursor-pointer flex-col text-left"
                        >
                          <div className="truncate font-medium text-[#F4F6FA]">{file.name}</div>
                          <div className="truncate font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                            {shortenHome(file.path, homeDir)}
                          </div>
                          <div
                            className="mt-1 h-[3px] w-full max-w-[140px] overflow-hidden rounded-full"
                            style={{ background: 'rgba(244, 246, 250, 0.08)' }}
                          >
                            <div
                              className="h-full rounded-full transition-all duration-150"
                              style={{
                                width: `${Math.max(2, pct)}%`,
                                background: swatch ? swatch.hex : 'rgba(244, 246, 250, 0.45)',
                                opacity: isHovered || isFocused ? 1 : 0.82,
                              }}
                            />
                          </div>
                        </button>
                      </div>

                      <div className="relative flex shrink-0 items-center gap-0.5">
                        <div
                          className={
                            isCompactList
                              ? `flex items-center gap-0.5 rounded-lg px-1 py-0.5 transition-opacity ${
                                  isCopied
                                    ? 'opacity-100'
                                    : 'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100'
                                }`
                              : 'flex items-center gap-0.5'
                          }
                          style={
                            isCompactList
                              ? {
                                  position: 'absolute',
                                  right: 64,
                                  background: 'rgba(19, 26, 43, 0.92)',
                                  border: '1px solid var(--border-hairline)',
                                  backdropFilter: 'blur(8px)',
                                }
                              : undefined
                          }
                        >
                          <button
                            type="button"
                            title={isCopied ? dict.space.copied : `${dict.space.copyPath}: ${file.path}`}
                            aria-label={`${dict.space.copyPath} ${file.name}`}
                            data-copied={isCopied ? '' : undefined}
                            onClick={() => void handleCopyPath(file.path)}
                            className={`flex min-h-6 min-w-6 cursor-pointer items-center justify-center rounded-md p-1 transition ${
                              isCopied || isCompactList
                                ? 'opacity-100'
                                : 'opacity-45 group-hover:opacity-100 group-focus-within:opacity-100 focus-visible:opacity-100'
                            }`}
                            style={{ color: isCopied ? 'var(--status-safe)' : 'var(--text-secondary)' }}
                          >
                            {isCopied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                          </button>
                          <button
                            type="button"
                            title={dict.space.reveal}
                            aria-label={`${dict.space.reveal} ${file.name}`}
                            onClick={() => onReveal(file.path)}
                            className={`flex min-h-6 min-w-6 cursor-pointer items-center justify-center rounded-md p-1 transition ${
                              isCompactList
                                ? 'opacity-90 hover:opacity-100'
                                : 'opacity-45 group-hover:opacity-100 group-focus-within:opacity-100 focus-visible:opacity-100'
                            }`}
                            style={{ color: 'var(--text-secondary)' }}
                          >
                            <FolderOpen className="h-3.5 w-3.5" />
                          </button>
                          <button
                            type="button"
                            title={dict.space.trash}
                            aria-label={`${dict.space.trash} ${file.name}`}
                            onClick={() => requestSingleTrash(file.path, file.name, file.size)}
                            className={`flex min-h-6 min-w-6 cursor-pointer items-center justify-center rounded-md p-1 transition ${
                              isCompactList
                                ? 'opacity-90 hover:opacity-100'
                                : 'opacity-45 group-hover:opacity-100 group-focus-within:opacity-100 focus-visible:opacity-100'
                            }`}
                            style={{ color: 'var(--status-danger)' }}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                        <span className="ml-1 w-[62px] text-right font-semibold tabular-nums text-[#F4F6FA]">
                          {formatBytes(file.size)}
                        </span>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </section>

        {/* DRAGGABLE RESIZE HANDLE (desktop split view) */}
        {showChart && (
          <div
            role="separator"
            aria-orientation="vertical"
            aria-label="Resize file list"
            tabIndex={0}
            title={lang === 'zh-CN' ? '拖拽调整宽度（双击复原）' : 'Drag to resize (double-click to reset)'}
            onPointerDown={(e) => {
              e.preventDefault();
              setDraggingSplit(true);
            }}
            onDoubleClick={() => setLeftWidth(DEFAULT_LEFT_WIDTH)}
            onKeyDown={(e) => {
              if (e.key === 'ArrowLeft') setLeftWidth((w) => Math.max(MIN_LEFT_WIDTH, w - 16));
              if (e.key === 'ArrowRight') setLeftWidth((w) => Math.min(560, w + 16));
            }}
            className="group hidden w-3.5 shrink-0 cursor-col-resize items-center justify-center focus:outline-none md:flex"
          >
            <span
              className="h-12 w-1 rounded-full transition-all duration-150 group-hover:h-16 group-focus-visible:h-16"
              style={{
                background: draggingSplit ? 'rgba(244, 246, 250, 0.58)' : 'rgba(244, 246, 250, 0.16)',
              }}
            />
          </div>
        )}

        {/* RIGHT PANEL: Synchronized Color-Coded Treemap or Sunburst Chart + Selected File Inspector */}
        {showChart && (
          <section className="aera-card relative flex min-h-0 min-w-0 flex-1 flex-col gap-2.5 overflow-hidden rounded-3xl p-3.5">
            {tab === 'large' && output && !output.overview && largeFileEntries.length > 0 && (
              <div className="flex shrink-0 items-center justify-between gap-2 px-1 text-[11.5px]">
                <span className="font-medium text-[#F4F6FA]">
                  {lang === 'zh-CN'
                    ? `大文件空间分布 · 前 ${largeFileEntries.length} 个大文件`
                    : `Large Files Distribution · Top ${largeFileEntries.length}`}
                </span>
                <span className="tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                  {formatBytes(largeFilesTotal)}
                  {output.total_size > 0
                    ? ` · ${lang === 'zh-CN' ? '占当前目录' : 'of folder'} ${Math.min(100, (largeFilesTotal / output.total_size) * 100).toFixed(1)}%`
                    : ''}
                </span>
              </div>
            )}

            <div className="min-h-0 flex-1">
              {output && activeChartEntries.length > 0 ? (
                viewMode === 'treemap' ? (
                  <TreemapChart
                    entries={activeChartEntries}
                    totalSize={activeChartTotal}
                    isOverview={output.overview && tab === 'entries'}
                    lang={lang}
                    dict={dict}
                    homeDir={homeDir}
                    hoveredPath={hoveredPath}
                    selectedPath={selectedFilePath}
                    hideFooter={Boolean(inspectedEntry)}
                    onHoverPath={setHoveredPath}
                    onSelectEntry={handleSelectChartEntry}
                  />
                ) : (
                  <SunburstChart
                    entries={activeChartEntries}
                    totalSize={activeChartTotal}
                    currentTitle={tab === 'large' ? dict.space.largeFiles : currentRegionTitle}
                    isOverview={output.overview && tab === 'entries'}
                    lang={lang}
                    dict={dict}
                    homeDir={homeDir}
                    canGoUp={tab === 'entries' && Boolean(parentPath)}
                    hoveredPath={hoveredPath}
                    selectedPath={selectedFilePath}
                    hideFooter={Boolean(inspectedEntry)}
                    onHoverPath={setHoveredPath}
                    onSelectEntry={handleSelectChartEntry}
                    onGoUp={handleGoUp}
                  />
                )
              ) : (
                <div className="flex h-full min-h-[300px] items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
                  {scanning ? '...' : tab === 'large' ? dict.space.noLarge : dict.space.empty}
                </div>
              )}
            </div>

            {/* Live Selected-File Inspector Card (appears immediately when user clicks any file on left or right) */}
            {inspectedEntry && (
              <div
                className="flex shrink-0 flex-wrap items-center justify-between gap-3 rounded-2xl px-3.5 py-2.5 text-xs"
                style={{
                  background: inspectedSwatch
                    ? `linear-gradient(120deg, rgba(${inspectedSwatch.rgb}, 0.16), rgba(244, 246, 250, 0.05))`
                    : 'rgba(244, 246, 250, 0.06)',
                  border: `1px solid ${inspectedSwatch ? inspectedSwatch.border : 'var(--border-hairline)'}`,
                }}
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span
                      className="h-2.5 w-2.5 shrink-0 rounded-full"
                      style={{ background: inspectedSwatch ? inspectedSwatch.hex : '#F4F6FA' }}
                    />
                    <span className="truncate font-semibold text-[#F4F6FA]">{inspectedEntry.name}</span>
                    <span className="shrink-0 font-semibold tabular-nums text-[#F4F6FA]">
                      {formatBytes(inspectedEntry.size)}
                    </span>
                    <span className="shrink-0 tabular-nums text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                      ({inspectedSharePct < 0.1 ? '<0.1' : inspectedSharePct.toFixed(1)}%)
                    </span>
                  </div>
                  <div className="mt-0.5 truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                    {shortenHome(inspectedEntry.path, homeDir)}
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => void handleCopyPath(inspectedEntry.path)}
                    className="aera-btn-secondary flex cursor-pointer items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-medium"
                    style={{
                      color: copiedPath === inspectedEntry.path ? 'var(--status-safe)' : undefined,
                    }}
                  >
                    {copiedPath === inspectedEntry.path ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                    {copiedPath === inspectedEntry.path ? dict.space.copied : dict.space.copyPath}
                  </button>
                  <button
                    type="button"
                    onClick={() => onReveal(inspectedEntry.path)}
                    className="aera-btn-secondary flex cursor-pointer items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-medium"
                  >
                    <FolderOpen className="h-3 w-3" />
                    {dict.space.reveal}
                  </button>
                  {!output?.overview && (
                    <button
                      type="button"
                      onClick={() => requestSingleTrash(inspectedEntry.path, inspectedEntry.name, inspectedEntry.size)}
                      className="flex cursor-pointer items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-medium transition hover:opacity-90"
                      style={{ background: 'var(--status-danger-bg)', color: 'var(--status-danger)' }}
                    >
                      <Trash2 className="h-3 w-3" />
                      {dict.space.trash}
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => setSelectedFilePath(null)}
                    aria-label={lang === 'zh-CN' ? '取消选中' : 'Clear selection'}
                    className="flex h-6 w-6 cursor-pointer items-center justify-center rounded-full transition hover:bg-[var(--bg-subtle)]"
                    style={{ color: 'var(--text-muted)' }}
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            )}
          </section>
        )}
      </div>

      <ConfirmDialog
        open={Boolean(pendingTrash)}
        title={dict.space.confirmTrashTitle}
        description={
          pendingTrash?.paths.length === 1
            ? `${shortenHome(pendingTrash.paths[0], homeDir)} — ${dict.space.confirmTrashDesc}`
            : dict.space.confirmTrashDesc
        }
        statsLabel={pendingTrash?.label ?? ''}
        cancelLabel={dict.space.confirmCancel}
        confirmLabel={dict.space.confirmTrash}
        tone="warn"
        onCancel={() => setPendingTrash(null)}
        onConfirm={() => void handleConfirmTrash()}
      />
    </div>
  );
};
