import React from 'react';
import { motion } from 'framer-motion';
import { Clock, Settings, ShieldAlert, Terminal } from 'lucide-react';
import { Dict } from '../i18n';

export type MainTab = 'home' | 'clean' | 'space' | 'apps';
export type ViewRoute = MainTab | 'monitor' | 'history' | 'settings';

interface TopNavProps {
  active: ViewRoute;
  dict: Dict;
  fdaDenied: boolean;
  logDrawerOpen: boolean;
  logCount: number;
  onNavigate: (route: ViewRoute) => void;
  onToggleLogs: () => void;
  onOpenFDASettings: () => void;
}

export const TopNav: React.FC<TopNavProps> = ({
  active,
  dict,
  fdaDenied,
  logDrawerOpen,
  logCount,
  onNavigate,
  onToggleLogs,
  onOpenFDASettings,
}) => {
  const tabs: Array<{ id: MainTab; label: string }> = [
    { id: 'home', label: dict.nav.home },
    { id: 'clean', label: dict.nav.clean },
    { id: 'space', label: dict.nav.space },
    { id: 'apps', label: dict.nav.apps },
  ];

  const activeMain: MainTab | null =
    active === 'home' || active === 'monitor'
      ? 'home'
      : active === 'clean' || active === 'space' || active === 'apps'
        ? active
        : null;

  return (
    <header className="wails-drag relative z-30 flex h-14 shrink-0 items-center justify-between px-5">
      {/* Left: traffic light clearance + subtle Aera brand */}
      <div className="flex items-center gap-3 pl-[72px]">
        <span className="aera-legible text-[13px] font-semibold tracking-tight">Aera</span>
      </div>

      {/* Center: 4-pill frosted switcher */}
      <nav
        aria-label="Primary"
        className="wails-nodrag aera-pill-bar absolute left-1/2 flex -translate-x-1/2 items-center gap-0.5 rounded-full p-1"
      >
        {tabs.map((tab) => {
          const isSelected = activeMain === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => onNavigate(tab.id)}
              className="relative cursor-pointer rounded-full px-4 py-1.5 text-[12.5px] font-medium transition-colors"
              style={{ color: isSelected ? 'var(--text-primary)' : 'var(--text-secondary)' }}
            >
              {isSelected && (
                <motion.span
                  layoutId="aera-topnav-pill"
                  transition={{ type: 'spring', stiffness: 460, damping: 34 }}
                  className="absolute inset-0 rounded-full"
                  style={{
                    background: 'rgba(244, 246, 250, 0.14)',
                    boxShadow: 'var(--shadow-pill)',
                  }}
                />
              )}
              <span className="relative z-10">{tab.label}</span>
            </button>
          );
        })}
      </nav>

      {/* Right: compact FDA permission pill (when needed) + History / Logs / Settings icons */}
      <div className="wails-nodrag flex items-center gap-1.5">
        {fdaDenied && (
          <button
            type="button"
            onClick={onOpenFDASettings}
            title={dict.fda.open}
            className="mr-1 flex cursor-pointer items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-medium transition hover:brightness-110"
            style={{ background: 'var(--status-warn-bg)', color: 'var(--status-warn)' }}
          >
            <ShieldAlert className="h-3.5 w-3.5 shrink-0" />
            <span className="hidden md:inline">{dict.fda.pill}</span>
          </button>
        )}

        <button
          type="button"
          title={dict.nav.history}
          aria-label={dict.nav.history}
          onClick={() => onNavigate(active === 'history' ? 'home' : 'history')}
          className="flex h-8 w-8 cursor-pointer items-center justify-center rounded-full transition"
          style={{
            background: active === 'history' ? 'var(--bg-hover)' : 'transparent',
            color: active === 'history' ? 'var(--text-primary)' : 'var(--text-secondary)',
          }}
        >
          <Clock className="h-[15px] w-[15px]" />
        </button>

        <button
          type="button"
          title={dict.nav.logs}
          aria-label={dict.nav.logs}
          onClick={onToggleLogs}
          className="relative flex h-8 w-8 cursor-pointer items-center justify-center rounded-full transition"
          style={{
            background: logDrawerOpen ? 'var(--bg-hover)' : 'transparent',
            color: logDrawerOpen ? 'var(--text-primary)' : 'var(--text-secondary)',
          }}
        >
          <Terminal className="h-[15px] w-[15px]" />
          {logCount > 0 && (
            <span
              className="absolute right-1.5 top-1.5 h-1.5 w-1.5 rounded-full"
              style={{ background: 'var(--c-pine)' }}
            />
          )}
        </button>

        <button
          type="button"
          title={dict.nav.settings}
          aria-label={dict.nav.settings}
          onClick={() => onNavigate(active === 'settings' ? 'home' : 'settings')}
          className="flex h-8 w-8 cursor-pointer items-center justify-center rounded-full transition"
          style={{
            background: active === 'settings' ? 'var(--bg-hover)' : 'transparent',
            color: active === 'settings' ? 'var(--text-primary)' : 'var(--text-secondary)',
          }}
        >
          <Settings className="h-[15px] w-[15px]" />
        </button>
      </div>
    </header>
  );
};
