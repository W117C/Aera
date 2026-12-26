import React, { useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  ChevronDown,
  ChevronRight,
  Code2,
  Cpu,
  EyeOff,
  FolderOpen,
  Lock,
  Package,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Terminal,
  Trash2,
  X,
} from 'lucide-react';
import { audit } from '../../wailsjs/go/models';
import {
  ApplyHookCleanup,
  CleanAuditBundles,
  GetCachedDeepAudit,
  KeepAuditEntity,
  PreviewHookCleanup,
  RemovePersistenceItems,
  RollbackHookBackup,
  RunDeepAudit,
  TrashAuditPaths,
  UninstallGlobalCLI,
  UnkeepAuditEntity,
} from '../../wailsjs/go/main/App';
import { Dict, Lang } from '../i18n';
import { formatBytes, shortenHome } from '../utils/format';
import { ActiveWeather } from '../utils/weather';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { MascotStage } from '../components/MascotStage';

type AuditViewMode = 'simple' | 'expert';
type AuditSubTab = 'orphans' | 'persistence' | 'hooks' | 'cli';

interface DeepAuditProps {
  dict: Dict;
  lang: Lang;
  homeDir: string;
  weather: ActiveWeather;
  healthScore: number;
  onBack?: () => void;
  onReveal: (path: string) => void;
}

const FOOTPRINT_KIND_ZH: Record<string, string> = {
  dotdir: '点目录',
  app_support: '应用数据',
  preferences: '偏好设置',
  caches: '应用缓存',
  logs: '日志',
  http_storage: '网络缓存',
  saved_state: '窗口状态',
  webkit: 'WebKit 数据',
  containers: '沙盒容器',
  launch_agent: '失效自启项',
};

const FOOTPRINT_KIND_EN: Record<string, string> = {
  dotdir: 'Dotdir',
  app_support: 'App Support',
  preferences: 'Preferences',
  caches: 'Caches',
  logs: 'Logs',
  http_storage: 'HTTP Storage',
  saved_state: 'Saved State',
  webkit: 'WebKit',
  containers: 'Container',
  launch_agent: 'Dead LaunchAgent',
};

