export function formatBytes(bytes: number | undefined | null): string {
  if (bytes === undefined || bytes === null || Number.isNaN(bytes) || bytes < 0) {
    return '—';
  }
  if (bytes === 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let val = bytes;
  let idx = 0;
  while (val >= 1000 && idx < units.length - 1) {
    val /= 1000;
    idx++;
  }
  const digits = idx >= 3 ? 2 : idx >= 2 ? 1 : 0;
  return `${val.toFixed(digits)} ${units[idx]}`;
}

/** Binary GiB/MiB formatter matching macOS Activity Monitor for RAM (e.g. 8 GiB -> "8 GB"). */
export function formatRAMBytes(bytes: number | undefined | null): string {
  if (bytes === undefined || bytes === null || Number.isNaN(bytes) || bytes < 0) {
    return '—';
  }
  if (bytes === 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let val = bytes;
  let idx = 0;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  // Exact physical RAM totals (8 GB, 16 GB, 24 GB, 32 GB, 64 GB) render cleanly without .00
  if (idx >= 3 && Math.abs(val - Math.round(val)) < 0.02) {
    return `${Math.round(val)} ${units[idx]}`;
  }
  const digits = idx >= 3 ? 2 : idx >= 2 ? 0 : 0;
  return `${val.toFixed(digits)} ${units[idx]}`;
}

export function formatDuration(ms: number | undefined): string {
  if (!ms || ms < 0) return '0.0s';
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

export function shortenHome(path: string, homeDir: string): string {
  if (!path) return '';
  if (homeDir && path.startsWith(homeDir + '/')) {
    return '~' + path.slice(homeDir.length);
  }
  if (homeDir && path === homeDir) {
    return '~';
  }
  return path;
}

export function formatRateMBs(mbPerSec: number | undefined): string {
  if (!mbPerSec || mbPerSec <= 0.001) return '0 KB/s';
  if (mbPerSec < 1) {
    return `${(mbPerSec * 1024).toFixed(0)} KB/s`;
  }
  return `${mbPerSec.toFixed(2)} MB/s`;
}
