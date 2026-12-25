import React, { useMemo, useState } from 'react';
import { ArrowLeft, Eye, EyeOff, FolderOpen, RefreshCw, Search } from 'lucide-react';
import { services } from '../../wailsjs/go/models';
import { Dict, Lang } from '../i18n';
import { formatBytes, shortenHome } from '../utils/format';

interface HistoryPageProps {
  dict: Dict;
  lang?: Lang;
  homeDir: string;
  history: services.HistoryResult | null;
  loading: boolean;
  onBack: () => void;
  onRefresh: () => void;
  onReveal: (path: string) => void;
}

function isDryRunCommand(cmd: string): boolean {
  return cmd.toUpperCase().includes('DRY-RUN');
}

function parseHumanSizeToBytes(raw: string | undefined): number {
  if (!raw) return 0;
  const m = raw.trim().match(/^([\d.]+)\s*([KMGT]?B?)$/i);
  if (!m) return 0;
  const val = Number(m[1]);
  if (!Number.isFinite(val)) return 0;
  const unit = m[2].toUpperCase();
  if (unit.startsWith('T')) return val * 1e12;
  if (unit.startsWith('G')) return val * 1e9;
  if (unit.startsWith('M')) return val * 1e6;
  if (unit.startsWith('K')) return val * 1e3;
  return val;
}

function commandMeta(cmd: string, lang: Lang): { label: string; color: string; bg: string; dryRun: boolean } {
  const up = cmd.toUpperCase();
  if (up.includes('DRY-RUN')) {
    return {
      label: lang === 'zh-CN' ? '清理预扫' : 'Dry-Run Scan',
      color: 'var(--text-muted)',
      bg: 'rgba(244, 246, 250, 0.07)',
      dryRun: true,
    };
  }
  if (up.includes('OPTIMIZE')) {
    return {
      label: lang === 'zh-CN' ? '系统优化' : 'Optimize',
      color: '#67A7F5',
      bg: 'rgba(103, 167, 245, 0.14)',
      dryRun: false,
    };
  }
  if (up.includes('UNINSTALL')) {
    return {
      label: lang === 'zh-CN' ? '应用卸载' : 'Uninstall',
      color: 'var(--status-warn)',
      bg: 'var(--status-warn-bg)',
      dryRun: false,
    };
  }
  if (up.includes('PURGE')) {
    return {
      label: lang === 'zh-CN' ? '产物清理' : 'Build Purge',
      color: 'var(--status-ok)',
      bg: 'var(--status-ok-bg)',
      dryRun: false,
    };
  }
  if (up.includes('SLIM')) {
    return {
      label: lang === 'zh-CN' ? '应用瘦身' : 'App Slim',
      color: '#A79BFF',
      bg: 'rgba(167, 155, 255, 0.14)',
      dryRun: false,
    };
  }
  if (up.includes('CLEAN')) {
    return {
      label: lang === 'zh-CN' ? '深度清理' : 'Deep Clean',
      color: 'var(--status-ok)',
      bg: 'var(--status-ok-bg)',
      dryRun: false,
    };
  }
  return {
    label: cmd,
    color: 'var(--text-secondary)',
    bg: 'var(--bg-subtle)',
    dryRun: false,
  };
}

