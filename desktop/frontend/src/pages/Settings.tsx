import React, { useState } from 'react';
import {
  ArrowLeft,
  Check,
  CloudFog,
  CloudRain,
  FolderOpen,
  FolderPlus,
  Info,
  Plus,
  Shield,
  SlidersHorizontal,
  Snowflake,
  Sparkles,
  Trash2,
} from 'lucide-react';
import { macos, main, prefs, services } from '../../wailsjs/go/models';
import { Dict } from '../i18n';
import { shortenHome } from '../utils/format';
import { MascotStage } from '../components/MascotStage';

type SettingsTab = 'appearance' | 'system' | 'rules' | 'about';
type RulesSubTab = 'whitelist' | 'purge';

interface SettingsPageProps {
  dict: Dict;
  homeDir: string;
  appInfo: main.AppInfo | null;
  preferences: prefs.Preferences;
  fda: macos.FDAStatus | null;
  whitelist: services.WhitelistConfig | null;
  onBack: () => void;
  onSavePreferences: (next: prefs.Preferences) => Promise<void>;
  onRecheckFDA: () => void;
  onOpenFDASettings: () => void;
  onAddWhitelist: (pattern: string) => Promise<void>;
  onRemoveWhitelist: (pattern: string) => Promise<void>;
  onSavePurgePaths: (paths: string[]) => Promise<void>;
  onSelectDirectory: (title: string) => Promise<string>;
  onReveal: (path: string) => void;
  onTestWatchdog?: () => Promise<string>;
}

