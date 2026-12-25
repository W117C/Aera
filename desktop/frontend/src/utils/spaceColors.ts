import { ClipboardSetText } from '../../wailsjs/runtime/runtime';
import { Lang } from '../i18n';

export interface SpaceSwatch {
  hex: string;
  rgb: string;
  fill: string;
  fillHover: string;
  border: string;
  borderHover: string;
  glow: string;
}

const RAW_SWATCHES: Array<{ hex: string; rgb: string }> = [
  { hex: '#67A7F5', rgb: '103, 167, 245' }, // Glacier Blue
  { hex: '#5FB89A', rgb: '95, 184, 154' },  // Safe Pine
  { hex: '#E9A23B', rgb: '233, 162, 59' },  // Alert Amber
  { hex: '#F08A8A', rgb: '240, 138, 138' }, // Blush Rose
  { hex: '#A68DF2', rgb: '166, 141, 242' }, // Twilight Lavender
  { hex: '#56C2CF', rgb: '86, 194, 207' },  // Arctic Cyan
  { hex: '#EC9C6A', rgb: '236, 156, 106' }, // Warm Apricot
  { hex: '#88C97E', rgb: '136, 201, 126' }, // Meadow Sage
  { hex: '#D985B4', rgb: '217, 133, 180' }, // Dusty Mauve
  { hex: '#8BA3DE', rgb: '139, 163, 222' }, // Frost Periwinkle
];

export const SPACE_PALETTE: SpaceSwatch[] = RAW_SWATCHES.map(({ hex, rgb }) => ({
  hex,
  rgb,
  fill: `linear-gradient(148deg, rgba(${rgb}, 0.30) 0%, rgba(${rgb}, 0.14) 100%)`,
  fillHover: `linear-gradient(148deg, rgba(${rgb}, 0.44) 0%, rgba(${rgb}, 0.22) 100%)`,
  border: `rgba(${rgb}, 0.50)`,
  borderHover: `rgba(${rgb}, 0.90)`,
  glow: `0 0 0 1px rgba(${rgb}, 0.35), 0 10px 22px -10px rgba(${rgb}, 0.55)`,
}));

export function getSpaceColor(index: number): SpaceSwatch {
  return SPACE_PALETTE[Math.abs(index) % SPACE_PALETTE.length];
}

const OVERVIEW_ZH_LABELS: Record<string, string> = {
  Home: '主目录',
  Applications: '应用程序',
  'User Library': '用户资源库',
  'System Library': '系统资源库',
  Developer: '开发者数据',
  Trash: '废纸篓',
  Volumes: '外接卷宗',
  'Users Shared': '共享用户',
  'Application Caches': '应用缓存',
  'iOS Backups': 'iOS 备份',
  'System Logs': '系统日志',
  'Homebrew Cache': 'Homebrew 缓存',
  'uv Cache': 'uv 缓存',
  'npm Cache': 'npm 缓存',
  'Yarn Cache': 'Yarn 缓存',
  'pnpm Store': 'pnpm 缓存',
  'Go Cache': 'Go 缓存',
  'Cargo Cache': 'Cargo 缓存',
  'Docker Data': 'Docker 数据',
  Mail: '邮件数据',
  Messages: '信息附件',
  Docker: 'Docker 镜像',
  Xcode: 'Xcode 产物',
};

export function formatSpaceName(name: string, isOverview: boolean, lang: Lang): string {
  if (!isOverview || lang !== 'zh-CN') return name;
  return OVERVIEW_ZH_LABELS[name] ?? name;
}

function legacyCopyFallback(text: string): boolean {
  if (typeof document === 'undefined') return false;
  const previousFocus = document.activeElement as HTMLElement | null;
  const field = document.createElement('textarea');
  field.value = text;
  field.setAttribute('readonly', '');
  field.style.cssText = 'position:fixed;inset-block-start:0;opacity:0;pointer-events:none';
  document.body.append(field);
  field.select();
  try {
    return document.execCommand('copy');
  } catch {
    return false;
  } finally {
    field.remove();
    previousFocus?.focus?.({ preventScroll: true });
  }
}

export async function copyPathToClipboard(text: string): Promise<boolean> {
  if (!text) return false;
  try {
    const ok = await ClipboardSetText(text);
    if (ok) return true;
  } catch {
    // Non-Wails preview or fallback path
  }
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall through to legacy fallback
  }
  return legacyCopyFallback(text);
}
