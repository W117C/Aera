import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Check, ChevronDown, Copy, Search, Trash2 } from 'lucide-react';
import { runner } from '../../wailsjs/go/models';
import { Dict, Lang } from '../i18n';
import { copyPathToClipboard } from '../utils/spaceColors';

interface LogDrawerProps {
  open: boolean;
  logs: runner.LogEntry[];
  dict: Dict;
  lang?: Lang;
  onClose: () => void;
  onClear: () => void;
}

const MODULE_ZH: Record<string, string> = {
  core: '核心',
  audit: '深度审计',
  analyze: '空间分析',
  uninstall: '应用卸载',
  clean: '深度清理',
  slim: '应用瘦身',
  optimize: '系统优化',
  smartscan: '全盘体检',
  whitelist: '白名单',
};

const MODULE_EN: Record<string, string> = {
  core: 'Core',
  audit: 'Audit',
  analyze: 'Space',
  uninstall: 'Uninstall',
  clean: 'Clean',
  slim: 'Slim',
  optimize: 'Optimize',
  smartscan: 'Checkup',
  whitelist: 'Whitelist',
};

export const LogDrawer: React.FC<LogDrawerProps> = ({
  open,
  logs,
  dict,
  lang = 'zh-CN',
  onClose,
  onClear,
}) => {
  const [filterModule, setFilterModule] = useState<string>('all');
  const [query, setQuery] = useState('');
  const [copied, setCopied] = useState(false);
  const bottomRef = useRef<HTMLDivElement>(null);

  const labelModule = (mod: string) => {
    const k = (mod || 'core').toLowerCase();
    return lang === 'zh-CN' ? MODULE_ZH[k] ?? mod : MODULE_EN[k] ?? mod;
  };

  const modules = useMemo(() => {
    const set = new Set<string>();
    for (const l of logs) if (l.module) set.add(l.module.toLowerCase());
    return Array.from(set);
  }, [logs]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return logs.filter((l) => {
      const m = (l.module || 'core').toLowerCase();
      if (filterModule !== 'all' && m !== filterModule) return false;
      if (q && !l.message.toLowerCase().includes(q) && !labelModule(m).toLowerCase().includes(q)) return false;
      return true;
    });
  }, [logs, filterModule, query, lang]);

  useEffect(() => {
    if (open) bottomRef.current?.scrollIntoView({ behavior: 'auto' });
  }, [open, filtered.length]);

  if (!open) return null;

  const dotColor = (level: string) => {
    if (level === 'error') return 'var(--status-danger)';
    if (level === 'warn') return 'var(--status-warn)';
    if (level === 'success') return 'var(--status-ok)';
    return 'rgba(244, 246, 250, 0.35)';
  };

  const handleCopyAll = async () => {
    if (filtered.length === 0) return;
    const text = filtered
      .map((e) => `[${e.timestamp}] [${labelModule(e.module || 'core')}] ${e.message}`)
      .join('\n');
    if (await copyPathToClipboard(text)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    }
  };

  return (
    <section
      aria-label={dict.logs.title}
      className="flex h-56 shrink-0 flex-col border-t backdrop-blur-xl"
      style={{ background: 'rgba(15, 21, 36, 0.9)', borderColor: 'var(--border-hairline)' }}
    >
      <div
        className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-2"
        style={{ borderColor: 'var(--border-hairline)' }}
      >
        <div className="flex min-w-0 flex-wrap items-center gap-2 text-xs">
          <span className="font-semibold text-[#F4F6FA]">{dict.logs.title}</span>
          <span
            className="rounded-full px-1.5 py-0.5 text-[10.5px] tabular-nums"
            style={{ background: 'rgba(244, 246, 250, 0.08)', color: 'var(--text-secondary)' }}
          >
            {filtered.length}
          </span>
          <div className="ml-1 flex flex-wrap items-center gap-1">
            <button
              type="button"
              onClick={() => setFilterModule('all')}
              className="cursor-pointer rounded-full px-2.5 py-0.5 text-[11px] font-medium transition"
              style={{
                background: filterModule === 'all' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                color: filterModule === 'all' ? 'var(--text-primary)' : 'var(--text-muted)',
              }}
            >
              {dict.logs.all}
            </button>
            {modules.map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setFilterModule(m)}
                className="cursor-pointer rounded-full px-2.5 py-0.5 text-[11px] font-medium transition"
                style={{
                  background: filterModule === m ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                  color: filterModule === m ? 'var(--text-primary)' : 'var(--text-muted)',
                }}
              >
                {labelModule(m)}
              </button>
            ))}
          </div>
        </div>

        <div className="flex items-center gap-1.5">
          <div
            className="flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px]"
            style={{ background: 'rgba(244, 246, 250, 0.06)', border: '1px solid var(--border-hairline)' }}
          >
            <Search className="h-3 w-3" style={{ color: 'var(--text-muted)' }} />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={lang === 'zh-CN' ? '搜索日志...' : 'Filter logs...'}
              className="w-28 bg-transparent text-[#F4F6FA] outline-none placeholder:text-[#F4F6FA]/35"
            />
          </div>
          <button
            type="button"
            onClick={() => void handleCopyAll()}
            title={lang === 'zh-CN' ? '复制当前日志' : 'Copy logs'}
            className="cursor-pointer rounded-lg p-1.5 transition hover:bg-[var(--bg-subtle)]"
            style={{ color: copied ? 'var(--status-ok)' : 'var(--text-secondary)' }}
          >
            {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
          </button>
          <button
            type="button"
            onClick={onClear}
            title={dict.logs.clear}
            className="cursor-pointer rounded-lg p-1.5 transition hover:bg-[var(--bg-subtle)]"
            style={{ color: 'var(--text-secondary)' }}
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onClose}
            title={lang === 'zh-CN' ? '收起日志' : 'Close'}
            className="cursor-pointer rounded-lg p-1.5 transition hover:bg-[var(--bg-subtle)]"
            style={{ color: 'var(--text-secondary)' }}
          >
            <ChevronDown className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div className="aera-scroll selectable flex-1 overflow-y-auto px-5 py-2 text-[11.5px] leading-relaxed">
        {filtered.length === 0 ? (
          <p className="py-6 text-center text-xs" style={{ color: 'var(--text-muted)' }}>
            {dict.logs.empty}
          </p>
        ) : (
          filtered.map((entry, idx) => (
            <div
              key={`${entry.timestamp}-${idx}`}
              className="flex items-baseline gap-2.5 rounded-lg px-1.5 py-0.5 hover:bg-[rgba(244,246,250,0.03)]"
            >
              <span
                className="h-1.5 w-1.5 shrink-0 translate-y-[-1px] rounded-full"
                style={{ background: dotColor(entry.level) }}
              />
              <span className="shrink-0 font-mono text-[11px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                {entry.timestamp}
              </span>
              <span
                className="min-w-[60px] shrink-0 rounded-md px-1.5 py-0.5 text-center text-[10px] font-medium"
                style={{ background: 'rgba(244, 246, 250, 0.07)', color: 'var(--text-secondary)' }}
              >
                {labelModule(entry.module || 'core')}
              </span>
              <span
                className="min-w-0 break-all"
                style={{
                  color:
                    entry.level === 'error'
                      ? 'var(--status-danger)'
                      : entry.level === 'warn'
                        ? 'var(--status-warn)'
                        : 'var(--text-primary)',
                }}
              >
                {entry.message}
              </span>
            </div>
          ))
        )}
        <div ref={bottomRef} />
      </div>
    </section>
  );
};