export const SettingsPage: React.FC<SettingsPageProps> = ({
  dict,
  homeDir,
  appInfo,
  preferences,
  fda,
  whitelist,
  onBack,
  onSavePreferences,
  onRecheckFDA,
  onOpenFDASettings,
  onAddWhitelist,
  onRemoveWhitelist,
  onSavePurgePaths,
  onSelectDirectory,
  onReveal,
  onTestWatchdog,
}) => {
  const [activeTab, setActiveTab] = useState<SettingsTab>('appearance');
  const [rulesTab, setRulesTab] = useState<RulesSubTab>('whitelist');
  const [newRule, setNewRule] = useState('');
  const [newPurgePath, setNewPurgePath] = useState('');
  const [testingWatchdog, setTestingWatchdog] = useState(false);
  const [watchdogMsg, setWatchdogMsg] = useState('');
  const [copiedResetCmd, setCopiedResetCmd] = useState(false);

  const fdaResetCmd = 'tccutil reset SystemPolicyAllFiles io.aera.desktop';
  const handleCopyFDAReset = () => {
    void navigator.clipboard?.writeText(fdaResetCmd).then(() => {
      setCopiedResetCmd(true);
      window.setTimeout(() => setCopiedResetCmd(false), 1800);
    });
  };

  const updatePref = (patch: Partial<prefs.Preferences>) => {
    void onSavePreferences(prefs.Preferences.createFrom({ ...preferences, ...patch }));
  };

  const handleAddRule = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newRule.trim()) return;
    await onAddWhitelist(newRule.trim());
    setNewRule('');
  };

  const handlePickWhitelistFolder = async () => {
    const picked = await onSelectDirectory(dict.settings.whitelist);
    if (picked) {
      await onAddWhitelist(shortenHome(picked, homeDir));
    }
  };

  const handleAddPurgePath = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newPurgePath.trim()) return;
    const current = whitelist?.purge_paths ?? [];
    if (!current.includes(newPurgePath.trim())) {
      await onSavePurgePaths([...current, newPurgePath.trim()]);
    }
    setNewPurgePath('');
  };

  const handlePickPurgeFolder = async () => {
    const picked = await onSelectDirectory(dict.settings.purgePaths);
    if (picked) {
      const normalized = shortenHome(picked, homeDir);
      const current = whitelist?.purge_paths ?? [];
      if (!current.includes(normalized)) {
        await onSavePurgePaths([...current, normalized]);
      }
    }
  };

  const weatherMode = preferences.weather_mode || 'auto';
  const isAutoWeather = weatherMode === 'auto';

  const navItems: Array<{ id: SettingsTab; label: string; icon: React.ReactNode }> = [
    { id: 'appearance', label: dict.settings.tabAppearance, icon: <Sparkles className="h-4 w-4" /> },
    { id: 'system', label: dict.settings.tabSystem, icon: <Shield className="h-4 w-4" /> },
    { id: 'rules', label: dict.settings.tabRules, icon: <SlidersHorizontal className="h-4 w-4" /> },
    { id: 'about', label: dict.settings.tabAbout, icon: <Info className="h-4 w-4" /> },
  ];

  const weatherScenes = [
    {
      id: 'starry' as const,
      label: dict.settings.weatherStarry,
      icon: <Sparkles className="h-3.5 w-3.5" />,
      bg: 'radial-gradient(circle at 75% 22%, rgba(166, 141, 242, 0.28), transparent 55%), linear-gradient(150deg, #101729 0%, #1a2440 100%)',
      dots: [
        { x: '18%', y: '24%', s: 2.5, o: 0.9 },
        { x: '44%', y: '18%', s: 1.8, o: 0.65 },
        { x: '72%', y: '34%', s: 3, o: 0.95 },
        { x: '84%', y: '16%', s: 2, o: 0.7 },
        { x: '58%', y: '52%', s: 2, o: 0.55 },
      ],
    },
    {
      id: 'snow' as const,
      label: dict.settings.weatherSnow,
      icon: <Snowflake className="h-3.5 w-3.5" />,
      bg: 'radial-gradient(circle at 25% 15%, rgba(244, 246, 250, 0.22), transparent 55%), linear-gradient(150deg, #172138 0%, #243456 100%)',
      dots: [
        { x: '14%', y: '22%', s: 4, o: 0.85 },
        { x: '36%', y: '44%', s: 2.5, o: 0.65 },
        { x: '62%', y: '20%', s: 3.5, o: 0.9 },
        { x: '80%', y: '48%', s: 4.5, o: 0.75 },
        { x: '50%', y: '64%', s: 2.5, o: 0.5 },
      ],
    },
    {
      id: 'rain' as const,
      label: dict.settings.weatherRain,
      icon: <CloudRain className="h-3.5 w-3.5" />,
      bg: 'radial-gradient(circle at 70% 20%, rgba(103, 167, 245, 0.24), transparent 55%), linear-gradient(155deg, #101829 0%, #192942 100%)',
      streaks: [
        { x: '20%', y: '14%', h: 16 },
        { x: '42%', y: '28%', h: 12 },
        { x: '66%', y: '16%', h: 18 },
        { x: '82%', y: '32%', h: 14 },
      ],
    },
    {
      id: 'mist' as const,
      label: dict.settings.weatherMist,
      icon: <CloudFog className="h-3.5 w-3.5" />,
      bg: 'radial-gradient(ellipse at 50% 85%, rgba(210, 224, 245, 0.28), transparent 65%), linear-gradient(155deg, #1f2c46 0%, #2c3e5e 100%)',
      mist: true,
    },
  ];

  return (
    <div className="mx-auto flex h-full w-full max-w-5xl flex-col gap-3.5">
      {/* Compact Header */}
      <div className="flex items-center gap-3">
        <button
          type="button"
          onClick={onBack}
          className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-medium transition hover:bg-[var(--bg-hover)]"
        >
          <ArrowLeft className="h-3.5 w-3.5" />
          {dict.nav.back}
        </button>
        <span className="aera-legible text-sm font-semibold">{dict.settings.title}</span>
      </div>

      {/* macOS Split-Pane Settings Layout */}
      <div className="grid min-h-0 flex-1 grid-cols-1 gap-3.5 md:grid-cols-[210px_1fr]">
        {/* Left Navigation Rail */}
        <aside className="aera-card flex flex-row gap-1 overflow-x-auto rounded-3xl p-2.5 md:flex-col md:overflow-x-visible">
          {navItems.map((item) => {
            const active = activeTab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setActiveTab(item.id)}
                className="flex shrink-0 cursor-pointer items-center gap-2.5 rounded-2xl px-3.5 py-2.5 text-left text-xs font-medium transition"
                style={{
                  background: active ? 'rgba(244, 246, 250, 0.14)' : 'transparent',
                  color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                  boxShadow: active ? 'inset 0 1px 0 rgba(244, 246, 250, 0.10)' : 'none',
                }}
              >
                <span style={{ opacity: active ? 1 : 0.72 }}>{item.icon}</span>
                <span>{item.label}</span>
              </button>
            );
          })}
        </aside>

        {/* Right Detail Panel */}
        <div className="aera-card aera-scroll min-h-0 flex-1 overflow-y-auto rounded-3xl p-5">
          {/* TAB 1: Appearance & Atmosphere */}
          {activeTab === 'appearance' && (
            <div className="space-y-5">
              {/* Auto Weather Toggle Row */}
              <div
                className="flex items-center justify-between gap-4 pb-4"
                style={{ borderBottom: '1px solid var(--border-hairline)' }}
              >
                <div>
                  <div className="text-xs font-semibold text-[#F4F6FA]">{dict.settings.weatherAuto}</div>
                  <div className="mt-0.5 text-[11.5px]" style={{ color: 'var(--text-secondary)' }}>
                    {dict.settings.weatherAutoDesc}
                  </div>
                </div>
                <input
                  type="checkbox"
                  {...({ switch: '' } as React.InputHTMLAttributes<HTMLInputElement>)}
                  aria-label={dict.settings.weatherAuto}
                  checked={isAutoWeather}
                  onChange={(e) => updatePref({ weather_mode: e.target.checked ? 'auto' : 'snow' })}
                  className="aera-switch"
                />
              </div>

              {/* Visual 4-Weather Scene Cards */}
              <div>
                <div className="mb-2.5 text-xs font-semibold text-[#F4F6FA]">{dict.settings.weather}</div>
                <div className="grid grid-cols-2 gap-3">
                  {weatherScenes.map((scene) => {
                    const selected = !isAutoWeather && weatherMode === scene.id;
                    return (
                      <button
                        key={scene.id}
                        type="button"
                        onClick={() => updatePref({ weather_mode: scene.id })}
                        className="group relative flex h-24 cursor-pointer flex-col justify-between overflow-hidden rounded-2xl p-3 text-left transition-all"
                        style={{
                          background: scene.bg,
                          border: selected
                            ? '1.5px solid var(--c-pine)'
                            : '1px solid var(--border-hairline)',
                          boxShadow: selected
                            ? '0 0 0 1px rgba(95, 184, 154, 0.35), 0 8px 20px -10px rgba(95, 184, 154, 0.45)'
                            : 'none',
                        }}
                      >
                        {/* Miniature visual atmosphere preview */}
                        <div className="pointer-events-none absolute inset-0 overflow-hidden">
                          {scene.dots?.map((d, i) => (
                            <span
                              key={i}
                              className="absolute rounded-full bg-[#F4F6FA]"
                              style={{ left: d.x, top: d.y, width: d.s, height: d.s, opacity: d.o }}
                            />
                          ))}
                          {scene.streaks?.map((s, i) => (
                            <span
                              key={i}
                              className="absolute w-[1.5px] rounded-full bg-[#F4F6FA]/45"
                              style={{ left: s.x, top: s.y, height: s.h, transform: 'rotate(12deg)' }}
                            />
                          ))}
                          {scene.mist && (
                            <div
                              className="absolute inset-x-0 bottom-0 h-10 blur-md"
                              style={{
                                background:
                                  'linear-gradient(180deg, rgba(244,246,250,0) 0%, rgba(244,246,250,0.22) 100%)',
                              }}
                            />
                          )}
                        </div>

                        <div className="relative z-10 flex items-center justify-between">
                          <span className="text-[#F4F6FA]/85">{scene.icon}</span>
                          {selected && (
                            <span
                              className="flex h-5 w-5 items-center justify-center rounded-full"
                              style={{ background: 'var(--c-pine)', color: '#131A2B' }}
                            >
                              <Check className="h-3 w-3 stroke-[2.8]" />
                            </span>
                          )}
                        </div>

                        <span className="relative z-10 text-xs font-semibold text-[#F4F6FA]">
                          {scene.label}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Language Row */}
              <div
                className="flex items-center justify-between gap-4 pt-4"
                style={{ borderTop: '1px solid var(--border-hairline)' }}
              >
                <span className="text-xs font-semibold text-[#F4F6FA]">{dict.settings.language}</span>
                <div className="aera-pill-bar flex rounded-full p-0.5 text-xs">
                  {(
                    [
                      { id: 'auto', label: dict.settings.auto },
                      { id: 'zh-CN', label: '中文' },
                      { id: 'en-US', label: 'EN' },
                    ] as const
                  ).map((item) => {
                    const active = preferences.language === item.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => updatePref({ language: item.id })}
                        className="cursor-pointer rounded-full px-3.5 py-1 font-medium transition"
                        style={{
                          background: active ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                          color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                        }}
                      >
                        {item.label}
                      </button>
                    );
                  })}
                </div>
              </div>
            </div>
          )}

          {/* TAB 2: System & Access */}
          {activeTab === 'system' && (
            <div className="space-y-4">
              {/* Full Disk Access */}
              <div
                className="flex flex-wrap items-center justify-between gap-4 rounded-2xl p-4"
                style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-[#F4F6FA]">{dict.settings.permissions}</span>
                    <span
                      className="rounded-full px-2 py-0.5 text-[10.5px] font-medium"
                      style={{
                        background: fda?.granted ? 'var(--status-ok-bg)' : 'var(--status-warn-bg)',
                        color: fda?.granted ? 'var(--status-ok)' : 'var(--status-warn)',
                      }}
                    >
                      {fda?.granted ? dict.fda.granted : dict.fda.denied}
                    </span>
                  </div>
                  <div className="mt-1 text-[11.5px]" style={{ color: 'var(--text-secondary)' }}>
                    {dict.settings.permissionsDesc}
                  </div>
                  {fda && !fda.granted && (
                    <div className="mt-1.5 space-y-1 text-[10.5px]" style={{ color: 'var(--text-muted)' }}>
                      <div>
                        若系统设置中点「−」删不掉旧条目或重加仍未生效（常见于 ad-hoc 重编后 TCC 残留旧签名记录），可在终端执行官方重置命令后重新添加当前应用：
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <code
                          className="rounded px-2 py-0.5 font-mono text-[10px]"
                          style={{ background: 'rgba(14, 20, 35, 0.72)', color: 'var(--text-secondary)' }}
                        >
                          {fdaResetCmd}
                        </code>
                        <button
                          type="button"
                          onClick={handleCopyFDAReset}
                          className="cursor-pointer rounded-full px-2.5 py-0.5 text-[10px] font-medium transition hover:bg-[var(--bg-hover)]"
                          style={{ background: 'rgba(244, 246, 250, 0.08)', color: 'var(--text-primary)' }}
                        >
                          {copiedResetCmd ? '已复制命令' : '复制重置命令'}
                        </button>
                      </div>
                      {fda.app_bundle_path && (
                        <div className="truncate opacity-80">当前运行：{shortenHome(fda.app_bundle_path, homeDir)}</div>
                      )}
                    </div>
                  )}
                </div>

                <div className="flex shrink-0 items-center gap-2">
                  <button
                    type="button"
                    onClick={onRecheckFDA}
                    className="aera-btn-secondary cursor-pointer rounded-full px-3.5 py-1.5 text-xs font-medium transition hover:bg-[var(--bg-hover)]"
                  >
                    {dict.fda.recheck}
                  </button>
                  <button
                    type="button"
                    onClick={onOpenFDASettings}
                    className="aera-btn-primary cursor-pointer rounded-full px-4 py-1.5 text-xs font-semibold transition hover:opacity-90"
                  >
                    {dict.fda.open}
                  </button>
                </div>
              </div>

              {/* Standalone Native Menu Bar Helper */}
              <div
                className="rounded-2xl p-4"
                style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
              >
                <label className="flex cursor-pointer items-center justify-between gap-4">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-semibold text-[#F4F6FA]">独立菜单栏助手</span>
                      <span
                        className="rounded-full px-2 py-0.5 text-[10.5px] font-medium"
                        style={{ background: 'var(--status-ok-bg)', color: 'var(--status-ok)' }}
                      >
                        原生 · 零 WebView
                      </span>
                    </div>
                    <div className="mt-1 text-[11.5px]" style={{ color: 'var(--text-secondary)' }}>
                      主窗口关闭即彻底释放内存；点击顶栏月牙图标展开实时状态面板或随时唤起主界面。
                    </div>
                  </div>
                  <input
                    type="checkbox"
                    {...({ switch: '' } as React.InputHTMLAttributes<HTMLInputElement>)}
                    checked={preferences.menu_bar_enabled}
                    onChange={(e) => updatePref({ menu_bar_enabled: e.target.checked })}
                    className="aera-switch shrink-0"
                  />
                </label>

                {preferences.menu_bar_enabled && (
                  <label
                    className="mt-3 flex cursor-pointer items-center justify-between gap-4 border-t pt-3"
                    style={{ borderColor: 'var(--border-hairline)' }}
                  >
                    <div className="min-w-0 flex-1">
                      <div className="text-xs font-medium text-[#F4F6FA]">顶栏显示实时 CPU / 内存数字</div>
                      <div className="mt-0.5 text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                        关闭时仅显示图标且后台 0% CPU；开启后每 10 秒采样一次。
                      </div>
                    </div>
                    <input
                      type="checkbox"
                      {...({ switch: '' } as React.InputHTMLAttributes<HTMLInputElement>)}
                      checked={Boolean(preferences.menu_bar_show_metrics)}
                      onChange={(e) => updatePref({ menu_bar_show_metrics: e.target.checked })}
                      className="aera-switch shrink-0"
                    />
                  </label>
                )}
              </div>

              {/* Zero-Resident launchd Watchdog */}
              <div
                className="rounded-2xl p-4"
                style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
              >
                <label className="flex cursor-pointer items-center justify-between gap-4">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-semibold text-[#F4F6FA]">定时巡检提醒</span>
                      <span
                        className="rounded-full px-2 py-0.5 text-[10.5px] font-medium"
                        style={{ background: 'rgba(244, 246, 250, 0.1)', color: 'var(--text-secondary)' }}
                      >
                        launchd · 平时 0 MB
                      </span>
                    </div>
                    <div className="mt-1 text-[11.5px]" style={{ color: 'var(--text-secondary)' }}>
                      由 macOS 系统定时唤起检查磁盘余量与内存压力，异常时发通知并立即退出。
                    </div>
                  </div>
                  <input
                    type="checkbox"
                    {...({ switch: '' } as React.InputHTMLAttributes<HTMLInputElement>)}
                    checked={Boolean(preferences.watchdog_enabled)}
                    onChange={(e) => updatePref({ watchdog_enabled: e.target.checked })}
                    className="aera-switch shrink-0"
                  />
                </label>

                {preferences.watchdog_enabled && (
                  <div
                    className="mt-3 space-y-3 border-t pt-3"
                    style={{ borderColor: 'var(--border-hairline)' }}
                  >
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <span className="text-xs text-[#F4F6FA]/85">巡检频率</span>
                      <div className="aera-pill-bar inline-flex rounded-full p-0.5 text-[11.5px]">
                        {[1, 6, 12, 24].map((h) => {
                          const active = (preferences.watchdog_interval_hours || 6) === h;
                          return (
                            <button
                              key={h}
                              type="button"
                              onClick={() => updatePref({ watchdog_interval_hours: h })}
                              className="cursor-pointer rounded-full px-3 py-1 font-medium transition"
                              style={{
                                background: active ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                                color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                              }}
                            >
                              每 {h} 小时
                            </button>
                          );
                        })}
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <span className="text-xs text-[#F4F6FA]/85">磁盘余量低于时提醒</span>
                      <div className="aera-pill-bar inline-flex rounded-full p-0.5 text-[11.5px]">
                        {[10, 15, 25, 50].map((gb) => {
                          const active = (preferences.watchdog_min_free_gb || 15) === gb;
                          return (
                            <button
                              key={gb}
                              type="button"
                              onClick={() => updatePref({ watchdog_min_free_gb: gb })}
                              className="cursor-pointer rounded-full px-3 py-1 font-medium transition"
                              style={{
                                background: active ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                                color: active ? 'var(--text-primary)' : 'var(--text-secondary)',
                              }}
                            >
                              {gb} GB
                            </button>
                          );
                        })}
                      </div>
                    </div>

                    {onTestWatchdog && (
                      <div className="flex flex-wrap items-center justify-between gap-3 pt-0.5">
                        <span className="text-[11px]" style={{ color: 'var(--text-secondary)' }}>
                          {watchdogMsg || '立即执行一次只读检测验证配置'}
                        </span>
                        <button
                          type="button"
                          disabled={testingWatchdog}
                          onClick={async () => {
                            setTestingWatchdog(true);
                            setWatchdogMsg('');
                            try {
                              const out = await onTestWatchdog();
                              setWatchdogMsg(out || '巡检正常，无需告警');
                            } catch (err) {
                              setWatchdogMsg(String(err));
                            } finally {
                              setTestingWatchdog(false);
                            }
                          }}
                          className="aera-btn-secondary cursor-pointer rounded-full px-3.5 py-1 text-xs font-medium transition hover:bg-[var(--bg-hover)] disabled:opacity-50"
                        >
                          {testingWatchdog ? '检测中…' : '立即试跑'}
                        </button>
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>
          )}

          {/* TAB 3: Cleanup Rules (Whitelist & Purge Roots with Native Folder Picker) */}
          {activeTab === 'rules' && (
            <div className="flex h-full flex-col gap-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="aera-pill-bar inline-flex rounded-full p-0.5 text-xs">
                  <button
                    type="button"
                    onClick={() => setRulesTab('whitelist')}
                    className="cursor-pointer rounded-full px-3.5 py-1 font-medium transition"
                    style={{
                      background: rulesTab === 'whitelist' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                      color: rulesTab === 'whitelist' ? 'var(--text-primary)' : 'var(--text-secondary)',
                    }}
                  >
                    {dict.settings.whitelist} · {whitelist?.clean_patterns.length ?? 0}
                  </button>
                  <button
                    type="button"
                    onClick={() => setRulesTab('purge')}
                    className="cursor-pointer rounded-full px-3.5 py-1 font-medium transition"
                    style={{
                      background: rulesTab === 'purge' ? 'rgba(244, 246, 250, 0.16)' : 'transparent',
                      color: rulesTab === 'purge' ? 'var(--text-primary)' : 'var(--text-secondary)',
                    }}
                  >
                    {dict.settings.purgePaths} · {whitelist?.purge_paths.length ?? 0}
                  </button>
                </div>

                {rulesTab === 'whitelist' && whitelist?.clean_file_path && (
                  <button
                    type="button"
                    onClick={() => onReveal(whitelist.clean_file_path)}
                    className="flex cursor-pointer items-center gap-1.5 rounded-full px-2.5 py-1 font-mono text-[11px] transition hover:bg-[var(--bg-subtle)]"
                    style={{ color: 'var(--text-secondary)' }}
                  >
                    <FolderOpen className="h-3.5 w-3.5" />
                    ~/.config/mole/whitelist
                  </button>
                )}
              </div>

              <div className="text-[11.5px]" style={{ color: 'var(--text-secondary)' }}>
                {rulesTab === 'whitelist' ? dict.settings.whitelistDesc : dict.settings.purgePathsDesc}
              </div>

              {rulesTab === 'whitelist' ? (
                <>
                  <form onSubmit={handleAddRule} className="flex flex-wrap items-center gap-2">
                    <input
                      type="text"
                      value={newRule}
                      onChange={(e) => setNewRule(e.target.value)}
                      placeholder={dict.settings.whitelistPlaceholder}
                      className="min-w-[180px] flex-1 rounded-xl px-3 py-2 font-mono text-xs text-[#F4F6FA] outline-none placeholder:text-[#F4F6FA]/35"
                      style={{
                        background: 'rgba(13, 18, 32, 0.45)',
                        border: '1px solid var(--border-hairline)',
                      }}
                    />
                    <button
                      type="button"
                      onClick={() => void handlePickWhitelistFolder()}
                      className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-xl px-3 py-2 text-xs font-medium transition hover:bg-[var(--bg-hover)]"
                    >
                      <FolderPlus className="h-3.5 w-3.5" />
                      {dict.settings.chooseFolder}
                    </button>
                    <button
                      type="submit"
                      disabled={!newRule.trim()}
                      className="aera-btn-primary flex cursor-pointer items-center gap-1 rounded-xl px-3.5 py-2 text-xs font-semibold transition hover:opacity-90 disabled:opacity-40"
                    >
                      <Plus className="h-3.5 w-3.5" />
                      {dict.settings.add}
                    </button>
                  </form>

                  <div className="space-y-1.5">
                    {!whitelist || whitelist.clean_patterns.length === 0 ? (
                      <div
                        className="rounded-2xl py-8 text-center text-xs"
                        style={{ background: 'var(--bg-subtle)', color: 'var(--text-muted)' }}
                      >
                        {dict.settings.noRules}
                      </div>
                    ) : (
                      whitelist.clean_patterns.map((pattern) => (
                        <div
                          key={pattern}
                          className="group flex items-center justify-between gap-2 rounded-xl px-3.5 py-2 text-xs transition hover:bg-[var(--bg-hover)]"
                          style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
                        >
                          <span className="selectable truncate font-mono text-[#F4F6FA]/90">{pattern}</span>
                          <button
                            type="button"
                            onClick={() => onRemoveWhitelist(pattern)}
                            className="cursor-pointer rounded-md p-1 opacity-60 transition hover:opacity-100"
                            style={{ color: 'var(--status-danger)' }}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      ))
                    )}
                  </div>
                </>
              ) : (
                <>
                  <form onSubmit={handleAddPurgePath} className="flex flex-wrap items-center gap-2">
                    <input
                      type="text"
                      value={newPurgePath}
                      onChange={(e) => setNewPurgePath(e.target.value)}
                      placeholder={dict.settings.purgePlaceholder}
                      className="min-w-[180px] flex-1 rounded-xl px-3 py-2 font-mono text-xs text-[#F4F6FA] outline-none placeholder:text-[#F4F6FA]/35"
                      style={{
                        background: 'rgba(13, 18, 32, 0.45)',
                        border: '1px solid var(--border-hairline)',
                      }}
                    />
                    <button
                      type="button"
                      onClick={() => void handlePickPurgeFolder()}
                      className="aera-btn-secondary flex cursor-pointer items-center gap-1.5 rounded-xl px-3 py-2 text-xs font-medium transition hover:bg-[var(--bg-hover)]"
                    >
                      <FolderPlus className="h-3.5 w-3.5" />
                      {dict.settings.chooseFolder}
                    </button>
                    <button
                      type="submit"
                      disabled={!newPurgePath.trim()}
                      className="aera-btn-primary flex cursor-pointer items-center gap-1 rounded-xl px-3.5 py-2 text-xs font-semibold transition hover:opacity-90 disabled:opacity-40"
                    >
                      <Plus className="h-3.5 w-3.5" />
                      {dict.settings.add}
                    </button>
                  </form>

                  <div className="space-y-1.5">
                    {!whitelist || whitelist.purge_paths.length === 0 ? (
                      <div
                        className="rounded-2xl py-8 text-center text-xs"
                        style={{ background: 'var(--bg-subtle)', color: 'var(--text-muted)' }}
                      >
                        {dict.settings.noRules}
                      </div>
                    ) : (
                      whitelist.purge_paths.map((p) => (
                        <div
                          key={p}
                          className="group flex items-center justify-between gap-2 rounded-xl px-3.5 py-2 text-xs transition hover:bg-[var(--bg-hover)]"
                          style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
                        >
                          <span className="selectable truncate font-mono text-[#F4F6FA]/90">{p}</span>
                          <button
                            type="button"
                            onClick={() => onSavePurgePaths(whitelist.purge_paths.filter((x) => x !== p))}
                            className="cursor-pointer rounded-md p-1 opacity-60 transition hover:opacity-100"
                            style={{ color: 'var(--status-danger)' }}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      ))
                    )}
                  </div>
                </>
              )}
            </div>
          )}

          {/* TAB 4: About */}
          {activeTab === 'about' && (
            <div className="flex h-full flex-col items-center justify-center py-6 text-center">
              <MascotStage state="idle" compact />
              <div className="mt-3 text-base font-semibold tracking-tight text-[#F4F6FA]">
                Aera {appInfo ? `v${appInfo.version}` : ''}
              </div>
              <div className="mt-1 max-w-sm text-xs" style={{ color: 'var(--text-secondary)' }}>
                {dict.settings.aboutDesc}
              </div>

              {appInfo && (
                <div
                  className="mt-5 w-full max-w-md space-y-2 rounded-2xl p-4 text-left text-xs"
                  style={{ background: 'var(--bg-subtle)', border: '1px solid var(--border-hairline)' }}
                >
                  <div className="flex items-center justify-between">
                    <span style={{ color: 'var(--text-muted)' }}>Architecture</span>
                    <span className="font-mono text-[#F4F6FA]">darwin / {appInfo.arch}</span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span style={{ color: 'var(--text-muted)' }}>License</span>
                    <span className="font-mono text-[#F4F6FA]">GNU GPL-3.0</span>
                  </div>
                  <div className="flex items-center justify-between">
                    <span style={{ color: 'var(--text-muted)' }}>Source</span>
                    <span className="selectable font-mono text-[11px] text-[#F4F6FA]">github.com/W117C/Aera</span>
                  </div>
                  {appInfo.prefs_path && (
                    <div className="flex items-center justify-between gap-3">
                      <span style={{ color: 'var(--text-muted)' }}>Config</span>
                      <button
                        type="button"
                        onClick={() => onReveal(appInfo.prefs_path)}
                        className="flex cursor-pointer items-center gap-1 truncate font-mono text-[11px] text-[#F4F6FA]/85 hover:underline"
                      >
                        <FolderOpen className="h-3 w-3 shrink-0" />
                        <span className="truncate">{shortenHome(appInfo.prefs_path, homeDir)}</span>
                      </button>
                    </div>
                  )}
                  <div
                    className="mt-2 space-y-1 border-t pt-2.5 text-[10.5px] leading-relaxed"
                    style={{ borderColor: 'var(--border-hairline)', color: 'var(--text-secondary)' }}
                  >
                    <div>Copyright © 2026 W117C &amp; Upstream Mole Contributors (tw93/Mole).</div>
                    <div>
                      本软件基于 GNU GPL-3.0 协议自由分发，不提供任何形式的担保（WITHOUT ANY WARRANTY）。完整许可证见源码仓库根目录 LICENSE 与 NOTICE.md。
                    </div>
                    <div style={{ color: 'var(--text-muted)' }}>
                      Aera 为独立社区开源桌面端，基于 tw93/Mole 开源引擎构建，与官方 Mole / mole.fit 无隶属或背书关系。
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