export const HistoryPage: React.FC<HistoryPageProps> = ({
  dict,
  lang = 'zh-CN',
  homeDir,
  history,
  loading,
  onBack,
  onRefresh,
  onReveal,
}) => {
  const [tab, setTab] = useState<'sessions' | 'deletions'>('sessions');
  const [showDryRuns, setShowDryRuns] = useState(false);
  const [query, setQuery] = useState('');

  const allSessions = history?.sessions ?? [];
  const dryRunCount = useMemo(() => allSessions.filter((s) => isDryRunCommand(s.command)).length, [allSessions]);

  const realSummary = useMemo(() => {
    let realRuns = 0;
    let freedBytes = 0;
    let itemsCount = 0;
    for (const s of allSessions) {
      if (isDryRunCommand(s.command)) continue;
      realRuns++;
      freedBytes += parseHumanSizeToBytes(s.size);
      itemsCount += (s.actions?.removed ?? 0) + (s.actions?.trashed ?? 0);
    }
    return { realRuns, freedBytes, itemsCount };
  }, [allSessions]);

  const filteredSessions = useMemo(() => {
    const q = query.trim().toLowerCase();
    return allSessions.filter((s) => {
      if (!showDryRuns && isDryRunCommand(s.command)) return false;
      if (!q) return true;
      const meta = commandMeta(s.command, lang);
      return (
        s.command.toLowerCase().includes(q) ||
        meta.label.toLowerCase().includes(q) ||
        s.started_at.toLowerCase().includes(q)
      );
    });
  }, [allSessions, showDryRuns, query, lang]);

  const filteredDeletions = useMemo(() => {
    const list = history?.deletions ?? [];
    const q = query.trim().toLowerCase();
    if (!q) return list;
    return list.filter(
      (d) =>
        d.path.toLowerCase().includes(q) || d.mode.toLowerCase().includes(q) || d.status.toLowerCase().includes(q)
    );
  }, [history, query]);

  return (
    <div className="mx-auto flex h-full w-full max-w-5xl flex-col gap-3">
      {/* Top Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={onBack}
            className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            {dict.nav.back}
          </button>

          <div className="aera-pill-bar flex items-center rounded-full p-0.5 text-xs font-medium">
            <button
              type="button"
              onClick={() => setTab('sessions')}
              className="cursor-pointer rounded-full px-3 py-1 transition"
              style={{
                background: tab === 'sessions' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                color: tab === 'sessions' ? 'var(--text-primary)' : 'var(--text-secondary)',
              }}
            >
              {dict.history.sessions} · {showDryRuns ? allSessions.length : realSummary.realRuns}
            </button>
            <button
              type="button"
              onClick={() => setTab('deletions')}
              className="cursor-pointer rounded-full px-3 py-1 transition"
              style={{
                background: tab === 'deletions' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                color: tab === 'deletions' ? 'var(--text-primary)' : 'var(--text-secondary)',
              }}
            >
              {dict.history.deletions} · {history?.deletions?.length ?? 0}
            </button>
          </div>

          {tab === 'sessions' && dryRunCount > 0 && (
            <button
              type="button"
              onClick={() => setShowDryRuns((v) => !v)}
              className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-medium"
              style={{
                borderColor: showDryRuns ? 'rgba(244, 246, 250, 0.34)' : undefined,
                color: showDryRuns ? 'var(--text-primary)' : 'var(--text-secondary)',
              }}
            >
              {showDryRuns ? <Eye className="h-3.5 w-3.5" /> : <EyeOff className="h-3.5 w-3.5" />}
              {lang === 'zh-CN' ? `预扫记录 (${dryRunCount})` : `Dry-runs (${dryRunCount})`}
            </button>
          )}
        </div>

        <div className="flex items-center gap-2">
          <div className="aera-card flex items-center gap-2 rounded-full px-3 py-1.5 text-xs">
            <Search className="h-3.5 w-3.5" style={{ color: 'var(--text-muted)' }} />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={dict.history.search}
              className="w-36 bg-transparent outline-none"
            />
          </div>
          {history?.logs?.operations && (
            <button
              type="button"
              title={dict.history.openLog}
              onClick={() => onReveal(history.logs.operations)}
              className="aera-btn-secondary flex h-8 w-8 cursor-pointer items-center justify-center rounded-full"
            >
              <FolderOpen className="h-3.5 w-3.5" />
            </button>
          )}
          <button
            type="button"
            disabled={loading}
            title={dict.history.refresh}
            onClick={onRefresh}
            className="aera-btn-secondary flex h-8 w-8 cursor-pointer items-center justify-center rounded-full"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* Real-Action Summary Strip (excludes dry-run preview noise) */}
      <div className="grid grid-cols-3 gap-3">
        <div className="aera-card rounded-2xl px-4 py-3">
          <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            {lang === 'zh-CN' ? '实际执行次数' : 'Real Executions'}
          </div>
          <div className="mt-0.5 text-lg font-semibold tabular-nums text-[#F4F6FA]">{realSummary.realRuns}</div>
        </div>
        <div className="aera-card rounded-2xl px-4 py-3">
          <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            {lang === 'zh-CN' ? '累计真实释放' : 'Total Reclaimed'}
          </div>
          <div className="mt-0.5 text-lg font-semibold tabular-nums" style={{ color: 'var(--status-ok)' }}>
            {formatBytes(realSummary.freedBytes)}
          </div>
        </div>
        <div className="aera-card rounded-2xl px-4 py-3">
          <div className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
            {lang === 'zh-CN' ? '已删除 / 移入废纸篓' : 'Removed / Trashed'}
          </div>
          <div className="mt-0.5 text-lg font-semibold tabular-nums text-[#F4F6FA]">{realSummary.itemsCount}</div>
        </div>
      </div>

      {/* Main List */}
      <div className="aera-card aera-scroll flex-1 overflow-y-auto rounded-3xl">
        {tab === 'sessions' ? (
          filteredSessions.length === 0 ? (
            <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
              <span>
                {!showDryRuns && dryRunCount > 0
                  ? lang === 'zh-CN'
                    ? '暂无实际清理记录（已自动隐藏预扫估算日志）'
                    : 'No real cleanups yet (preview scans hidden)'
                  : dict.history.empty}
              </span>
              {!showDryRuns && dryRunCount > 0 && (
                <button
                  type="button"
                  onClick={() => setShowDryRuns(true)}
                  className="aera-btn-secondary cursor-pointer rounded-full px-3.5 py-1.5 text-xs font-medium"
                >
                  {lang === 'zh-CN' ? `查看 ${dryRunCount} 条预扫记录` : `Show ${dryRunCount} dry-run scans`}
                </button>
              )}
            </div>
          ) : (
            <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
              {filteredSessions.map((s, idx) => {
                const meta = commandMeta(s.command, lang);
                const touched = (s.actions?.removed ?? 0) + (s.actions?.trashed ?? 0);
                return (
                  <div
                    key={`${s.run_id || s.started_at}-${idx}`}
                    className="flex flex-wrap items-center justify-between gap-3 px-5 py-3 text-xs hover:bg-[var(--bg-subtle)]"
                    style={{ borderColor: 'var(--border-hairline)' }}
                  >
                    <div className="flex min-w-0 flex-wrap items-center gap-3">
                      <span
                        className="min-w-[74px] rounded-full px-2.5 py-0.5 text-center text-[11px] font-medium"
                        style={{ background: meta.bg, color: meta.color }}
                      >
                        {meta.label}
                      </span>
                      <span className="font-mono text-[11.5px] tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                        {s.started_at}
                      </span>
                      <span className="text-[11px]" style={{ color: 'var(--text-muted)' }}>
                        {meta.dryRun
                          ? lang === 'zh-CN'
                            ? '仅只读预扫 · 未修改文件'
                            : 'Read-only preview'
                          : touched > 0
                            ? `${dict.history.removed} ${s.actions.removed} · ${dict.history.trashed} ${s.actions.trashed}`
                            : lang === 'zh-CN'
                              ? '系统维护已执行'
                              : 'Maintenance applied'}
                        {s.actions.failed > 0 && (
                          <span className="ml-2" style={{ color: 'var(--status-danger)' }}>
                            · {dict.history.failed} {s.actions.failed}
                          </span>
                        )}
                      </span>
                    </div>
                    <span
                      className="font-semibold tabular-nums"
                      style={{ color: meta.dryRun ? 'var(--text-muted)' : 'var(--text-primary)' }}
                    >
                      {meta.dryRun
                        ? lang === 'zh-CN'
                          ? `预估 ${s.size || '0 B'}`
                          : `Est. ${s.size || '0 B'}`
                        : s.size && s.size !== '0B'
                          ? s.size
                          : '—'}
                    </span>
                  </div>
                );
              })}
            </div>
          )
        ) : filteredDeletions.length === 0 ? (
          <div className="flex h-full items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
            {dict.history.empty}
          </div>
        ) : (
          <div className="divide-y" style={{ borderColor: 'var(--border-hairline)' }}>
            {filteredDeletions.map((d, idx) => (
              <div
                key={`${d.timestamp}-${d.path}-${idx}`}
                className="flex items-center justify-between gap-3 px-5 py-2.5 text-xs hover:bg-[var(--bg-subtle)]"
                style={{ borderColor: 'var(--border-hairline)' }}
              >
                <div className="min-w-0 flex-1">
                  <div className="selectable truncate font-mono text-[11.5px] text-[#F4F6FA]">
                    {shortenHome(d.path, homeDir)}
                  </div>
                  <div className="mt-0.5 text-[10.5px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                    {d.timestamp} · {d.mode} · {d.status}
                  </div>
                </div>
                <span className="shrink-0 font-semibold tabular-nums">
                  {d.size_kb !== undefined && d.size_kb !== null ? formatBytes(d.size_kb * 1024) : '—'}
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
