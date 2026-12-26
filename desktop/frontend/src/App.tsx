import React, { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import {
  AddCleanWhitelistPattern,
  CancelTask,
  CheckFullDiskAccess,
  ClearLogs,
  ConsumeLaunchRoute,
  ExecuteClean,
  GetAppInfo,
  GetHomeDir,
  GetLatestStatus,
  GetPreferences,
  GetRecentLogs,
  ListMountedVolumes,
  LoadHistory,
  LoadWhitelistConfig,
  OpenFullDiskAccessSettings,
  OpenTrash,
  PrecheckCleanSelection,
  RefreshDirectory,
  RefreshDiskOverview,
  RemoveCleanWhitelistPattern,
  RevealInFinder,
  RunSmartScan,
  SavePreferences,
  SavePurgePaths,
  ScanClean,
  ScanDirectory,
  ScanDiskOverview,
  SelectDirectory,
  SetStatusMode,
  TestWatchdogNow,
  TrashDiskPaths,
} from '../wailsjs/go/main/App';
import { EventsOff, EventsOn } from '../wailsjs/runtime/runtime';
import { analyzecore, macos, main, prefs, runner, services, statuscore } from '../wailsjs/go/models';
import { getDict, resolveLang } from './i18n';
import { resolveWeather } from './utils/weather';
import { TopNav, ViewRoute } from './components/TopNav';
import { WeatherCanvas } from './components/WeatherCanvas';
import { LogDrawer } from './components/LogDrawer';
import { SmartScanPage } from './pages/SmartScan';
import type { CleanScanStageStatus } from './pages/Clean';
import type { AppsSubTab } from './pages/Apps';
import type { MonitorHistory } from './pages/Monitor';

// Code-split secondary routes so initial startup memory & JS parse overhead stay minimal.
const DeepAuditPage = lazy(() => import('./pages/DeepAudit').then((m) => ({ default: m.DeepAuditWorkbench })));
const CleanPage = lazy(() => import('./pages/Clean').then((m) => ({ default: m.CleanPage })));
const AnalyzePage = lazy(() => import('./pages/Analyze').then((m) => ({ default: m.AnalyzePage })));
const AppsPage = lazy(() => import('./pages/Apps').then((m) => ({ default: m.AppsPage })));
const MonitorPage = lazy(() => import('./pages/Monitor').then((m) => ({ default: m.MonitorPage })));
const HistoryPage = lazy(() => import('./pages/History').then((m) => ({ default: m.HistoryPage })));
const SettingsPage = lazy(() => import('./pages/Settings').then((m) => ({ default: m.SettingsPage })));

export function App() {
  const [route, setRoute] = useState<ViewRoute>('home');
  const routeRef = useRef<ViewRoute>('home');
  routeRef.current = route;

  const [appsSubTab, setAppsSubTab] = useState<AppsSubTab>('uninstall');
  const [appInfo, setAppInfo] = useState<main.AppInfo | null>(null);
  const [homeDir, setHomeDir] = useState('');
  const [preferences, setPreferences] = useState<prefs.Preferences>(() =>
    prefs.Preferences.createFrom({
      language: 'auto',
      theme: 'dark',
      weather_mode: 'auto',
      menu_bar_enabled: false,
      menu_bar_show_metrics: false,
      menu_bar_metrics: ['cpu', 'memory', 'network'],
      watchdog_enabled: false,
      watchdog_interval_hours: 6,
      watchdog_min_free_gb: 15,
      disk_view_mode: 'treemap',
      show_log_drawer: false,
    })
  );
  const [fda, setFda] = useState<macos.FDAStatus | null>(null);

  const [status, setStatus] = useState<statuscore.StreamUpdate | null>(null);
  const [monitorHistory, setMonitorHistory] = useState<MonitorHistory>({
    cpu: [],
    mem: [],
    diskRead: [],
    diskWrite: [],
  });
  const [logs, setLogs] = useState<runner.LogEntry[]>([]);
  const [logDrawerOpen, setLogDrawerOpen] = useState(false);

  const [clockTick, setClockTick] = useState(() => Date.now());

  const [smartScanning, setSmartScanning] = useState(false);
  const [smartProgress, setSmartProgress] = useState<{ stage: string; percent: number; detail: string } | null>(null);
  const [smartResult, setSmartResult] = useState<services.SmartScanResult | null>(null);
  const [smartError, setSmartError] = useState<'failed' | 'canceled' | null>(null);

  const [cleanResult, setCleanResult] = useState<services.CleanScanResult | null>(null);
  const [cleanScanning, setCleanScanning] = useState(false);
  const [cleanExecuting, setCleanExecuting] = useState(false);
  const [cleanProgressSection, setCleanProgressSection] = useState('');
  const [cleanStageDone, setCleanStageDone] = useState<CleanScanStageStatus>({
    clean: false,
    purge: false,
    installer: false,
  });
  const [cleanExecResult, setCleanExecResult] = useState<services.CleanExecuteResult | null>(null);

  const [diskOutput, setDiskOutput] = useState<analyzecore.ScanOutput | null>(null);
  const [volumes, setVolumes] = useState<analyzecore.Entry[]>([]);
  const [diskScanning, setDiskScanning] = useState(false);
  const [diskProgress, setDiskProgress] = useState<any>(null);

  const [history, setHistory] = useState<services.HistoryResult | null>(null);
  const [historyLoading, setHistoryLoading] = useState(false);
  const [whitelist, setWhitelist] = useState<services.WhitelistConfig | null>(null);

  const lang = useMemo(() => resolveLang(preferences.language), [preferences.language]);
  const dict = useMemo(() => getDict(lang), [lang]);
  const activeWeather = useMemo(
    () => resolveWeather(preferences.weather_mode, new Date(clockTick)),
    [preferences.weather_mode, clockTick]
  );

  useEffect(() => {
    const id = window.setInterval(() => setClockTick(Date.now()), 60_000);
    return () => window.clearInterval(id);
  }, []);

  const lastStatusEventAtRef = useRef<number>(0);

  // Adaptive Go telemetry cadence (AeraMenu handles its own zero-idle-polling telemetry independently)
  useEffect(() => {
    const syncMode = () => {
      if (document.hidden) {
        void SetStatusMode('idle');
      } else if (route === 'monitor') {
        void SetStatusMode('monitor');
      } else if (route === 'home') {
        void SetStatusMode('home');
      } else {
        void SetStatusMode('idle');
      }
    };
    syncMode();
    document.addEventListener('visibilitychange', syncMode);

    // Belt-and-suspenders: while viewing Monitor, pull latest snapshot if an event lags >2.2s
    const backupId =
      route === 'monitor'
        ? window.setInterval(() => {
            if (document.hidden) return;
            if (Date.now() - lastStatusEventAtRef.current > 2200) {
              void GetLatestStatus()
                .then((upd) => {
                  if (!upd?.snapshot) return;
                  setStatus(upd);
                  setMonitorHistory((prev) => ({
                    cpu: [...prev.cpu.slice(-59), upd.snapshot.cpu.usage],
                    mem: [...prev.mem.slice(-59), upd.snapshot.memory.used_percent],
                    diskRead: [...prev.diskRead.slice(-59), upd.snapshot.disk_io.read_rate],
                    diskWrite: [...prev.diskWrite.slice(-59), upd.snapshot.disk_io.write_rate],
                  }));
                })
                .catch(() => {});
            }
          }, 1200)
        : undefined;

    return () => {
      document.removeEventListener('visibilitychange', syncMode);
      if (backupId !== undefined) window.clearInterval(backupId);
    };
  }, [route]);

  // Honor one-shot target route passed by standalone AeraMenu helper (e.g. clicking "清理")
  useEffect(() => {
    const checkRouteHandoff = async () => {
      try {
        const target = await ConsumeLaunchRoute();
        if (target === 'audit' || target === 'clean' || target === 'space' || target === 'apps' || target === 'monitor' || target === 'home') {
          setRoute(target);
        }
      } catch {
        /* ignore */
      }
    };
    void checkRouteHandoff();
    const onFocus = () => {
      void checkRouteHandoff();
      // Keep Full Disk Access indicator fresh if user just updated macOS Privacy settings
      void CheckFullDiskAccess().then((st) => setFda(st)).catch(() => {});
    };
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  }, []);

  useEffect(() => {
    // Tier 0 (Instant cold-start critical path): minimal IPC so Frame 1 paints smoothly with zero lag.
    void (async () => {
      try {
        const [home, loadedPrefs, fdaStatus, initialStatus] = await Promise.all([
          GetHomeDir(),
          GetPreferences(),
          CheckFullDiskAccess(),
          GetLatestStatus(),
        ]);
        setHomeDir(home);
        setPreferences(loadedPrefs);
        setLogDrawerOpen(loadedPrefs.show_log_drawer);
        setFda(fdaStatus);
        setStatus(initialStatus);
        if (initialStatus?.snapshot) {
          setMonitorHistory({
            cpu: [initialStatus.snapshot.cpu.usage],
            mem: [initialStatus.snapshot.memory.used_percent],
            diskRead: [initialStatus.snapshot.disk_io.read_rate],
            diskWrite: [initialStatus.snapshot.disk_io.write_rate],
          });
        }
      } catch {
        /* ignore */
      }
    })();

    // Tier 1 (Deferred after initial window entrance finishes): non-critical metadata & logs.
    const deferTimer = window.setTimeout(() => {
      void (async () => {
        try {
          const [info, recentLogs, wl] = await Promise.all([
            GetAppInfo(),
            GetRecentLogs(),
            LoadWhitelistConfig(),
          ]);
          setAppInfo(info);
          setLogs((recentLogs ?? []).slice(-250));
          setWhitelist(wl);
        } catch {
          /* ignore */
        }
      })();
    }, 400);

    EventsOn('aera:status', (upd: statuscore.StreamUpdate) => {
      lastStatusEventAtRef.current = Date.now();
      setStatus(upd);
      if (upd?.snapshot && (routeRef.current === 'monitor' || routeRef.current === 'home')) {
        setMonitorHistory((prev) => ({
          cpu: [...prev.cpu.slice(-59), upd.snapshot.cpu.usage],
          mem: [...prev.mem.slice(-59), upd.snapshot.memory.used_percent],
          diskRead: [...prev.diskRead.slice(-59), upd.snapshot.disk_io.read_rate],
          diskWrite: [...prev.diskWrite.slice(-59), upd.snapshot.disk_io.write_rate],
        }));
      }
    });
    EventsOn('aera:log', (entry: runner.LogEntry) => setLogs((prev) => [...prev.slice(-249), entry]));
    EventsOn('aera:logs:cleared', () => setLogs([]));
    EventsOn('aera:clean:progress', (ev: { source?: string; section?: string; done?: boolean }) => {
      if (ev?.section) setCleanProgressSection(ev.section);
      if (ev?.done && (ev.source === 'clean' || ev.source === 'purge' || ev.source === 'installer')) {
        const key = ev.source;
        setCleanStageDone((prev) => ({ ...prev, [key]: true }));
      }
    });
    EventsOn('aera:analyze:progress', (ev: any) => setDiskProgress(ev));
    EventsOn('aera:smartscan:progress', (ev: { stage: string; percent: number; detail: string }) => {
      setSmartProgress(ev);
    });

    return () => {
      window.clearTimeout(deferTimer);
      EventsOff('aera:status');
      EventsOff('aera:log');
      EventsOff('aera:logs:cleared');
      EventsOff('aera:clean:progress');
      EventsOff('aera:analyze:progress');
      EventsOff('aera:smartscan:progress');
    };
  }, []);

  const refreshHistory = useCallback(async () => {
    setHistoryLoading(true);
    try {
      setHistory(await LoadHistory(100));
    } finally {
      setHistoryLoading(false);
    }
  }, []);

  const refreshWhitelist = useCallback(async () => {
    setWhitelist(await LoadWhitelistConfig());
  }, []);

  const handleScanOverview = useCallback(async () => {
    setDiskScanning(true);
    setDiskProgress(null);
    try {
      setDiskOutput(await ScanDiskOverview());
    } catch {
      /* canceled */
    } finally {
      setDiskScanning(false);
    }
  }, []);

  const handleRefreshOverview = useCallback(async () => {
    setDiskScanning(true);
    setDiskProgress(null);
    try {
      setDiskOutput(await RefreshDiskOverview());
    } catch {
      /* canceled */
    } finally {
      setDiskScanning(false);
    }
  }, []);

  const handleScanDirectory = useCallback(async (targetPath: string) => {
    setDiskScanning(true);
    setDiskProgress(null);
    try {
      setDiskOutput(await ScanDirectory(targetPath));
    } catch {
      /* canceled */
    } finally {
      setDiskScanning(false);
    }
  }, []);

  const handleRefreshDirectory = useCallback(async (targetPath: string) => {
    setDiskScanning(true);
    setDiskProgress(null);
    try {
      setDiskOutput(await RefreshDirectory(targetPath));
    } catch {
      /* canceled */
    } finally {
      setDiskScanning(false);
    }
  }, []);

  useEffect(() => {
    if (route === 'space') {
      if (volumes.length === 0) {
        void ListMountedVolumes().then((v) => setVolumes(v ?? [])).catch(() => {});
      }
      if (!diskOutput && !diskScanning && !smartScanning) void handleScanOverview();
    }
    if (route === 'history') void refreshHistory();
    if (route === 'settings') void refreshWhitelist();
  }, [route, volumes.length, diskOutput, diskScanning, smartScanning, handleScanOverview, refreshHistory, refreshWhitelist]);

  const handleSmartScan = async () => {
    setSmartScanning(true);
    setSmartResult(null);
    setSmartError(null);
    setDiskOutput(null);
    setDiskProgress(null);
    setCleanResult(null);
    setCleanExecResult(null);
    setCleanProgressSection('');
    setCleanStageDone({ clean: false, purge: false, installer: false });
    setSmartProgress({ stage: 'status', percent: 12, detail: '' });
    try {
      const res = await RunSmartScan();
      setSmartResult(res);
      if (!res.clean_error && res.clean?.categories) setCleanResult(res.clean);
      if (!res.disk_error && res.disk_overview?.entries) setDiskOutput(res.disk_overview);
    } catch (err) {
      setSmartError(String(err).includes('context canceled') ? 'canceled' : 'failed');
    } finally {
      setSmartScanning(false);
    }
  };

  const handleScanClean = async (includeSystem: boolean) => {
    setCleanScanning(true);
    setSmartResult(null);
    setSmartError(null);
    setCleanResult(null);
    setCleanExecResult(null);
    setCleanProgressSection('');
    setCleanStageDone({ clean: false, purge: false, installer: false });
    try {
      setCleanResult(await ScanClean(includeSystem));
    } catch {
      /* canceled */
    } finally {
      setCleanScanning(false);
    }
  };

  const handleExecuteClean = async (
    selectedIDs: string[],
    includeSystem: boolean,
    moveToTrash: boolean,
    dryRun: boolean
  ) => {
    setCleanExecuting(true);
    setCleanProgressSection('');
    try {
      const execRes = await ExecuteClean(selectedIDs, includeSystem, moveToTrash, dryRun);
      setCleanExecResult(execRes);
      if (!dryRun) {
        setSmartResult(null);
        setCleanResult(null);
        setCleanResult(await ScanClean(includeSystem));
      }
    } catch {
      /* canceled */
    } finally {
      setCleanExecuting(false);
    }
  };

  const handleTrashDisk = async (paths: string[], sizes: Record<string, number>) => {
    const res = await TrashDiskPaths(paths, sizes);
    if (diskOutput && !diskOutput.overview) {
      await handleRefreshDirectory(diskOutput.path);
    }
    return res;
  };

  const handleSavePrefs = async (next: prefs.Preferences) => {
    const saved = await SavePreferences(next);
    setPreferences(saved);
  };

  const cpuUsage = status?.snapshot?.cpu?.usage ?? 0;

  return (
    <div className="aera-glass-shell flex h-screen w-screen flex-col overflow-hidden" data-weather={activeWeather}>
      <WeatherCanvas weather={activeWeather} cpuUsage={cpuUsage} />

      <TopNav
        active={route}
        dict={dict}
        fdaDenied={Boolean(fda && !fda.granted)}
        logDrawerOpen={logDrawerOpen}
        logCount={logs.length}
        onNavigate={setRoute}
        onToggleLogs={() => setLogDrawerOpen((o) => !o)}
        onOpenFDASettings={() => void OpenFullDiskAccessSettings()}
      />

      <main className="relative z-20 min-h-0 flex-1 overflow-hidden px-6 pb-4 pt-1">
        <Suspense
          fallback={
            <div className="flex h-full items-center justify-center text-xs" style={{ color: 'var(--text-muted)' }}>
              ...
            </div>
          }
        >
          <AnimatePresence initial={false} mode="wait">
            <motion.div
              key={route}
              initial={{ opacity: 0, y: 5 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -4 }}
              transition={{ duration: 0.16, ease: 'easeOut' }}
              className="h-full"
            >
              {route === 'home' && (
                <SmartScanPage
                  dict={dict}
                  lang={lang}
                  weather={activeWeather}
                  status={status}
                  scanning={smartScanning}
                  scanBusy={cleanScanning || cleanExecuting || diskScanning}
                  scanError={smartError}
                  progress={smartProgress}
                  result={smartResult}
                  onStartScan={handleSmartScan}
                  onCancelScan={() => void CancelTask('smartscan')}
                  onNavigate={setRoute}
                />
              )}

              {route === 'audit' && (
                <DeepAuditPage
                  dict={dict}
                  lang={lang}
                  homeDir={homeDir}
                  weather={activeWeather}
                  healthScore={status?.snapshot?.health_score ?? 95}
                  onReveal={(p) => void RevealInFinder(p)}
                />
              )}

              {route === 'clean' && (
                <CleanPage
                  dict={dict}
                  lang={lang}
                  weather={activeWeather}
                  healthScore={status?.snapshot?.health_score ?? 95}
                  homeDir={homeDir}
                  scanResult={cleanResult}
                  scanning={cleanScanning || smartScanning}
                  executing={cleanExecuting}
                  progressSection={cleanProgressSection}
                  stageDone={cleanStageDone}
                  lastExecResult={cleanExecResult}
                  onScan={handleScanClean}
                  onCancel={() => void CancelTask(smartScanning ? 'smartscan' : 'clean')}
                  onPrecheck={(ids) => PrecheckCleanSelection(ids)}
                  onExecute={handleExecuteClean}
                  onOpenTrash={() => void OpenTrash()}
                  onOpenAudit={() => setRoute('audit')}
                  onReveal={(p) => void RevealInFinder(p)}
                  onAddWhitelist={async (p) => {
                    await AddCleanWhitelistPattern(p);
                    await refreshWhitelist();
                  }}
                />
              )}

              {route === 'space' && (
                <AnalyzePage
                  dict={dict}
                  lang={lang}
                  homeDir={homeDir}
                  viewMode={(preferences.disk_view_mode as 'sunburst' | 'treemap' | 'list') || 'treemap'}
                  output={diskOutput}
                  volumes={volumes}
                  scanning={diskScanning || smartScanning}
                  progress={diskProgress}
                  onChangeViewMode={(m) =>
                    void handleSavePrefs(prefs.Preferences.createFrom({ ...preferences, disk_view_mode: m }))
                  }
                  onScanOverview={handleScanOverview}
                  onScanDirectory={handleScanDirectory}
                  onRefreshOverview={handleRefreshOverview}
                  onRefreshDirectory={handleRefreshDirectory}
                  onCancel={() => void CancelTask(smartScanning ? 'smartscan' : 'analyze')}
                  onReveal={(p) => void RevealInFinder(p)}
                  onTrash={handleTrashDisk}
                />
              )}

              {route === 'apps' && (
                <AppsPage
                  dict={dict}
                  lang={lang}
                  homeDir={homeDir}
                  weather={activeWeather}
                  healthScore={status?.snapshot?.health_score ?? 95}
                  subTab={appsSubTab}
                  onChangeSubTab={setAppsSubTab}
                  onReveal={(p) => void RevealInFinder(p)}
                />
              )}

              {route === 'monitor' && (
                <MonitorPage
                  dict={dict}
                  lang={lang}
                  status={status}
                  history={monitorHistory}
                  onBack={() => setRoute('home')}
                  onOpenSpacePath={(p) => {
                    setRoute('space');
                    if (p === '__overview__') void handleScanOverview();
                    else void handleScanDirectory(p);
                  }}
                />
              )}

              {route === 'history' && (
                <HistoryPage
                  dict={dict}
                  lang={lang}
                  homeDir={homeDir}
                  history={history}
                  loading={historyLoading}
                  onBack={() => setRoute('home')}
                  onRefresh={refreshHistory}
                  onReveal={(p) => void RevealInFinder(p)}
                />
              )}

              {route === 'settings' && (
                <SettingsPage
                  dict={dict}
                  homeDir={homeDir}
                  appInfo={appInfo}
                  preferences={preferences}
                  fda={fda}
                  whitelist={whitelist}
                  onBack={() => setRoute('home')}
                  onSavePreferences={handleSavePrefs}
                  onRecheckFDA={async () => setFda(await CheckFullDiskAccess())}
                  onOpenFDASettings={() => void OpenFullDiskAccessSettings()}
                  onAddWhitelist={async (p) => {
                    await AddCleanWhitelistPattern(p);
                    await refreshWhitelist();
                  }}
                  onRemoveWhitelist={async (p) => {
                    await RemoveCleanWhitelistPattern(p);
                    await refreshWhitelist();
                  }}
                  onSavePurgePaths={async (paths) => {
                    await SavePurgePaths(paths);
                    await refreshWhitelist();
                  }}
                  onSelectDirectory={(title) => SelectDirectory(title)}
                  onReveal={(p) => void RevealInFinder(p)}
                  onTestWatchdog={() => TestWatchdogNow()}
                />
              )}
            </motion.div>
          </AnimatePresence>
        </Suspense>
      </main>

      <div className="relative z-30">
        <LogDrawer
          open={logDrawerOpen}
          logs={logs}
          dict={dict}
          lang={lang}
          onClose={() => setLogDrawerOpen(false)}
          onClear={() => void ClearLogs()}
        />
      </div>
    </div>
  );
}

export default App;
