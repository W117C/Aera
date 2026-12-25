import React, { useMemo } from 'react';
import { FileText, Folder, Layers } from 'lucide-react';
import { analyzecore } from '../../wailsjs/go/models';
import { Dict, Lang } from '../i18n';
import { formatBytes, shortenHome } from '../utils/format';
import { formatSpaceName, getSpaceColor, SpaceSwatch } from '../utils/spaceColors';

interface TreemapChartProps {
  entries: analyzecore.Entry[];
  totalSize: number;
  isOverview: boolean;
  lang: Lang;
  dict: Dict;
  homeDir: string;
  hoveredPath: string | null;
  selectedPath?: string | null;
  hideFooter?: boolean;
  onHoverPath: (path: string | null) => void;
  onSelectEntry: (entry: analyzecore.Entry) => void;
}

interface TileItem {
  key: string;
  entry: analyzecore.Entry | null;
  tailCount?: number;
  label: string;
  path: string;
  size: number;
  layoutWeight: number;
  pct: number;
  swatch: SpaceSwatch;
  promoted?: boolean;
}

interface LayoutRect {
  x: number;
  y: number;
  w: number;
  h: number;
  item: TileItem;
}

const OTHER_SWATCH: SpaceSwatch = {
  hex: '#8BA3DE',
  rgb: '139, 163, 222',
  fill: 'linear-gradient(148deg, rgba(139, 163, 222, 0.24) 0%, rgba(139, 163, 222, 0.11) 100%)',
  fillHover: 'linear-gradient(148deg, rgba(139, 163, 222, 0.36) 0%, rgba(139, 163, 222, 0.18) 100%)',
  border: 'rgba(139, 163, 222, 0.44)',
  borderHover: 'rgba(139, 163, 222, 0.85)',
  glow: '0 0 0 1px rgba(139, 163, 222, 0.32), 0 8px 18px -8px rgba(139, 163, 222, 0.48)',
};

// Bruls–Huizing–van Wijk squarified treemap layout so tiles maintain balanced aspect ratios
// and never degenerate into clipped microscopic strips in the bottom-right corner.
function squarifyLayout(items: TileItem[], W: number, H: number): LayoutRect[] {
  if (items.length === 0 || W <= 0 || H <= 0) return [];
  const totalValue = items.reduce((acc, it) => acc + it.layoutWeight, 0);
  if (totalValue <= 0) return [];

  const totalArea = W * H;
  const scaled = items.map((item) => ({
    item,
    area: (item.layoutWeight / totalValue) * totalArea,
  }));

  const out: LayoutRect[] = [];
  let x = 0;
  let y = 0;
  let w = W;
  let h = H;

  const worstRatio = (row: typeof scaled, side: number) => {
    if (row.length === 0 || side <= 0) return Infinity;
    const sum = row.reduce((acc, r) => acc + r.area, 0);
    let maxA = 0;
    let minA = Infinity;
    for (const r of row) {
      if (r.area > maxA) maxA = r.area;
      if (r.area < minA) minA = r.area;
    }
    if (minA <= 0) return Infinity;
    const s2 = side * side;
    const sum2 = sum * sum;
    return Math.max((s2 * maxA) / sum2, sum2 / (s2 * minA));
  };

  const commitRow = (row: typeof scaled) => {
    const sum = row.reduce((acc, r) => acc + r.area, 0);
    if (sum <= 0 || w <= 0 || h <= 0) return;

    if (w >= h) {
      const stripW = Math.min(w, sum / h);
      let cy = y;
      for (const r of row) {
        const rh = Math.min(y + h - cy, r.area / stripW);
        out.push({ x, y: cy, w: stripW, h: rh, item: r.item });
        cy += rh;
      }
      x += stripW;
      w = Math.max(0, w - stripW);
    } else {
      const stripH = Math.min(h, sum / w);
      let cx = x;
      for (const r of row) {
        const rw = Math.min(x + w - cx, r.area / stripH);
        out.push({ x: cx, y, w: rw, h: stripH, item: r.item });
        cx += rw;
      }
      y += stripH;
      h = Math.max(0, h - stripH);
    }
  };

  let row: typeof scaled = [];
  for (const node of scaled) {
    const side = Math.min(w, h);
    if (row.length === 0) {
      row.push(node);
    } else {
      const nextRow = [...row, node];
      if (worstRatio(nextRow, side) <= worstRatio(row, side)) {
        row = nextRow;
      } else {
        commitRow(row);
        row = [node];
      }
    }
  }
  if (row.length > 0) commitRow(row);

  return out;
}

