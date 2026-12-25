import { Lang } from '../i18n';

export type WeatherMode = 'auto' | 'starry' | 'snow' | 'rain' | 'mist';
export type ActiveWeather = 'starry' | 'snow' | 'rain' | 'mist';

/**
 * Resolves active weather from user setting or natural 4-period diurnal schedule:
 * - 05:30–09:30: Morning Mist (晨雾)
 * - 09:30–17:30: Snow (下雪)
 * - 17:30–20:30: Rain (下雨)
 * - 20:30–05:30: Starry Night (晴朗星夜)
 */
export function resolveWeather(mode: string | undefined, now = new Date()): ActiveWeather {
  if (mode === 'starry' || mode === 'snow' || mode === 'rain' || mode === 'mist') {
    return mode;
  }
  const mins = now.getHours() * 60 + now.getMinutes();
  if (mins >= 330 && mins < 570) return 'mist'; // 05:30 - 09:30
  if (mins >= 570 && mins < 1050) return 'snow'; // 09:30 - 17:30
  if (mins >= 1050 && mins < 1230) return 'rain'; // 17:30 - 20:30
  return 'starry';
}

/**
 * Night sleepy hours: 23:00 – 06:00 when idle and healthy.
 */
export function isSleepyHour(now = new Date()): boolean {
  const h = now.getHours();
  return h >= 23 || h < 6;
}

/**
 * Translates Mole's raw English statusDiagnosisLine() strings into natural Chinese
 * when the UI is in zh-CN mode.
 */
export function localizeDiagnosis(raw: string | undefined, lang: Lang): string {
  const s = (raw ?? '').trim();
  if (!s) return lang === 'zh-CN' ? '系统运行轻盈' : 'All clear';
  if (lang !== 'zh-CN') return s;

  if (s === 'All clear') return '系统运行轻盈';
  if (s === 'CPU load high') return '处理器负载偏高';
  if (s === 'Memory pressure high') return '内存压力偏高';
  if (s === 'CPU temperature high') return '处理器温度偏高';
  if (s === 'Disk I/O busy') return '磁盘读写繁忙';
  if (s === 'Battery health low') return '电池健康度偏低';
  if (s === 'Battery cycles high') return '电池循环次数偏高';
  if (s === 'SMART failing, back up now') return '硬盘健康异常，请立即备份';

  if (s.endsWith(' high CPU')) {
    const proc = s.slice(0, -' high CPU'.length);
    return `${proc} 占用 CPU 过高`;
  }
  if (s.endsWith(' memory pressure')) {
    const proc = s.slice(0, -' memory pressure'.length);
    return `${proc} 占用内存较高`;
  }
  if (s.startsWith('Disk low, ') && s.endsWith(' free')) {
    const free = s.slice('Disk low, '.length, -' free'.length);
    return `磁盘空间告急，仅剩 ${free}`;
  }
  if (s.startsWith('Battery condition: ')) {
    const cond = s.slice('Battery condition: '.length);
    return `电池状态提示：${cond}`;
  }
  if (s.includes(':')) {
    // HealthScoreMsg fallback like "High CPU: ..."
    return s
      .replace(/High CPU/gi, 'CPU 偏高')
      .replace(/High Memory/gi, '内存偏高')
      .replace(/Low Disk/gi, '磁盘空间不足')
      .replace(/High Temp/gi, '温度偏高')
      .replace(/Battery/gi, '电池');
  }
  return s;
}