export const DeepAuditWorkbench: React.FC<DeepAuditProps> = ({
  dict,
  lang,
  homeDir,
  weather,
  healthScore,
  onBack,
  onReveal,
}) => {
  const [viewMode, setViewMode] = useState<AuditViewMode>('simple');
  const [subTab, setSubTab] = useState<AuditSubTab>('orphans');
  const [scanning, setScanning] = useState(false);
  const [snapshot, setSnapshot] = useState<audit.FullAuditSnapshot | null>(null);
  const [keptItems, setKeptItems] = useState<audit.AuditKeepEntry[]>([]);
  const [showKeptDrawer, setShowKeptDrawer] = useState(false);

  // Collapsible sections & expanded bundle cards in Smart Mode
  const [showConfirmedList, setShowConfirmedList] = useState(true);
  const [showReviewSection, setShowReviewSection] = useState(false);
  const [expandedBundles, setExpandedBundles] = useState<Set<string>>(new Set());

  // Tier 1 (confirmed zero-risk) pre-selected keys: `b:<id>` or `h:<id>`
  const [checkedConfirmed, setCheckedConfirmed] = useState<Set<string>>(new Set());
  // Tier 2 (uninstalled apps) unchecked by default (Option A: user checks or clicks "全选已卸载软件" / per-app button)
  const [checkedUninstalled, setCheckedUninstalled] = useState<Set<string>>(new Set());

  // Expert mode selections (100% unchecked by default)
  const [showActiveOrphans, setShowActiveOrphans] = useState(false);
  const [selectedOrphans, setSelectedOrphans] = useState<Set<string>>(new Set());
  const [selectedPersist, setSelectedPersist] = useState<Set<string>>(new Set());
  const [selectedHooks, setSelectedHooks] = useState<Set<string>>(new Set());

  // Confirm dialogs
  const [pendingSingleBundle, setPendingSingleBundle] = useState<audit.AppLeftoverBundle | null>(null);
  const [pendingBatchUninstalled, setPendingBatchUninstalled] = useState(false);
  const [singlePersistRemove, setSinglePersistRemove] = useState<audit.PersistenceItem | null>(null);
  const [orphanConfirm, setOrphanConfirm] = useState(false);
  const [persistConfirm, setPersistConfirm] = useState(false);
  const [cliToUninstall, setCliToUninstall] = useState<audit.GlobalCLITool | null>(null);
  const [cliLinkedToTrash, setCliLinkedToTrash] = useState<audit.GlobalCLITool | null>(null);

  const [hookDiffs, setHookDiffs] = useState<audit.HookDiffPreview[] | null>(null);
  const [hookBackups, setHookBackups] = useState<Record<string, string>>({});
  const [busyAction, setBusyAction] = useState(false);
  const [banner, setBanner] = useState<{ ok: boolean; text: string } | null>(null);

  const footprintLabel = (kind: string) =>
    lang === 'zh-CN' ? FOOTPRINT_KIND_ZH[kind] ?? kind : FOOTPRINT_KIND_EN[kind] ?? kind;

  const showToast = (ok: boolean, text: string) => {
    setBanner({ ok, text });
    window.setTimeout(() => setBanner(null), 4800);
  };

  const applyAuditSnapshot = (res: audit.FullAuditSnapshot) => {
    setSnapshot(res);
    setKeptItems(res.kept_items ?? []);

    const initConfirmed = new Set<string>();
    for (const b of res.bundles ?? []) {
      if (b.tier === 'confirmed') initConfirmed.add(`b:${b.id}`);
    }
    for (const h of res.hooks ?? []) {
      if (h.safe_to_clean) initConfirmed.add(`h:${h.id}`);
    }
    setCheckedConfirmed(initConfirmed);
    setCheckedUninstalled(new Set());
    setSelectedOrphans(new Set());
    setSelectedPersist(new Set());
    setSelectedHooks(new Set());
  };

  const runScan = async () => {
    setScanning(true);
    setHookDiffs(null);
    try {
      const res = await RunDeepAudit();
      applyAuditSnapshot(res);
    } catch {
      /* canceled */
    } finally {
      setScanning(false);
    }
  };

  useEffect(() => {
    void (async () => {
      try {
        const cached = await GetCachedDeepAudit();
        if (cached) {
          applyAuditSnapshot(cached);
          return;
        }
      } catch {
        /* fallback to fresh scan */
      }
      await runScan();
    })();
  }, []);

  const keptKeySet = useMemo(() => new Set(keptItems.map((k) => k.key)), [keptItems]);

  const activeBundles = useMemo(
    () => (snapshot?.bundles ?? []).filter((b) => !keptKeySet.has(b.canonical_key)),
    [snapshot, keptKeySet]
  );

  const confirmedBundles = useMemo(
    () => activeBundles.filter((b) => b.tier === 'confirmed'),
    [activeBundles]
  );
  const deadHooks = useMemo(
    () => (snapshot?.hooks ?? []).filter((h) => h.safe_to_clean),
    [snapshot]
  );
  const uninstalledBundles = useMemo(
    () => activeBundles.filter((b) => b.tier === 'uninstalled_app'),
    [activeBundles]
  );
  const reviewBundles = useMemo(
    () => activeBundles.filter((b) => b.tier === 'review'),
    [activeBundles]
  );
  const reviewPersistence = useMemo(
    () =>
      (snapshot?.persistence ?? []).filter(
        (p) => !p.safe_to_clean && (p.binary_missing || p.kind === 'hal_driver' || p.kind === 'pkg_receipt')
      ),
    [snapshot]
  );
  const reviewExternalHooks = useMemo(
    () => (snapshot?.hooks ?? []).filter((h) => !h.safe_to_clean && h.status === 'external'),
    [snapshot]
  );

  const confirmedTotalCount = confirmedBundles.length + deadHooks.length;
  const reviewTotalCount = reviewBundles.length + reviewPersistence.length + reviewExternalHooks.length;

  const confirmedSelectedSummary = useMemo(() => {
    const bundles: audit.AppLeftoverBundle[] = [];
    const hooks: audit.HookEntry[] = [];
    let bytes = 0;
    for (const b of confirmedBundles) {
      if (checkedConfirmed.has(`b:${b.id}`)) {
        bundles.push(b);
        bytes += b.total_bytes;
      }
    }
    for (const h of deadHooks) {
      if (checkedConfirmed.has(`h:${h.id}`)) {
        hooks.push(h);
      }
    }
    return { count: bundles.length + hooks.length, bytes, bundles, hooks };
  }, [confirmedBundles, deadHooks, checkedConfirmed]);

  const uninstalledSelectedSummary = useMemo(() => {
    const bundles: audit.AppLeftoverBundle[] = [];
    let bytes = 0;
    let footprints = 0;
    for (const b of uninstalledBundles) {
      if (checkedUninstalled.has(b.id)) {
        bundles.push(b);
        bytes += b.total_bytes;
        footprints += b.footprints?.length ?? 0;
      }
    }
    return { count: bundles.length, bytes, footprints, bundles };
  }, [uninstalledBundles, checkedUninstalled]);

  const toggleExpandBundle = (id: string) => {
    setExpandedBundles((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  // Tier 1: One-click passwordless cleanup of confirmed zero-risk items
  const handleOneClickConfirmed = async () => {
    if (confirmedSelectedSummary.count === 0) return;
    setBusyAction(true);
    let cleaned = 0;
    try {
      if (confirmedSelectedSummary.bundles.length > 0) {
        const res = await CleanAuditBundles(confirmedSelectedSummary.bundles);
        cleaned += res.removed_paths?.length ?? 0;
      }
      if (confirmedSelectedSummary.hooks.length > 0) {
        const res = await ApplyHookCleanup(confirmedSelectedSummary.hooks);
        cleaned += res.removed_count ?? 0;
        if (res.backups) {
          setHookBackups((prev) => ({ ...prev, ...res.backups }));
        }
      }
      showToast(
        true,
        lang === 'zh-CN'
          ? `已一键清理 ${cleaned} 处确认无用残留（全部移入废纸篓 / 自动备份，随时可恢复）`
          : `Cleaned ${cleaned} confirmed residual(s) (moved to Trash / backed up)`
      );
      await runScan();
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  // Tier 2 / Tier 3: Trash a single app bundle (all scattered footprints together!)
  const handleConfirmSingleBundle = async () => {
    const target = pendingSingleBundle;
    setPendingSingleBundle(null);
    if (!target) return;
    setBusyAction(true);
    try {
      const res = await CleanAuditBundles([target]);
      const okCount = res.removed_paths?.length ?? 0;
      const failCount = res.failed ? Object.keys(res.failed).length : 0;
      showToast(
        failCount === 0,
        lang === 'zh-CN'
          ? `已将「${target.display_name}」共 ${okCount} 处残留移入废纸篓${failCount > 0 ? `（${failCount} 处失败）` : '（可随时恢复）'}`
          : `Moved ${target.display_name} (${okCount} item(s)) to Trash`
      );
      await runScan();
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  // Tier 2: Batch Trash all checked uninstalled app bundles
  const handleConfirmBatchUninstalled = async () => {
    setPendingBatchUninstalled(false);
    if (uninstalledSelectedSummary.count === 0) return;
    setBusyAction(true);
    try {
      const res = await CleanAuditBundles(uninstalledSelectedSummary.bundles);
      const okCount = res.removed_paths?.length ?? 0;
      const failCount = res.failed ? Object.keys(res.failed).length : 0;
      showToast(
        failCount === 0,
        lang === 'zh-CN'
          ? `已整套清理 ${uninstalledSelectedSummary.count} 个已卸载软件（共 ${okCount} 处残留移入废纸篓）${failCount > 0 ? `，${failCount} 处失败` : ''}`
          : `Cleaned ${uninstalledSelectedSummary.count} uninstalled app(s) (${okCount} paths trashed)`
      );
      await runScan();
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  // Persistent "我还在用（以后忽略）" memory
  const handleKeepBundle = async (b: audit.AppLeftoverBundle) => {
    setBusyAction(true);
    try {
      const updated = await KeepAuditEntity(b.canonical_key, b.display_name);
      setKeptItems(updated ?? []);
      setCheckedUninstalled((prev) => {
        const next = new Set(prev);
        next.delete(b.id);
        return next;
      });
      setCheckedConfirmed((prev) => {
        const next = new Set(prev);
        next.delete(`b:${b.id}`);
        return next;
      });
      showToast(
        true,
        lang === 'zh-CN'
          ? `已将「${b.display_name}」记为仍在使用，后续不再提示（可在右上角「已忽略」恢复）`
          : `Marked "${b.display_name}" as in use (hidden from future scans)`
      );
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  const handleUnkeepEntity = async (entry: audit.AuditKeepEntry) => {
    setBusyAction(true);
    try {
      const updated = await UnkeepAuditEntity(entry.key);
      setKeptItems(updated ?? []);
      showToast(
        true,
        lang === 'zh-CN'
          ? `已取消忽略「${entry.display_name}」，正在刷新检测结果`
          : `Restored "${entry.display_name}" to audit`
      );
      await runScan();
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  // Expert mode derived states & handlers
  const visibleOrphans = useMemo(() => {
    const list = snapshot?.orphans ?? [];
    return showActiveOrphans ? list : list.filter((o) => o.status !== 'active');
  }, [snapshot, showActiveOrphans]);

  const orphanStats = useMemo(() => {
    let bytes = 0;
    const sizes: Record<string, number> = {};
    for (const o of snapshot?.orphans ?? []) {
      if (selectedOrphans.has(o.path)) {
        bytes += o.size_bytes;
        sizes[o.path] = o.size_bytes;
      }
    }
    return { count: selectedOrphans.size, bytes, sizes };
  }, [snapshot, selectedOrphans]);

  const persistSelectedItems = useMemo(
    () => (snapshot?.persistence ?? []).filter((p) => selectedPersist.has(p.id)),
    [snapshot, selectedPersist]
  );

  const hookSelectedItems = useMemo(
    () => (snapshot?.hooks ?? []).filter((h) => selectedHooks.has(h.id)),
    [snapshot, selectedHooks]
  );

  const handleRemoveSinglePersist = async () => {
    if (!singlePersistRemove) return;
    const target = singlePersistRemove;
    setSinglePersistRemove(null);
    setBusyAction(true);
    try {
      const res = await RemovePersistenceItems([target]);
      showToast(
        !(res.warnings && res.warnings.length > 0),
        lang === 'zh-CN'
          ? res.warnings?.length
            ? res.warnings[0]
            : `已移除 ${target.label}`
          : `Removed ${target.label}`
      );
      await runScan();
    } finally {
      setBusyAction(false);
    }
  };

  const handleTrashOrphans = async () => {
    setOrphanConfirm(false);
    setBusyAction(true);
    try {
      const res = await TrashAuditPaths(Array.from(selectedOrphans), orphanStats.sizes);
      const okCount = res.removed_paths?.length ?? 0;
      const failCount = res.failed ? Object.keys(res.failed).length : 0;
      showToast(
        failCount === 0,
        lang === 'zh-CN'
          ? `已安全移入废纸篓 ${okCount} 项${failCount > 0 ? `，${failCount} 项失败` : ''}`
          : `Moved ${okCount} item(s) to Trash${failCount > 0 ? `, ${failCount} failed` : ''}`
      );
      await runScan();
    } finally {
      setBusyAction(false);
    }
  };

  const handleRemovePersistence = async () => {
    setPersistConfirm(false);
    setBusyAction(true);
    try {
      const res = await RemovePersistenceItems(persistSelectedItems);
      showToast(
        !(res.warnings && res.warnings.length > 0),
        lang === 'zh-CN'
          ? `已处理 ${res.removed} 项持久项${res.warnings?.length ? `（${res.warnings[0]}）` : ''}`
          : `Removed ${res.removed} persistence item(s)`
      );
      await runScan();
    } finally {
      setBusyAction(false);
    }
  };

  const handlePreviewHooks = async () => {
    if (hookSelectedItems.length === 0) return;
    setBusyAction(true);
    try {
      const diffs = await PreviewHookCleanup(hookSelectedItems);
      setHookDiffs(diffs);
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  const handleApplyHooks = async () => {
    if (hookSelectedItems.length === 0) return;
    setBusyAction(true);
    try {
      const res = await ApplyHookCleanup(hookSelectedItems);
      setHookDiffs(null);
      if (res.backups) {
        setHookBackups((prev) => ({ ...prev, ...res.backups }));
      }
      showToast(
        true,
        lang === 'zh-CN'
          ? `已清理 ${res.removed_count} 条配置注入，并自动保存 .aera-bak 备份`
          : `Cleaned ${res.removed_count} hook(s) with automatic .aera-bak backups`
      );
      await runScan();
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  const handleRollbackBackup = async (orig: string, bak: string) => {
    setBusyAction(true);
    try {
      await RollbackHookBackup(orig, bak);
      setHookBackups((prev) => {
        const next = { ...prev };
        delete next[orig];
        return next;
      });
      showToast(true, lang === 'zh-CN' ? `已从备份恢复 ${shortenHome(orig, homeDir)}` : `Restored ${orig}`);
      await runScan();
    } catch (e: any) {
      showToast(false, String(e));
    } finally {
      setBusyAction(false);
    }
  };

  const handleUninstallCLI = async () => {
    if (!cliToUninstall) return;
    const target = cliToUninstall;
    setCliToUninstall(null);
    setBusyAction(true);
    try {
      await UninstallGlobalCLI(target);
      showToast(true, lang === 'zh-CN' ? `已卸载 ${target.name}` : `Uninstalled ${target.name}`);
      await runScan();
    } catch (e: any) {
      showToast(false, `${target.name}: ${String(e)}`);
    } finally {
      setBusyAction(false);
    }
  };

  const handleTrashLinkedDotdir = async () => {
    if (!cliLinkedToTrash || !cliLinkedToTrash.linked_dotdir) return;
    const target = cliLinkedToTrash;
    setCliLinkedToTrash(null);
    setBusyAction(true);
    try {
      await TrashAuditPaths([target.linked_dotdir!], { [target.linked_dotdir!]: target.linked_bytes ?? 0 });
      showToast(
        true,
        lang === 'zh-CN'
          ? `已将 ${shortenHome(target.linked_dotdir!, homeDir)} 移入废纸篓`
          : `Moved ${target.linked_dotdir} to Trash`
      );
      await runScan();
    } finally {
      setBusyAction(false);
    }
  };

  const expertTabs: Array<{ id: AuditSubTab; label: string; count: number; icon: React.ReactNode }> = [
    {
      id: 'orphans',
      label: lang === 'zh-CN' ? '点目录与空壳' : 'Orphans & Dotdirs',
      count: (snapshot?.orphans ?? []).filter((o) => o.status !== 'active').length,
      icon: <FolderOpen className="h-3.5 w-3.5" />,
    },
    {
      id: 'persistence',
      label: lang === 'zh-CN' ? '自启与驱动' : 'Launchd & Drivers',
      count: snapshot?.persistence?.length ?? 0,
      icon: <Cpu className="h-3.5 w-3.5" />,
    },
    {
      id: 'hooks',
      label: lang === 'zh-CN' ? 'AI 钩子与配置' : 'AI Hooks & RC',
      count: snapshot?.hooks?.length ?? 0,
      icon: <Code2 className="h-3.5 w-3.5" />,
    },
    {
      id: 'cli',
      label: lang === 'zh-CN' ? '全局 CLI' : 'Global CLIs',
      count: snapshot?.global_clis?.length ?? 0,
      icon: <Terminal className="h-3.5 w-3.5" />,
    },
  ];

  const orphanStatusBadge = (o: audit.OrphanCandidate) => {
    if (o.safe_to_clean) {
      return { label: lang === 'zh-CN' ? '建议清理' : 'Recommended', color: 'var(--status-ok)', bg: 'var(--status-ok-bg)' };
    }
    if (o.status === 'sibling') {
      return { label: lang === 'zh-CN' ? '兄弟版共存' : 'Sibling', color: 'var(--status-warn)', bg: 'var(--status-warn-bg)' };
    }
    if (o.status === 'empty') {
      return { label: lang === 'zh-CN' ? '空目录' : 'Empty', color: 'var(--status-ok)', bg: 'var(--status-ok-bg)' };
    }
    if (o.status === 'orphaned') {
      if (o.advice?.includes('已卸载软件残留')) {
        return { label: lang === 'zh-CN' ? '已卸载 · 建议清理' : 'Uninstalled', color: 'var(--status-ok)', bg: 'var(--status-ok-bg)' };
      }
      if (o.advice?.includes('近 7 天') || o.advice?.includes('bin/') || o.advice?.includes('.sock')) {
        return { label: lang === 'zh-CN' ? '疑似活跃 · 谨慎' : 'Likely Active', color: 'var(--status-danger)', bg: 'var(--status-danger-bg)' };
      }
      return { label: lang === 'zh-CN' ? '按需核对' : 'Review', color: 'var(--status-warn)', bg: 'var(--status-warn-bg)' };
    }
    return { label: lang === 'zh-CN' ? '活跃 · 不建议删' : 'Active', color: 'var(--text-muted)', bg: 'var(--bg-subtle)' };
  };

  const renderFootprintsList = (b: audit.AppLeftoverBundle) => (
    <div
      className="mt-2.5 space-y-1.5 rounded-2xl p-2.5"
      style={{ background: 'rgba(13, 18, 32, 0.42)', border: '1px solid var(--border-hairline)' }}
    >
      {(b.footprints ?? []).map((fp) => (
        <div key={fp.path} className="flex items-center justify-between gap-2 text-[11px]">
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <span
              className="shrink-0 rounded-md px-1.5 py-0.5 text-[9.5px] font-medium"
              style={{ background: 'rgba(244, 246, 250, 0.08)', color: 'var(--text-secondary)' }}
            >
              {footprintLabel(fp.kind)}
            </span>
            <span className="truncate font-mono text-[10.5px] text-[#F4F6FA]/80" title={fp.path}>
              {shortenHome(fp.path, homeDir)}
              {fp.executable ? ` → ${shortenHome(fp.executable, homeDir)}` : ''}
            </span>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            <span className="tabular-nums text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
              {fp.size_bytes > 0 ? formatBytes(fp.size_bytes) : '0 B'}
            </span>
            <button
              type="button"
              onClick={() => onReveal(fp.path)}
              title={dict.space.reveal}
              className="cursor-pointer rounded p-0.5 opacity-60 transition hover:opacity-100"
              style={{ color: 'var(--text-secondary)' }}
            >
              <FolderOpen className="h-3 w-3" />
            </button>
          </div>
        </div>
      ))}
    </div>
  );

  const allUninstalledSelected =
    uninstalledBundles.length > 0 && uninstalledSelectedSummary.count === uninstalledBundles.length;

  return (
    <div className="mx-auto flex h-full w-full max-w-[1160px] flex-col gap-3">
      {/* Top Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-center gap-2.5">
          {onBack && (
            <button
              type="button"
              onClick={onBack}
              className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              {dict.nav.back}
            </button>
          )}
          <span className="aera-legible text-sm font-semibold">
            {lang === 'zh-CN' ? 'AI 工具残留审计' : 'AI Residual Audit'}
          </span>

          <div
            role="tablist"
            aria-label={lang === 'zh-CN' ? '深度审计模式' : 'Deep audit mode'}
            className="aera-pill-bar flex items-center rounded-full p-0.5 text-xs"
          >
            <button
              type="button"
              role="tab"
              aria-selected={viewMode === 'simple'}
              onClick={() => setViewMode('simple')}
              className="flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 font-medium transition"
              style={{
                background: viewMode === 'simple' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                color: viewMode === 'simple' ? 'var(--text-primary)' : 'var(--text-secondary)',
              }}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {lang === 'zh-CN' ? '智能清理' : 'Smart Cleanup'}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={viewMode === 'expert'}
              onClick={() => setViewMode('expert')}
              className="flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1 font-medium transition"
              style={{
                background: viewMode === 'expert' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                color: viewMode === 'expert' ? 'var(--text-primary)' : 'var(--text-secondary)',
              }}
            >
              <SlidersHorizontal className="h-3.5 w-3.5" />
              {lang === 'zh-CN' ? '专家明细' : 'Expert View'}
            </button>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {keptItems.length > 0 && (
            <button
              type="button"
              onClick={() => setShowKeptDrawer((v) => !v)}
              className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-medium"
              style={{
                borderColor: showKeptDrawer ? 'rgba(244, 246, 250, 0.35)' : undefined,
              }}
            >
              <EyeOff className="h-3.5 w-3.5" />
              {lang === 'zh-CN' ? `已忽略 (${keptItems.length})` : `Ignored (${keptItems.length})`}
            </button>
          )}
          <button
            type="button"
            disabled={scanning || busyAction}
            onClick={() => void runScan()}
            className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium disabled:opacity-45"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${scanning ? 'animate-spin' : ''}`} />
            {lang === 'zh-CN' ? '重新扫描' : 'Rescan'}
          </button>
        </div>
      </div>

      {/* Feedback Banner */}
      {banner && (
        <div
          className="flex items-center gap-2 rounded-2xl px-4 py-2 text-xs font-medium"
          style={{
            background: banner.ok ? 'var(--status-ok-bg)' : 'var(--status-danger-bg)',
            color: banner.ok ? 'var(--status-ok)' : 'var(--status-danger)',
          }}
        >
          {banner.ok ? <Check className="h-3.5 w-3.5 shrink-0" /> : <AlertTriangle className="h-3.5 w-3.5 shrink-0" />}
          <span className="truncate">{banner.text}</span>
        </div>
      )}

      {/* Ignored ("Still in Use") Drawer */}
      {showKeptDrawer && keptItems.length > 0 && (
        <div className="aera-card flex flex-col gap-2 rounded-2xl px-4 py-3 text-xs">
          <div className="flex items-center justify-between">
            <span className="font-semibold text-[#F4F6FA]">
              {lang === 'zh-CN' ? '已标记「我还在用」的项目（自动跳过扫描）' : 'Marked as "Still in Use" (Ignored)'}
            </span>
            <button
              type="button"
              onClick={() => setShowKeptDrawer(false)}
              className="cursor-pointer rounded p-1 hover:bg-[var(--bg-subtle)]"
              style={{ color: 'var(--text-muted)' }}
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
          <div className="flex flex-wrap gap-2">
            {keptItems.map((item) => (
              <div
                key={item.key}
                className="flex items-center gap-2 rounded-full px-3 py-1"
                style={{ background: 'rgba(244, 246, 250, 0.08)', border: '1px solid var(--border-hairline)' }}
              >
                <span className="font-medium text-[#F4F6FA]">{item.display_name}</span>
                <button
                  type="button"
                  disabled={busyAction}
                  onClick={() => void handleUnkeepEntity(item)}
                  className="cursor-pointer text-[11px] hover:underline"
                  style={{ color: 'var(--status-warn)' }}
                >
                  {lang === 'zh-CN' ? '恢复检测' : 'Restore'}
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Hook Config Rollback Bar */}
      {Object.keys(hookBackups).length > 0 && (
        <div className="aera-card flex flex-wrap items-center justify-between gap-2 rounded-2xl px-4 py-2.5 text-xs">
          <span style={{ color: 'var(--text-secondary)' }}>
            {lang === 'zh-CN' ? '配置修改已自动备份，随时可一键恢复：' : 'Automatic .aera-bak backups available:'}
          </span>
          <div className="flex flex-wrap gap-2">
            {Object.entries(hookBackups).map(([orig, bak]) => (
              <button
                key={orig}
                type="button"
                disabled={busyAction}
                onClick={() => void handleRollbackBackup(orig, bak)}
                className="aera-btn-secondary flex cursor-pointer items-center gap-1 rounded-full px-3 py-1 font-medium hover:bg-[var(--bg-hover)]"
              >
                <RotateCcw className="h-3 w-3" />
                {lang === 'zh-CN' ? '恢复 ' : 'Restore '}
                {shortenHome(orig, homeDir)}
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Loading Stage */}
      {scanning ? (
        <div className="aera-card flex flex-1 flex-col items-center justify-center rounded-3xl p-8 text-center">
          <MascotStage state="scanning" weather={weather} healthScore={healthScore} medium />
          <div className="mt-3 text-sm font-semibold text-[#F4F6FA]">
            {lang === 'zh-CN' ? '正在按应用聚合排查卸载残留、自启项与配置...' : 'Grouping uninstalled app leftovers & launch agents...'}
          </div>
        </div>
      ) : viewMode === 'simple' ? (
        /* ==================== SMART MODE: 3-TIER APP-CENTRIC BUNDLES ==================== */
        <div className="aera-scroll flex-1 space-y-3.5 overflow-y-auto pr-1 pb-2">
          {/* TIER 1: Confirmed Zero-Risk 1-Click Cleanup */}
          <section className="aera-card overflow-hidden rounded-3xl">
            <div className="flex flex-wrap items-center justify-between gap-4 p-5">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <ShieldCheck className="h-4 w-4 shrink-0" style={{ color: 'var(--status-ok)' }} />
                  <span className="text-sm font-semibold text-[#F4F6FA]">
                    {confirmedTotalCount > 0
                      ? lang === 'zh-CN'
                        ? `确认无用残留 · ${confirmedTotalCount} 项可直接一键清理`
                        : `${confirmedTotalCount} confirmed zero-risk residual(s)`
                      : lang === 'zh-CN'
                        ? '确认无用项已清空（无失效自启与空壳）'
                        : 'No confirmed empty shells or broken launch agents'}
                  </span>
                  {confirmedTotalCount > 0 && (
                    <span
                      className="rounded-full px-2 py-0.5 text-[10.5px] font-medium"
                      style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                    >
                      {lang === 'zh-CN' ? '默认勾选 · 免密可恢复' : 'Safe · Passwordless'}
                    </span>
                  )}
                </div>
                <div className="mt-1 text-xs" style={{ color: 'var(--text-secondary)' }}>
                  {lang === 'zh-CN'
                    ? '仅含确认 0 文件空壳、目标程序已删的用户自启项及确证死钩子；全部移入废纸篓或自动备份，绝不碰钥匙串与云盘。'
                    : 'Only 0-file empty folders, dead user LaunchAgents & verified missing hook paths; everything moves to Trash or backs up automatically.'}
                </div>
              </div>

              {confirmedTotalCount > 0 && (
                <button
                  type="button"
                  disabled={confirmedSelectedSummary.count === 0 || busyAction}
                  onClick={() => void handleOneClickConfirmed()}
                  className="aera-btn-primary shrink-0 cursor-pointer rounded-full px-5 py-2.5 text-xs font-semibold tabular-nums transition hover:opacity-90 disabled:opacity-35"
                >
                  {lang === 'zh-CN'
                    ? `一键清理确认项（${confirmedSelectedSummary.count} 项${confirmedSelectedSummary.bytes > 0 ? ' · ' + formatBytes(confirmedSelectedSummary.bytes) : ''}）`
                    : `1-Click Clean (${confirmedSelectedSummary.count})`}
                </button>
              )}
            </div>

            {confirmedTotalCount > 0 && (
              <div className="border-t" style={{ borderColor: 'var(--border-hairline)' }}>
                <button
                  type="button"
                  onClick={() => setShowConfirmedList((v) => !v)}
                  className="flex w-full cursor-pointer items-center justify-between px-5 py-2 text-[11.5px] font-medium hover:bg-[var(--bg-subtle)]"
                  style={{ color: 'var(--text-secondary)' }}
                >
                  <span>{lang === 'zh-CN' ? '展开/收起具体项目' : 'Toggle confirmed items'}</span>
                  {showConfirmedList ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                </button>

                {showConfirmedList && (
                  <div className="divide-y border-t" style={{ borderColor: 'var(--border-hairline)' }}>
                    {confirmedBundles.map((b) => {
                      const key = `b:${b.id}`;
                      const isExpanded = expandedBundles.has(b.id);
                      return (
                        <div key={b.id} className="px-5 py-3 text-xs hover:bg-[var(--bg-subtle)]" style={{ borderColor: 'var(--border-hairline)' }}>
                          <div className="flex items-start justify-between gap-3">
                            <div className="flex min-w-0 flex-1 items-start gap-3">
                              <input
                                type="checkbox"
                                checked={checkedConfirmed.has(key)}
                                onChange={() =>
                                  setCheckedConfirmed((prev) => {
                                    const next = new Set(prev);
                                    if (next.has(key)) next.delete(key);
                                    else next.add(key);
                                    return next;
                                  })
                                }
                                className="mt-0.5 h-3.5 w-3.5 shrink-0 cursor-pointer"
                              />
                              <div className="min-w-0 flex-1">
                                <div className="flex flex-wrap items-center gap-2">
                                  <span className="font-semibold text-[#F4F6FA]">{b.display_name}</span>
                                  <span
                                    className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                                    style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                                  >
                                    {b.summary_badge}
                                  </span>
                                  <span className="text-[10.5px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                                    {b.footprints.length} {lang === 'zh-CN' ? '处足迹' : 'paths'}
                                    {b.total_bytes > 0 ? ` · ${formatBytes(b.total_bytes)}` : ''}
                                  </span>
                                </div>
                                <div className="mt-0.5 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                                  {b.advice}
                                </div>
                                {!isExpanded && b.footprints[0] && (
                                  <div className="mt-0.5 truncate font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                    {shortenHome(b.footprints[0].path, homeDir)}
                                    {b.footprints.length > 1 ? ` 等 ${b.footprints.length} 处` : ''}
                                  </div>
                                )}
                                {isExpanded && renderFootprintsList(b)}
                              </div>
                            </div>

                            <div className="flex shrink-0 items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => toggleExpandBundle(b.id)}
                                className="aera-btn-secondary cursor-pointer rounded-full px-2.5 py-1 text-[10.5px]"
                              >
                                {isExpanded ? (lang === 'zh-CN' ? '收起' : 'Hide') : (lang === 'zh-CN' ? '路径' : 'Paths')}
                              </button>
                              <button
                                type="button"
                                disabled={busyAction}
                                onClick={() => void handleKeepBundle(b)}
                                className="aera-btn-secondary cursor-pointer rounded-full px-2.5 py-1 text-[10.5px] opacity-75 hover:opacity-100"
                              >
                                {lang === 'zh-CN' ? '我还在用' : 'Keep'}
                              </button>
                            </div>
                          </div>
                        </div>
                      );
                    })}

                    {deadHooks.map((h) => {
                      const key = `h:${h.id}`;
                      return (
                        <label
                          key={h.id}
                          className="flex cursor-pointer items-start justify-between gap-3 px-5 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                          style={{ borderColor: 'var(--border-hairline)' }}
                        >
                          <div className="flex min-w-0 flex-1 items-start gap-3">
                            <input
                              type="checkbox"
                              checked={checkedConfirmed.has(key)}
                              onChange={() =>
                                setCheckedConfirmed((prev) => {
                                  const next = new Set(prev);
                                  if (next.has(key)) next.delete(key);
                                  else next.add(key);
                                  return next;
                                })
                              }
                              className="mt-0.5 h-3.5 w-3.5 shrink-0 cursor-pointer"
                            />
                            <div className="min-w-0 flex-1">
                              <div className="flex flex-wrap items-center gap-2">
                                <span className="font-semibold text-[#F4F6FA]">
                                  {h.tool} · {h.section}
                                </span>
                                <span
                                  className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                                  style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                                >
                                  {lang === 'zh-CN' ? '死钩子 · 建议清理' : 'Dead Hook'}
                                </span>
                              </div>
                              <div className="mt-0.5 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                                {h.reason}
                              </div>
                              <div className="mt-0.5 truncate font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                {shortenHome(h.source_file, homeDir)} · {h.command}
                              </div>
                            </div>
                          </div>
                        </label>
                      );
                    })}
                  </div>
                )}
              </div>
            )}
          </section>

          {/* TIER 2: Uninstalled Apps Grouped by Product (e.g. Qoder, Obsidian, Manus, TMeet, Hatch) */}
          <section className="aera-card overflow-hidden rounded-3xl">
            <div
              className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4"
              style={{ borderColor: 'var(--border-hairline)' }}
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Package className="h-4 w-4 shrink-0" style={{ color: 'var(--status-ok)' }} />
                  <span className="text-sm font-semibold text-[#F4F6FA]">
                    {lang === 'zh-CN'
                      ? `疑似已卸载软件残留 · ${uninstalledBundles.length} 个应用`
                      : `Uninstalled App Leftovers · ${uninstalledBundles.length}`}
                  </span>
                  {uninstalledBundles.length > 0 && (
                    <span
                      className="rounded-full px-2 py-0.5 text-[10.5px] font-medium"
                      style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                    >
                      {lang === 'zh-CN' ? '已按应用聚合 · 建议确认清理' : 'Grouped by App'}
                    </span>
                  )}
                </div>
                <div className="mt-1 text-xs" style={{ color: 'var(--text-secondary)' }}>
                  {lang === 'zh-CN'
                    ? '本机已检测不到这些应用的桌面端或命令行，同一应用的点目录、Application Support 与偏好设置已打包在一起，认得不要的直接整套移入废纸篓即可。'
                    : 'Not installed on this Mac. Scattered dotdirs, Application Support & Preferences are bundled per app for 1-click Trash.'}
                </div>
              </div>

              {uninstalledBundles.length > 0 && (
                <div className="flex shrink-0 flex-wrap items-center gap-2">
                  <button
                    type="button"
                    onClick={() =>
                      setCheckedUninstalled(
                        allUninstalledSelected ? new Set() : new Set(uninstalledBundles.map((b) => b.id))
                      )
                    }
                    className="aera-btn-secondary cursor-pointer rounded-full px-3.5 py-1.5 text-xs font-medium"
                  >
                    {allUninstalledSelected
                      ? lang === 'zh-CN'
                        ? '取消全选'
                        : 'Clear'
                      : lang === 'zh-CN'
                        ? '全选已卸载软件'
                        : 'Select All'}
                  </button>
                  {uninstalledSelectedSummary.count > 0 && (
                    <button
                      type="button"
                      disabled={busyAction}
                      onClick={() => setPendingBatchUninstalled(true)}
                      className="aera-btn-primary cursor-pointer rounded-full px-4 py-1.5 text-xs font-semibold tabular-nums transition hover:opacity-90 disabled:opacity-35"
                    >
                      {lang === 'zh-CN'
                        ? `批量整套移入废纸篓（${uninstalledSelectedSummary.count} 个应用 · ${formatBytes(uninstalledSelectedSummary.bytes)}）`
                        : `Trash Selected (${uninstalledSelectedSummary.count})`}
                    </button>
                  )}
                </div>
              )}
            </div>

            {uninstalledBundles.length === 0 ? (
              <div className="p-8 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
                {lang === 'zh-CN' ? '未发现明显的已卸载软件残留，很干净。' : 'No uninstalled app leftovers detected.'}
              </div>
            ) : (
              <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                {uninstalledBundles.map((b) => {
                  const isChecked = checkedUninstalled.has(b.id);
                  const isExpanded = expandedBundles.has(b.id);
                  const isSibling = Boolean(b.sibling_note);
                  return (
                    <div
                      key={b.id}
                      className="px-5 py-3.5 text-xs transition-colors hover:bg-[var(--bg-subtle)]"
                      style={{ borderColor: 'var(--border-hairline)' }}
                    >
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="flex min-w-0 flex-1 items-start gap-3">
                          <input
                            type="checkbox"
                            checked={isChecked}
                            onChange={() =>
                              setCheckedUninstalled((prev) => {
                                const next = new Set(prev);
                                if (next.has(b.id)) next.delete(b.id);
                                else next.add(b.id);
                                return next;
                              })
                            }
                            aria-label={b.display_name}
                            className="mt-0.5 h-3.5 w-3.5 shrink-0 cursor-pointer"
                          />

                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <button
                                type="button"
                                onClick={() => toggleExpandBundle(b.id)}
                                className="flex cursor-pointer items-center gap-1 text-left font-semibold text-[#F4F6FA] hover:underline"
                              >
                                {isExpanded ? (
                                  <ChevronDown className="h-3.5 w-3.5 shrink-0 opacity-70" />
                                ) : (
                                  <ChevronRight className="h-3.5 w-3.5 shrink-0 opacity-70" />
                                )}
                                <span>{b.display_name}</span>
                              </button>

                              <span
                                className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                                style={{
                                  background: isSibling ? 'var(--status-warn-bg)' : 'var(--status-ok-bg)',
                                  color: isSibling ? 'var(--status-warn)' : 'var(--status-ok)',
                                }}
                              >
                                {b.summary_badge}
                              </span>

                              <span className="text-[11px] font-semibold tabular-nums text-[#F4F6FA]/85">
                                {b.footprints.length} {lang === 'zh-CN' ? '处残留' : 'items'} · {formatBytes(b.total_bytes)}
                              </span>

                              {b.latest_mod_time && (
                                <span className="text-[10.5px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                                  {b.latest_mod_time}
                                </span>
                              )}
                            </div>

                            {/* Concise evidence pills */}
                            {b.evidence_tags && b.evidence_tags.length > 0 && (
                              <div className="mt-1.5 flex flex-wrap gap-1.5">
                                {b.evidence_tags.map((tag) => (
                                  <span
                                    key={tag}
                                    className="rounded-md px-1.5 py-0.5 text-[10px]"
                                    style={{ background: 'rgba(244, 246, 250, 0.06)', color: 'var(--text-secondary)' }}
                                  >
                                    {tag}
                                  </span>
                                ))}
                              </div>
                            )}

                            <div className="mt-1 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                              {b.advice}
                            </div>

                            {isExpanded && renderFootprintsList(b)}
                          </div>
                        </div>

                        <div className="flex shrink-0 items-center gap-1.5">
                          <button
                            type="button"
                            disabled={busyAction}
                            onClick={() => void handleKeepBundle(b)}
                            className="aera-btn-secondary cursor-pointer rounded-full px-2.5 py-1 text-[11px] opacity-80 hover:opacity-100"
                          >
                            {lang === 'zh-CN' ? '我还在用' : 'Still in Use'}
                          </button>
                          <button
                            type="button"
                            disabled={busyAction}
                            onClick={() => setPendingSingleBundle(b)}
                            className="aera-btn-secondary cursor-pointer rounded-full px-3 py-1 text-[11px] font-medium hover:bg-[var(--status-danger-bg)] hover:text-[#F08A8A]"
                          >
                            {lang === 'zh-CN' ? '整套移入废纸篓' : 'Trash Bundle'}
                          </button>
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          {/* TIER 3: Unknown / Likely Active Tools & System Items (Collapsed by default so beginners aren't overwhelmed) */}
          <section className="aera-card overflow-hidden rounded-3xl">
            <button
              type="button"
              onClick={() => setShowReviewSection((v) => !v)}
              className="flex w-full cursor-pointer items-center justify-between gap-3 px-5 py-3.5 text-left hover:bg-[var(--bg-subtle)]"
            >
              <div>
                <div className="flex flex-wrap items-center gap-2 text-xs font-semibold text-[#F4F6FA]">
                  <span>
                    {lang === 'zh-CN'
                      ? `未知小工具与谨慎核对项 · ${reviewTotalCount}`
                      : `Unknown Tools & Caution Items · ${reviewTotalCount}`}
                  </span>
                  <span
                    className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                    style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                  >
                    {lang === 'zh-CN' ? '建议保留或点「我还在用」' : 'Review Carefully'}
                  </span>
                </div>
                <div className="mt-0.5 text-[11px]" style={{ color: 'var(--text-muted)' }}>
                  {lang === 'zh-CN'
                    ? '包含自带 bin/、.sock 套接字或近期活跃写入的独立小工具、系统驱动与安装收据，默认收起避免打扰。'
                    : 'Self-contained CLI dirs, socket bridges, recent dotfiles, HAL drivers & receipts; collapsed by default.'}
                </div>
              </div>
              <div className="flex shrink-0 items-center gap-2 text-xs" style={{ color: 'var(--text-secondary)' }}>
                <span>{showReviewSection ? (lang === 'zh-CN' ? '收起' : 'Hide') : (lang === 'zh-CN' ? '展开查看' : 'Expand')}</span>
                {showReviewSection ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
              </div>
            </button>

            {showReviewSection && (
              <div className="divide-y border-t" style={{ borderColor: 'var(--border-hairline)' }}>
                {reviewTotalCount === 0 ? (
                  <div className="p-6 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
                    {lang === 'zh-CN' ? '暂无未知小工具或特殊系统项。' : 'No unknown tools or caution items.'}
                  </div>
                ) : (
                  <>
                    {reviewBundles.map((b) => {
                      const isExpanded = expandedBundles.has(b.id);
                      const isStrongKeep =
                        b.summary_badge.includes('自有程序') || b.summary_badge.includes('套接字');
                      return (
                        <div
                          key={b.id}
                          className="px-5 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                          style={{ borderColor: 'var(--border-hairline)' }}
                        >
                          <div className="flex flex-wrap items-start justify-between gap-3">
                            <div className="min-w-0 flex-1">
                              <div className="flex flex-wrap items-center gap-2">
                                <button
                                  type="button"
                                  onClick={() => toggleExpandBundle(b.id)}
                                  className="flex cursor-pointer items-center gap-1 font-semibold text-[#F4F6FA] hover:underline"
                                >
                                  {isExpanded ? (
                                    <ChevronDown className="h-3.5 w-3.5 opacity-70" />
                                  ) : (
                                    <ChevronRight className="h-3.5 w-3.5 opacity-70" />
                                  )}
                                  <span>{b.display_name}</span>
                                </button>
                                <span
                                  className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                                  style={{
                                    background: isStrongKeep ? 'var(--status-danger-bg)' : 'var(--status-warn-bg)',
                                    color: isStrongKeep ? 'var(--status-danger)' : 'var(--status-warn)',
                                  }}
                                >
                                  {b.summary_badge}
                                </span>
                                <span className="text-[10.5px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                                  {formatBytes(b.total_bytes)} · {b.file_count} {lang === 'zh-CN' ? '文件' : 'files'}
                                  {b.latest_mod_time ? ` · ${b.latest_mod_time}` : ''}
                                </span>
                              </div>
                              <div className="mt-1 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                                {b.advice}
                              </div>
                              {!isExpanded && b.footprints[0] && (
                                <div className="mt-0.5 truncate font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                  {shortenHome(b.footprints[0].path, homeDir)}
                                  {b.top_children && b.top_children.length > 0
                                    ? ` · 内含: ${b.top_children.slice(0, 3).join(', ')}`
                                    : ''}
                                </div>
                              )}
                              {isExpanded && renderFootprintsList(b)}
                            </div>

                            <div className="flex shrink-0 items-center gap-1.5">
                              <button
                                type="button"
                                disabled={busyAction}
                                onClick={() => void handleKeepBundle(b)}
                                className="aera-btn-secondary cursor-pointer rounded-full px-2.5 py-1 text-[11px] font-medium"
                              >
                                {lang === 'zh-CN' ? '我还在用' : 'Still in Use'}
                              </button>
                              <button
                                type="button"
                                disabled={busyAction}
                                onClick={() => setPendingSingleBundle(b)}
                                className="aera-btn-secondary cursor-pointer rounded-full px-2.5 py-1 text-[11px] hover:bg-[var(--status-danger-bg)] hover:text-[#F08A8A]"
                              >
                                {dict.space.trash}
                              </button>
                            </div>
                          </div>
                        </div>
                      );
                    })}

                    {reviewPersistence.map((p) => (
                      <div
                        key={p.id}
                        className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                        style={{ borderColor: 'var(--border-hairline)' }}
                      >
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-semibold text-[#F4F6FA]">{p.label}</span>
                            <span
                              className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                              style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                            >
                              {p.kind === 'hal_driver'
                                ? '第三方虚拟声卡'
                                : p.kind === 'pkg_receipt'
                                  ? '残留安装收据'
                                  : '系统级失效自启'}
                            </span>
                            {p.requires_sudo && (
                              <span className="inline-flex items-center gap-0.5 text-[10px]" style={{ color: 'var(--status-warn)' }}>
                                <Lock className="h-2.5 w-2.5" />
                                {dict.apps.optSudoTag}
                              </span>
                            )}
                          </div>
                          <div className="mt-1 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                            {p.risk_note}
                          </div>
                        </div>
                        <button
                          type="button"
                          disabled={busyAction}
                          onClick={() => setSinglePersistRemove(p)}
                          className="aera-btn-secondary shrink-0 cursor-pointer rounded-full px-3 py-1 text-[11px] font-medium hover:bg-[var(--status-danger-bg)] hover:text-[#F08A8A]"
                        >
                          {lang === 'zh-CN' ? '移除' : 'Remove'}
                        </button>
                      </div>
                    ))}

                    {reviewExternalHooks.map((h) => (
                      <div
                        key={h.id}
                        className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                        style={{ borderColor: 'var(--border-hairline)' }}
                      >
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-semibold text-[#F4F6FA]">
                              {h.tool} · {h.section}
                            </span>
                            <span
                              className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                              style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                            >
                              {lang === 'zh-CN' ? '外部工具注入 · 建议核对' : 'External Injection'}
                            </span>
                          </div>
                          <div className="mt-0.5 truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                            {h.command}
                          </div>
                        </div>
                        <button
                          type="button"
                          onClick={() => {
                            setViewMode('expert');
                            setSubTab('hooks');
                            setSelectedHooks(new Set([h.id]));
                          }}
                          className="aera-btn-secondary shrink-0 cursor-pointer rounded-full px-3 py-1 text-[11px] font-medium"
                        >
                          {lang === 'zh-CN' ? '去对比 Diff' : 'Inspect Diff'}
                        </button>
                      </div>
                    ))}
                  </>
                )}
              </div>
            )}
          </section>
        </div>
      ) : (
        /* ==================== EXPERT VIEW: ALL 4 FULL AUDIT TABS ==================== */
        <>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="aera-pill-bar flex flex-wrap items-center gap-0.5 rounded-full p-0.5 text-xs">
              {expertTabs.map((t) => {
                const active = subTab === t.id;
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => setSubTab(t.id)}
                    className="flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1 font-medium transition"
                    style={{
                      background: active ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                      color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                    }}
                  >
                    {t.icon}
                    <span>{t.label}</span>
                    <span className="rounded-full px-1.5 text-[10px] tabular-nums" style={{ background: 'rgba(244,246,250,0.08)' }}>
                      {t.count}
                    </span>
                  </button>
                );
              })}
            </div>

            {subTab === 'orphans' && (
              <div className="flex items-center gap-2">
                <label className="flex cursor-pointer items-center gap-1.5 text-xs" style={{ color: 'var(--text-secondary)' }}>
                  <input
                    type="checkbox"
                    checked={showActiveOrphans}
                    onChange={(e) => setShowActiveOrphans(e.target.checked)}
                    className="h-3.5 w-3.5 cursor-pointer"
                  />
                  {lang === 'zh-CN' ? '显示活跃目录' : 'Show active'}
                </label>
                <button
                  type="button"
                  disabled={orphanStats.count === 0 || busyAction}
                  onClick={() => setOrphanConfirm(true)}
                  className="aera-btn-primary cursor-pointer rounded-full px-4 py-1.5 text-xs font-semibold tabular-nums disabled:opacity-35"
                >
                  {dict.space.trash}（{orphanStats.count} · {formatBytes(orphanStats.bytes)}）
                </button>
              </div>
            )}

            {subTab === 'persistence' && (
              <button
                type="button"
                disabled={persistSelectedItems.length === 0 || busyAction}
                onClick={() => setPersistConfirm(true)}
                className="aera-btn-primary cursor-pointer rounded-full px-4 py-1.5 text-xs font-semibold tabular-nums disabled:opacity-35"
              >
                {lang === 'zh-CN' ? '移除所选持久项' : 'Remove Selected'}（{persistSelectedItems.length}）
              </button>
            )}

            {subTab === 'hooks' && (
              <button
                type="button"
                disabled={hookSelectedItems.length === 0 || busyAction}
                onClick={() => void handlePreviewHooks()}
                className="aera-btn-primary cursor-pointer rounded-full px-4 py-1.5 text-xs font-semibold tabular-nums disabled:opacity-35"
              >
                {lang === 'zh-CN' ? '预览 Diff 并清理' : 'Preview Diff'}（{hookSelectedItems.length}）
              </button>
            )}
          </div>

          <div className="aera-card aera-scroll min-h-0 flex-1 overflow-y-auto rounded-3xl">
            {subTab === 'orphans' &&
              (visibleOrphans.length === 0 ? (
                <div className="p-10 text-center text-xs" style={{ color: 'var(--status-ok)' }}>
                  {lang === 'zh-CN' ? '未发现明显的无主点目录或空壳 Application Support 目录' : 'No orphan dotdirs or empty shells detected'}
                </div>
              ) : (
                <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                  {visibleOrphans.map((o) => {
                    const badge = orphanStatusBadge(o);
                    return (
                      <label
                        key={o.id}
                        className="group flex cursor-pointer items-start justify-between gap-3 px-4 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                        style={{ borderColor: 'var(--border-hairline)' }}
                      >
                        <div className="flex min-w-0 flex-1 items-start gap-3">
                          <input
                            type="checkbox"
                            checked={selectedOrphans.has(o.path)}
                            onChange={() =>
                              setSelectedOrphans((prev) => {
                                const next = new Set(prev);
                                if (next.has(o.path)) next.delete(o.path);
                                else next.add(o.path);
                                return next;
                              })
                            }
                            className="mt-0.5 h-3.5 w-3.5 shrink-0 cursor-pointer"
                          />
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-semibold text-[#F4F6FA]">{o.name}</span>
                              <span
                                className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                                style={{ background: badge.bg, color: badge.color }}
                              >
                                {badge.label}
                              </span>
                              <span className="text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                                {o.file_count} {lang === 'zh-CN' ? '文件' : 'files'} · {o.mod_time}
                              </span>
                            </div>
                            <div className="mt-0.5 truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                              {shortenHome(o.path, homeDir)}
                            </div>
                            <div className="mt-1 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                              {o.advice}
                              {o.top_children && o.top_children.length > 0 && (
                                <span className="ml-2 font-mono text-[10px]" style={{ color: 'var(--text-muted)' }}>
                                  [{o.top_children.join(', ')}]
                                </span>
                              )}
                            </div>
                          </div>
                        </div>

                        <div className="flex shrink-0 items-center gap-2">
                          <button
                            type="button"
                            onClick={(e) => {
                              e.preventDefault();
                              onReveal(o.path);
                            }}
                            className="cursor-pointer rounded p-1 opacity-45 transition group-hover:opacity-100"
                            style={{ color: 'var(--text-secondary)' }}
                          >
                            <FolderOpen className="h-3.5 w-3.5" />
                          </button>
                          <span className="w-20 text-right font-semibold tabular-nums text-[#F4F6FA]">
                            {formatBytes(o.size_bytes)}
                          </span>
                        </div>
                      </label>
                    );
                  })}
                </div>
              ))}

            {subTab === 'persistence' &&
              ((snapshot?.persistence ?? []).length === 0 ? (
                <div className="p-10 text-center text-xs" style={{ color: 'var(--status-ok)' }}>
                  {lang === 'zh-CN' ? '未发现第三方自启项、虚拟声卡或孤儿收据' : 'No third-party persistence items found'}
                </div>
              ) : (
                <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                  {(snapshot?.persistence ?? []).map((p) => (
                    <label
                      key={p.id}
                      className="group flex cursor-pointer items-start justify-between gap-3 px-4 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                      style={{ borderColor: 'var(--border-hairline)' }}
                    >
                      <div className="flex min-w-0 flex-1 items-start gap-3">
                        <input
                          type="checkbox"
                          checked={selectedPersist.has(p.id)}
                          onChange={() =>
                            setSelectedPersist((prev) => {
                              const next = new Set(prev);
                              if (next.has(p.id)) next.delete(p.id);
                              else next.add(p.id);
                              return next;
                            })
                          }
                          className="mt-0.5 h-3.5 w-3.5 shrink-0 cursor-pointer"
                        />
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-semibold text-[#F4F6FA]">{p.label}</span>
                            {p.binary_missing && (
                              <span
                                className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                                style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                              >
                                {lang === 'zh-CN' ? '建议清理 · 程序已删' : 'Recommended · Missing Binary'}
                              </span>
                            )}
                            {p.keep_alive && (
                              <span
                                className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                                style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
                              >
                                KeepAlive
                              </span>
                            )}
                            {p.requires_sudo && (
                              <span
                                className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px]"
                                style={{ background: 'var(--bg-subtle)', color: 'var(--status-warn)' }}
                              >
                                <Lock className="h-2.5 w-2.5" />
                                {dict.apps.optSudoTag}
                              </span>
                            )}
                          </div>
                          <div className="mt-0.5 truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                            {shortenHome(p.path, homeDir)}
                            {p.executable ? ` → ${shortenHome(p.executable, homeDir)}` : ''}
                          </div>
                          <div className="mt-1 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                            {p.risk_note}
                          </div>
                        </div>
                      </div>

                      {p.kind !== 'pkg_receipt' && (
                        <button
                          type="button"
                          onClick={(e) => {
                            e.preventDefault();
                            onReveal(p.path);
                          }}
                          className="cursor-pointer rounded p-1 opacity-45 transition group-hover:opacity-100"
                          style={{ color: 'var(--text-secondary)' }}
                        >
                          <FolderOpen className="h-3.5 w-3.5" />
                        </button>
                      )}
                    </label>
                  ))}
                </div>
              ))}

            {subTab === 'hooks' &&
              (hookDiffs ? (
                <div className="space-y-4 p-4">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold text-[#F4F6FA]">
                      {lang === 'zh-CN' ? '清理前精确 Diff 预览（确认后自动生成 .aera-bak 备份）' : 'Exact Before / After Diff Preview'}
                    </span>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => setHookDiffs(null)}
                        className="aera-btn-secondary flex cursor-pointer items-center gap-1 rounded-full px-3.5 py-1.5 text-xs font-medium"
                      >
                        <X className="h-3.5 w-3.5" />
                        {dict.clean.confirmCancel}
                      </button>
                      <button
                        type="button"
                        disabled={busyAction}
                        onClick={() => void handleApplyHooks()}
                        className="aera-btn-primary cursor-pointer rounded-full px-4 py-1.5 text-xs font-semibold"
                      >
                        {lang === 'zh-CN' ? '备份并应用清理' : 'Backup & Apply'}
                      </button>
                    </div>
                  </div>

                  {hookDiffs.map((d) => (
                    <div
                      key={d.source_file}
                      className="overflow-hidden rounded-2xl"
                      style={{ background: 'rgba(13, 18, 32, 0.45)', border: '1px solid var(--border-hairline)' }}
                    >
                      <div
                        className="flex items-center justify-between border-b px-3.5 py-2 font-mono text-[11px]"
                        style={{ borderColor: 'var(--border-hairline)' }}
                      >
                        <span>{shortenHome(d.source_file, homeDir)}</span>
                        <span style={{ color: 'var(--status-danger)' }}>-{d.removed}</span>
                      </div>
                      <div className="grid grid-cols-1 gap-2 p-3 font-mono text-[10.5px] md:grid-cols-2">
                        <div>
                          <div className="mb-1 text-[10px] font-semibold" style={{ color: 'var(--status-danger)' }}>
                            Before
                          </div>
                          <pre className="aera-scroll max-h-60 overflow-auto rounded-xl p-2.5 text-[#F4F6FA]/75" style={{ background: 'rgba(240,138,138,0.06)' }}>
                            {d.before}
                          </pre>
                        </div>
                        <div>
                          <div className="mb-1 text-[10px] font-semibold" style={{ color: 'var(--status-ok)' }}>
                            After
                          </div>
                          <pre className="aera-scroll max-h-60 overflow-auto rounded-xl p-2.5 text-[#F4F6FA]/90" style={{ background: 'rgba(95,184,154,0.06)' }}>
                            {d.after}
                          </pre>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              ) : (snapshot?.hooks ?? []).length === 0 ? (
                <div className="p-10 text-center text-xs" style={{ color: 'var(--status-ok)' }}>
                  {lang === 'zh-CN' ? 'AI Agent 配置与 Shell 启动脚本整洁，未检测到钩子或失效引用' : 'No AI hooks or dead shell rc lines detected'}
                </div>
              ) : (
                <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                  {(snapshot?.hooks ?? []).map((h) => (
                    <label
                      key={h.id}
                      className="group flex cursor-pointer items-start justify-between gap-3 px-4 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                      style={{ borderColor: 'var(--border-hairline)' }}
                    >
                      <div className="flex min-w-0 flex-1 items-start gap-3">
                        <input
                          type="checkbox"
                          checked={selectedHooks.has(h.id)}
                          onChange={() =>
                            setSelectedHooks((prev) => {
                              const next = new Set(prev);
                              if (next.has(h.id)) next.delete(h.id);
                              else next.add(h.id);
                              return next;
                            })
                          }
                          className="mt-0.5 h-3.5 w-3.5 shrink-0 cursor-pointer"
                        />
                        <div className="min-w-0 flex-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span
                              className="rounded-full px-2 py-0.5 text-[10px] font-semibold"
                              style={{ background: 'var(--bg-subtle)', color: 'var(--text-primary)' }}
                            >
                              {h.tool} · {h.section}
                            </span>
                            <span
                              className="rounded-full px-2 py-0.5 text-[10px] font-medium"
                              style={{
                                background:
                                  h.status === 'dead'
                                    ? 'var(--status-ok-bg)'
                                    : h.status === 'external'
                                      ? 'var(--status-warn-bg)'
                                      : 'var(--bg-subtle)',
                                color:
                                  h.status === 'dead'
                                    ? 'var(--status-ok)'
                                    : h.status === 'external'
                                      ? 'var(--status-warn)'
                                      : 'var(--text-muted)',
                              }}
                            >
                              {h.status === 'dead'
                                ? lang === 'zh-CN'
                                  ? '建议清理 · 死钩子'
                                  : 'Recommended · Dead'
                                : h.status === 'external'
                                  ? lang === 'zh-CN'
                                    ? '按需核对 · 外部注入'
                                    : 'Review · External'
                                  : lang === 'zh-CN'
                                    ? '不建议 · 正在使用'
                                    : 'Active'}
                            </span>
                            <span className="truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                              {shortenHome(h.source_file, homeDir)} ({h.key_path})
                            </span>
                          </div>
                          <div className="selectable mt-1 truncate font-mono text-[11px] text-[#F4F6FA]/90">
                            {h.command}
                          </div>
                          <div className="mt-0.5 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                            {h.reason}
                          </div>
                        </div>
                      </div>

                      <button
                        type="button"
                        onClick={(e) => {
                          e.preventDefault();
                          onReveal(h.source_file);
                        }}
                        className="cursor-pointer rounded p-1 opacity-45 transition group-hover:opacity-100"
                        style={{ color: 'var(--text-secondary)' }}
                      >
                        <FolderOpen className="h-3.5 w-3.5" />
                      </button>
                    </label>
                  ))}
                </div>
              ))}

            {subTab === 'cli' &&
              ((snapshot?.global_clis ?? []).length === 0 ? (
                <div className="p-10 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
                  {lang === 'zh-CN' ? '未检测到全局 npm / pnpm / uv / ~/.local/bin 工具' : 'No global CLI tools found'}
                </div>
              ) : (
                <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
                  {(snapshot?.global_clis ?? []).map((t) => (
                    <div
                      key={t.id}
                      className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                      style={{ borderColor: 'var(--border-hairline)' }}
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-semibold text-[#F4F6FA]">{t.name}</span>
                          {t.version && (
                            <span className="font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                              v{t.version}
                            </span>
                          )}
                          <span
                            className="rounded-full px-2 py-0.5 font-mono text-[10px]"
                            style={{ background: 'var(--bg-subtle)', color: 'var(--text-secondary)' }}
                          >
                            {t.manager}
                          </span>
                        </div>
                        <div className="mt-0.5 truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                          {t.uninstall_cmd}
                        </div>

                        {t.linked_dotdir && (
                          <div className="mt-1.5 flex flex-wrap items-center gap-2 text-[11px]">
                            <span style={{ color: 'var(--status-warn)' }}>
                              {lang === 'zh-CN' ? '关联数据目录：' : 'Linked data: '}
                              <span className="font-mono">{shortenHome(t.linked_dotdir, homeDir)}</span> (
                              {formatBytes(t.linked_bytes)})
                            </span>
                            <button
                              type="button"
                              onClick={() => onReveal(t.linked_dotdir!)}
                              className="cursor-pointer underline opacity-75 hover:opacity-100"
                              style={{ color: 'var(--text-secondary)' }}
                            >
                              Finder
                            </button>
                            <button
                              type="button"
                              disabled={busyAction}
                              onClick={() => setCliLinkedToTrash(t)}
                              className="cursor-pointer underline opacity-85 hover:opacity-100"
                              style={{ color: 'var(--status-danger)' }}
                            >
                              {dict.space.trash}
                            </button>
                          </div>
                        )}
                      </div>

                      <div className="flex shrink-0 items-center gap-2.5">
                        <span className="font-semibold tabular-nums text-[#F4F6FA]/85">
                          {formatBytes(t.size_bytes)}
                        </span>
                        <button
                          type="button"
                          disabled={busyAction}
                          onClick={() => setCliToUninstall(t)}
                          className="aera-btn-secondary flex cursor-pointer items-center gap-1 rounded-full px-3 py-1 text-[11px] font-medium hover:bg-[var(--status-danger-bg)] hover:text-[#F08A8A] disabled:opacity-40"
                        >
                          <Trash2 className="h-3 w-3" />
                          {lang === 'zh-CN' ? '卸载' : 'Uninstall'}
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              ))}
          </div>
        </>
      )}

      {/* Confirm Dialogs */}
      <ConfirmDialog
        open={Boolean(pendingSingleBundle)}
        title={
          lang === 'zh-CN'
            ? `确认将「${pendingSingleBundle?.display_name ?? ''}」整套残留移入废纸篓？`
            : `Move all leftovers of ${pendingSingleBundle?.display_name ?? ''} to Trash?`
        }
        description={pendingSingleBundle?.advice ?? dict.space.confirmTrashDesc}
        statsLabel={
          pendingSingleBundle
            ? `${pendingSingleBundle.footprints.length} ${lang === 'zh-CN' ? '处残留' : 'paths'} · ${formatBytes(pendingSingleBundle.total_bytes)}`
            : ''
        }
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={lang === 'zh-CN' ? '整套移入废纸篓' : dict.space.trash}
        tone="warn"
        onCancel={() => setPendingSingleBundle(null)}
        onConfirm={() => void handleConfirmSingleBundle()}
      />

      <ConfirmDialog
        open={pendingBatchUninstalled}
        title={
          lang === 'zh-CN'
            ? `确认批量将 ${uninstalledSelectedSummary.count} 个已卸载软件的残留移入废纸篓？`
            : `Move ${uninstalledSelectedSummary.count} uninstalled app(s) to Trash?`
        }
        description={dict.space.confirmTrashDesc}
        statsLabel={`${uninstalledSelectedSummary.count} ${lang === 'zh-CN' ? '个应用' : 'apps'} · ${uninstalledSelectedSummary.footprints} ${lang === 'zh-CN' ? '处足迹' : 'paths'} · ${formatBytes(uninstalledSelectedSummary.bytes)}`}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={dict.space.trash}
        tone="warn"
        onCancel={() => setPendingBatchUninstalled(false)}
        onConfirm={() => void handleConfirmBatchUninstalled()}
      />

      <ConfirmDialog
        open={Boolean(singlePersistRemove)}
        title={lang === 'zh-CN' ? `确认移除 ${singlePersistRemove?.label ?? ''}？` : `Remove ${singlePersistRemove?.label ?? ''}?`}
        description={singlePersistRemove?.risk_note ?? ''}
        statsLabel={singlePersistRemove ? shortenHome(singlePersistRemove.path, homeDir) : ''}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={lang === 'zh-CN' ? '确认移除' : 'Remove'}
        tone="danger"
        onCancel={() => setSinglePersistRemove(null)}
        onConfirm={() => void handleRemoveSinglePersist()}
      />

      <ConfirmDialog
        open={orphanConfirm}
        title={lang === 'zh-CN' ? '确认将所选目录移入废纸篓？' : 'Move selected directories to Trash?'}
        description={dict.space.confirmTrashDesc}
        statsLabel={`${orphanStats.count} · ${formatBytes(orphanStats.bytes)}`}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={dict.space.trash}
        tone="warn"
        onCancel={() => setOrphanConfirm(false)}
        onConfirm={() => void handleTrashOrphans()}
      />

      <ConfirmDialog
        open={persistConfirm}
        title={lang === 'zh-CN' ? '确认移除所选持久自启/驱动/收据？' : 'Remove selected persistence items?'}
        description={
          lang === 'zh-CN'
            ? '用户级 LaunchAgent 会先执行 launchctl bootout 再移入废纸篓；系统级项本次会话最多授权一次。'
            : 'User LaunchAgents are booted out and trashed; system items request admin permission at most once per session.'
        }
        statsLabel={`${persistSelectedItems.length} ${dict.clean.items}`}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={lang === 'zh-CN' ? '确认移除' : 'Remove'}
        tone="danger"
        onCancel={() => setPersistConfirm(false)}
        onConfirm={() => void handleRemovePersistence()}
      />

      <ConfirmDialog
        open={Boolean(cliToUninstall)}
        title={lang === 'zh-CN' ? `确认卸载 ${cliToUninstall?.name ?? ''}？` : `Uninstall ${cliToUninstall?.name ?? ''}?`}
        description={cliToUninstall?.uninstall_cmd ?? ''}
        statsLabel={cliToUninstall ? formatBytes(cliToUninstall.size_bytes) : ''}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={lang === 'zh-CN' ? '确认卸载' : 'Uninstall'}
        tone="warn"
        onCancel={() => setCliToUninstall(null)}
        onConfirm={() => void handleUninstallCLI()}
      />

      <ConfirmDialog
        open={Boolean(cliLinkedToTrash)}
        title={lang === 'zh-CN' ? '确认将关联数据目录移入废纸篓？' : 'Move linked dotdir to Trash?'}
        description={cliLinkedToTrash?.linked_dotdir ? shortenHome(cliLinkedToTrash.linked_dotdir, homeDir) : ''}
        statsLabel={cliLinkedToTrash ? formatBytes(cliLinkedToTrash.linked_bytes) : ''}
        cancelLabel={dict.clean.confirmCancel}
        confirmLabel={dict.space.trash}
        tone="warn"
        onCancel={() => setCliLinkedToTrash(null)}
        onConfirm={() => void handleTrashLinkedDotdir()}
      />
    </div>
  );
};