export const TreemapChart: React.FC<TreemapChartProps> = ({
  entries,
  totalSize,
  isOverview,
  lang,
  dict,
  homeDir,
  hoveredPath,
  selectedPath = null,
  hideFooter = false,
  onHoverPath,
  onSelectEntry,
}) => {
  const { rects, tailFirstEntry } = useMemo(() => {
    const valid = entries.filter((e) => e.size > 0);
    const sum = valid.reduce((acc, e) => acc + e.size, 0) || totalSize || 1;

    const primary: TileItem[] = [];
    const tail: analyzecore.Entry[] = [];

    valid.forEach((entry, idx) => {
      const pct = (entry.size / sum) * 100;
      const isSelected = Boolean(selectedPath && entry.path === selectedPath);
      const keep = idx < 4 || (primary.length < 9 && pct >= 1.8) || isSelected;
      if (keep) {
        // Ensure a user-clicked small file always gets a readable visual tile while displaying its true size & %
        const visualFloor = isSelected ? Math.max(entry.size, sum * 0.055) : entry.size;
        primary.push({
          key: entry.path,
          entry,
          label: formatSpaceName(entry.name, isOverview, lang),
          path: entry.path,
          size: entry.size,
          layoutWeight: visualFloor,
          pct,
          swatch: getSpaceColor(idx),
          promoted: isSelected && idx >= 9,
        });
      } else {
        tail.push(entry);
      }
    });

    if (tail.length === 1) {
      const only = tail[0];
      primary.push({
        key: only.path,
        entry: only,
        label: formatSpaceName(only.name, isOverview, lang),
        path: only.path,
        size: only.size,
        layoutWeight: only.size,
        pct: (only.size / sum) * 100,
        swatch: getSpaceColor(primary.length),
      });
    } else if (tail.length > 1) {
      const tailSize = tail.reduce((acc, e) => acc + e.size, 0);
      primary.push({
        key: '__other_tail__',
        entry: null,
        tailCount: tail.length,
        label: lang === 'zh-CN' ? `其他（${tail.length} 项）` : `Other (${tail.length})`,
        path: '__other_tail__',
        size: tailSize,
        layoutWeight: tailSize,
        pct: (tailSize / sum) * 100,
        swatch: OTHER_SWATCH,
      });
    }

    const laid = squarifyLayout(primary, 100, 76).map((r) => ({
      ...r,
      y: (r.y / 76) * 100,
      h: (r.h / 76) * 100,
    }));

    return { rects: laid, tailFirstEntry: tail[0] ?? null };
  }, [entries, totalSize, isOverview, lang, selectedPath]);

  const effectivePath = hoveredPath ?? selectedPath;

  const activeRect = useMemo(
    () => (effectivePath ? rects.find((r) => r.item.path === effectivePath) ?? null : null),
    [effectivePath, rects]
  );

  return (
    <div className="flex h-full min-h-[320px] flex-col gap-2.5">
      <div className="relative min-h-0 flex-1">
        {rects.map((r) => {
          const it = r.item;
          const showFull = r.w > 18 && r.h > 17;
          const showCompact = !showFull && r.w > 11 && r.h > 10;
          const isSmallTile = r.w < 14 || r.h < 14;
          const isSelected = Boolean(selectedPath && selectedPath === it.path);
          const isHovered = Boolean(hoveredPath && hoveredPath === it.path);
          const isHighlighted = isHovered || isSelected;
          const isDimmed = effectivePath !== null && !isHighlighted;

          return (
            <button
              key={it.key}
              type="button"
              aria-pressed={isSelected}
              title={`${it.label} · ${formatBytes(it.size)} (${it.pct < 0.1 ? '<0.1' : it.pct.toFixed(1)}%)`}
              onMouseEnter={() => onHoverPath(it.path)}
              onMouseLeave={() => onHoverPath(null)}
              onFocus={() => onHoverPath(it.path)}
              onBlur={() => onHoverPath(null)}
              onClick={() => {
                if (it.entry) onSelectEntry(it.entry);
                else if (tailFirstEntry) onSelectEntry(tailFirstEntry);
              }}
              className="group absolute cursor-pointer p-[3px] text-left transition-all duration-150 focus:outline-none"
              style={{
                left: `${r.x}%`,
                top: `${r.y}%`,
                width: `${r.w}%`,
                height: `${r.h}%`,
                opacity: isDimmed ? 0.5 : 1,
                zIndex: isSelected ? 10 : isHovered ? 8 : 1,
              }}
            >
              <div
                className={`flex h-full w-full flex-col justify-between overflow-hidden transition-all duration-150 ${
                  isSmallTile ? 'rounded-lg px-2 py-1.5' : 'rounded-xl p-2.5'
                }`}
                style={{
                  background: isHighlighted ? it.swatch.fillHover : it.swatch.fill,
                  border: isSelected
                    ? `1.5px solid ${it.swatch.hex}`
                    : `1px solid ${isHovered ? it.swatch.borderHover : it.swatch.border}`,
                  boxShadow: isSelected
                    ? `0 0 0 2px rgba(${it.swatch.rgb}, 0.35), 0 10px 24px -8px rgba(${it.swatch.rgb}, 0.65)`
                    : isHovered
                      ? it.swatch.glow
                      : 'inset 0 1px 0 rgba(244, 246, 250, 0.08)',
                }}
              >
                {showFull ? (
                  <>
                    <div className="flex min-w-0 items-center justify-between gap-1.5">
                      <div className="flex min-w-0 items-center gap-1.5">
                        <span
                          className="h-2 w-2 shrink-0 rounded-full"
                          style={{ background: it.swatch.hex, boxShadow: `0 0 8px rgba(${it.swatch.rgb}, 0.75)` }}
                        />
                        {it.entry ? (
                          it.entry.is_dir ? (
                            <Folder className="h-3.5 w-3.5 shrink-0 opacity-85" style={{ color: it.swatch.hex }} />
                          ) : (
                            <FileText className="h-3.5 w-3.5 shrink-0 opacity-85" style={{ color: it.swatch.hex }} />
                          )
                        ) : (
                          <Layers className="h-3.5 w-3.5 shrink-0 opacity-80" style={{ color: it.swatch.hex }} />
                        )}
                        <span className="truncate text-xs font-semibold text-[#F4F6FA]">{it.label}</span>
                      </div>
                      {isSelected && (
                        <span
                          className="shrink-0 rounded-full px-1.5 py-0.5 text-[9.5px] font-semibold"
                          style={{ background: 'rgba(19, 26, 43, 0.68)', color: it.swatch.hex }}
                        >
                          {lang === 'zh-CN' ? '已选中' : 'Selected'}
                        </span>
                      )}
                    </div>
                    <div className="flex items-baseline justify-between gap-1 tabular-nums">
                      <span className="text-sm font-semibold text-[#F4F6FA]">{formatBytes(it.size)}</span>
                      <span className="text-[11px] font-medium" style={{ color: 'rgba(244, 246, 250, 0.78)' }}>
                        {it.pct >= 1 ? `${it.pct.toFixed(0)}%` : '<1%'}
                      </span>
                    </div>
                  </>
                ) : showCompact ? (
                  <div className="flex h-full flex-col justify-between overflow-hidden">
                    <div className="flex min-w-0 items-center gap-1">
                      <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ background: it.swatch.hex }} />
                      <span className="truncate text-[10.5px] font-medium text-[#F4F6FA]">{it.label}</span>
                    </div>
                    {r.h > 14 && (
                      <span className="truncate text-[10px] font-medium tabular-nums text-[#F4F6FA]/80">
                        {formatBytes(it.size)}
                      </span>
                    )}
                  </div>
                ) : null}
              </div>
            </button>
          );
        })}
      </div>

      {/* Subtle single-line inspection footer (hidden when parent shows full File Inspector Card) */}
      {!hideFooter && (
        <div
          className="flex h-8 shrink-0 items-center justify-between gap-3 rounded-xl px-3 text-[11.5px]"
          style={{ background: 'rgba(244, 246, 250, 0.05)', border: '1px solid var(--border-hairline)' }}
        >
          {activeRect ? (
            <>
              <div className="flex min-w-0 items-center gap-2">
                <span
                  className="h-2.5 w-2.5 shrink-0 rounded-full"
                  style={{ background: activeRect.item.swatch.hex }}
                />
                <span className="shrink-0 font-semibold text-[#F4F6FA]">{activeRect.item.label}</span>
                {activeRect.item.entry && (
                  <span className="truncate font-mono text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                    {shortenHome(activeRect.item.entry.path, homeDir)}
                  </span>
                )}
              </div>
              <div className="flex shrink-0 items-center gap-2.5 tabular-nums">
                <span className="font-semibold text-[#F4F6FA]">
                  {formatBytes(activeRect.item.size)} · {activeRect.item.pct < 0.1 ? '<0.1' : activeRect.item.pct.toFixed(1)}%
                </span>
                {activeRect.item.entry && (
                  <span className="hidden text-[10.5px] xl:inline" style={{ color: 'var(--text-secondary)' }}>
                    {activeRect.item.entry.is_dir ? dict.space.clickToOpen : dict.space.clickToLocate}
                  </span>
                )}
              </div>
            </>
          ) : (
            <div className="flex w-full items-center justify-between" style={{ color: 'var(--text-muted)' }}>
              <span>{lang === 'zh-CN' ? '点击目录进入，点击文件可高亮查看占比与详情' : dict.space.clickToOpen}</span>
              <span className="font-medium tabular-nums" style={{ color: 'var(--text-secondary)' }}>
                {formatBytes(totalSize)}
              </span>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
