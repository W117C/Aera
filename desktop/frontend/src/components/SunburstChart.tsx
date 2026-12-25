import React, { useMemo } from 'react';
import { ArrowUp } from 'lucide-react';
import { analyzecore } from '../../wailsjs/go/models';
import { Dict, Lang } from '../i18n';
import { formatBytes, shortenHome } from '../utils/format';
import { formatSpaceName, getSpaceColor, SpaceSwatch } from '../utils/spaceColors';

interface SunburstChartProps {
  entries: analyzecore.Entry[];
  totalSize: number;
  currentTitle: string;
  isOverview: boolean;
  lang: Lang;
  dict: Dict;
  homeDir: string;
  canGoUp: boolean;
  hoveredPath: string | null;
  selectedPath?: string | null;
  hideFooter?: boolean;
  onHoverPath: (path: string | null) => void;
  onSelectEntry: (entry: analyzecore.Entry) => void;
  onGoUp: () => void;
}

function polarToCartesian(cx: number, cy: number, r: number, angleDeg: number) {
  const rad = ((angleDeg - 90) * Math.PI) / 180;
  return { x: cx + r * Math.cos(rad), y: cy + r * Math.sin(rad) };
}

function describeArcSlice(
  cx: number,
  cy: number,
  rInner: number,
  rOuter: number,
  startAngle: number,
  endAngle: number
) {
  const sweep = Math.min(Math.max(endAngle - startAngle, 0.8), 359.95);
  const clampedEnd = startAngle + sweep;
  const p1 = polarToCartesian(cx, cy, rOuter, clampedEnd);
  const p2 = polarToCartesian(cx, cy, rOuter, startAngle);
  const p3 = polarToCartesian(cx, cy, rInner, startAngle);
  const p4 = polarToCartesian(cx, cy, rInner, clampedEnd);
  const largeArc = sweep > 180 ? 1 : 0;

  return [
    `M ${p1.x} ${p1.y}`,
    `A ${rOuter} ${rOuter} 0 ${largeArc} 0 ${p2.x} ${p2.y}`,
    `L ${p3.x} ${p3.y}`,
    `A ${rInner} ${rInner} 0 ${largeArc} 1 ${p4.x} ${p4.y}`,
    'Z',
  ].join(' ');
}

export const SunburstChart: React.FC<SunburstChartProps> = ({
  entries,
  totalSize,
  currentTitle,
  isOverview,
  lang,
  dict,
  homeDir,
  canGoUp,
  hoveredPath,
  selectedPath = null,
  hideFooter = false,
  onHoverPath,
  onSelectEntry,
  onGoUp,
}) => {
  const slices = useMemo(() => {
    const valid = entries.filter((e) => e.size > 0);
    const sum = valid.reduce((acc, e) => acc + e.size, 0);
    if (sum <= 0) return [];

    // Keep top 12 entries AND promote any clicked tail file so it visibly pops out of the ring.
    const topWithIdx: Array<{ entry: analyzecore.Entry; idx: number }> = [];
    const tail: analyzecore.Entry[] = [];
    valid.forEach((entry, idx) => {
      const isSelected = Boolean(selectedPath && entry.path === selectedPath);
      if (idx < 12 || isSelected) topWithIdx.push({ entry, idx });
      else tail.push(entry);
    });
    const tailBytes = tail.reduce((acc, e) => acc + e.size, 0);

    // Compute normalized visual spans (giving a selected tiny file at least 10° so it stands out)
    const rawItems = topWithIdx.map(({ entry, idx }) => {
      const pct = entry.size / sum;
      const isSelected = Boolean(selectedPath && entry.path === selectedPath);
      const minDeg = isSelected ? 10 : 2.6;
      return {
        entry,
        idx,
        pct,
        weightDeg: Math.max(pct * 360, minDeg),
      };
    });
    const tailWeight = tailBytes > 0 ? Math.max((tailBytes / sum) * 360, 3) : 0;
    const totalDeg = rawItems.reduce((a, b) => a + b.weightDeg, 0) + tailWeight || 360;
    const scale = 360 / totalDeg;

    let angle = 0;
    const result: Array<{
      entry: analyzecore.Entry | null;
      label: string;
      size: number;
      pct: number;
      swatch: SpaceSwatch | null;
      fill: string;
      start: number;
      end: number;
    }> = [];

    rawItems.forEach(({ entry, idx, pct, weightDeg }) => {
      const span = weightDeg * scale;
      const start = angle;
      const end = Math.min(angle + span, 360);
      angle = end;
      const swatch = getSpaceColor(idx);
      result.push({
        entry,
        label: formatSpaceName(entry.name, isOverview, lang),
        size: entry.size,
        pct,
        swatch,
        fill: swatch.hex,
        start,
        end,
      });
    });

    if (tailBytes > 0 && angle < 359) {
      result.push({
        entry: null,
        label: `+${tail.length}`,
        size: tailBytes,
        pct: tailBytes / sum,
        swatch: null,
        fill: 'rgba(244, 246, 250, 0.24)',
        start: angle,
        end: 360,
      });
    }
    return result;
  }, [entries, isOverview, lang, selectedPath]);

  const effectivePath = hoveredPath ?? selectedPath;

  const activeSlice = useMemo(
    () => (effectivePath ? slices.find((s) => s.entry?.path === effectivePath) ?? null : null),
    [effectivePath, slices]
  );

  const activeSize = activeSlice ? activeSlice.size : totalSize;
  const activeTitle = activeSlice ? activeSlice.label : currentTitle;
  const activePct = activeSlice
    ? activeSlice.pct * 100 < 0.1
      ? '<0.1%'
      : `${(activeSlice.pct * 100).toFixed(1)}%`
    : '';

  return (
    <div className="flex h-full min-h-[320px] flex-col justify-between gap-2.5">
      <div className="relative flex min-h-0 flex-1 items-center justify-center">
        <div className="relative flex aspect-square h-full max-h-[360px] w-full max-w-[360px] items-center justify-center">
          <svg viewBox="0 0 320 320" className="h-full w-full overflow-visible">
            {slices.map((s, idx) => {
              const isSelected = Boolean(selectedPath && s.entry && selectedPath === s.entry.path);
              const isHovered = Boolean(hoveredPath && s.entry && hoveredPath === s.entry.path);
              const isHighlighted = isSelected || isHovered;
              const isDimmed = Boolean(effectivePath && !isHighlighted);
              const rOuter = isSelected ? 152 : isHovered ? 147 : 138;
              const rInner = 82;
              const d = describeArcSlice(160, 160, rInner, rOuter, s.start + 0.7, s.end - 0.7);
              return (
                <path
                  key={`${s.label}-${idx}`}
                  d={d}
                  fill={s.fill}
                  fillOpacity={isDimmed ? 0.3 : isHighlighted ? 1 : 0.84}
                  stroke={isSelected ? '#F4F6FA' : 'rgba(19, 26, 43, 0.75)'}
                  strokeWidth={isSelected ? 2.2 : 2}
                  className={s.entry ? 'cursor-pointer transition-all duration-150' : 'transition-all duration-150'}
                  onMouseEnter={() => s.entry && onHoverPath(s.entry.path)}
                  onMouseLeave={() => onHoverPath(null)}
                  onClick={() => {
                    if (s.entry) onSelectEntry(s.entry);
                  }}
                />
              );
            })}
          </svg>

          <button
            type="button"
            disabled={!canGoUp}
            onClick={onGoUp}
            title={canGoUp ? dict.space.backUp : undefined}
            className="absolute flex h-[150px] w-[150px] flex-col items-center justify-center rounded-full px-4 text-center transition disabled:cursor-default"
            style={{
              background: 'rgba(19, 26, 43, 0.66)',
              border: activeSlice?.swatch
                ? `1px solid ${activeSlice.swatch.borderHover}`
                : '1px solid var(--border-hairline)',
              cursor: canGoUp ? 'pointer' : 'default',
            }}
          >
            {activeSlice?.swatch && (
              <span
                className="mb-1 h-2 w-2 rounded-full"
                style={{ background: activeSlice.swatch.hex }}
              />
            )}
            <span className="max-w-[120px] truncate text-xs font-medium" style={{ color: 'var(--text-secondary)' }}>
              {activeTitle}
            </span>
            <span className="mt-0.5 text-xl font-semibold tracking-tight tabular-nums text-[#F4F6FA]">
              {formatBytes(activeSize)}
            </span>
            {activePct ? (
              <span className="mt-0.5 text-[11px] tabular-nums" style={{ color: 'var(--text-muted)' }}>
                {activePct}
              </span>
            ) : canGoUp ? (
              <span
                className="mt-1 inline-flex items-center gap-0.5 text-[10.5px]"
                style={{ color: 'var(--text-muted)' }}
              >
                <ArrowUp className="h-3 w-3" />
                {dict.space.backUp}
              </span>
            ) : null}
          </button>
        </div>
      </div>

      {/* Bottom hover readout strip matching TreemapChart */}
      {!hideFooter && (
        <div
          className="flex h-8 shrink-0 items-center justify-between gap-3 rounded-xl px-3 text-[11.5px]"
          style={{ background: 'rgba(244, 246, 250, 0.05)', border: '1px solid var(--border-hairline)' }}
        >
          {activeSlice && activeSlice.entry ? (
            <>
              <div className="flex min-w-0 items-center gap-2">
                <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: activeSlice.fill }} />
                <span className="shrink-0 font-semibold text-[#F4F6FA]">{activeSlice.label}</span>
                <span className="truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                  {shortenHome(activeSlice.entry.path, homeDir)}
                </span>
              </div>
              <div className="flex shrink-0 items-center gap-2.5 tabular-nums">
                <span className="font-semibold text-[#F4F6FA]">
                  {formatBytes(activeSlice.size)} · {activePct}
                </span>
                <span className="hidden text-[10.5px] xl:inline" style={{ color: 'var(--text-secondary)' }}>
                  {activeSlice.entry.is_dir ? dict.space.clickToOpen : dict.space.clickToLocate}
                </span>
              </div>
            </>
          ) : (
            <div className="flex w-full items-center justify-between" style={{ color: 'var(--text-muted)' }}>
              <span>{lang === 'zh-CN' ? '点击目录进入，点击文件可高亮查看占比与详情' : dict.space.clickToOpen}</span>
              <span className="tabular-nums font-medium" style={{ color: 'var(--text-secondary)' }}>
                {formatBytes(totalSize)}
              </span>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
