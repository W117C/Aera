import React from 'react';
import { motion } from 'framer-motion';
import { Clock, Settings, ShieldAlert, Terminal } from 'lucide-react';
import { Dict } from '../i18n';

export type MainTab = 'home' | 'audit' | 'clean' | 'space' | 'apps';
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
    { id: 'audit', label: dict.nav.audit },
    { id: 'clean', label: dict.nav.clean },
    { id: 'space', label: dict.nav.space },
    { id: 'apps', label: dict.nav.apps },
  ];

  const activeMain: MainTab | null =
    active === 'home' || active === 'monitor'
      ? 'home'
      : active === 'audit' || active === 'clean' || active === 'space' || active === 'apps'
        ? active
        : null;

  return (
    <header className="wails-drag relative z-30 flex h-14 shrink-0 items-center justify-between px-5">
      {/* Left: traffic light clearance + Celestial Aera brand crest */}
      <div className="flex items-center pl-[72px]">
        <button
          type="button"
          onClick={() => onNavigate('home')}
          title="Aera"
          className="wails-nodrag group flex cursor-pointer items-center gap-2 rounded-full py-1 pl-1 pr-2.5 transition-colors hover:bg-[rgba(244,246,250,0.06)]"
        >
          <span
            className="relative flex h-[22px] w-[22px] shrink-0 items-center justify-center rounded-[7px] transition-transform duration-300 group-hover:scale-[1.04]"
            style={{
              background:
                'radial-gradient(circle at 30% 22%, rgba(244, 246, 250, 0.18), rgba(19, 26, 43, 0.72) 78%)',
              boxShadow:
                'inset 0 0.5px 0 rgba(244, 246, 250, 0.34), 0 0 0 0.5px rgba(244, 246, 250, 0.16), 0 2px 8px rgba(4, 8, 18, 0.38)',
            }}
          >
            <svg
              viewBox="0 0 24 24"
              className="h-[16px] w-[16px] overflow-visible"
              fill="none"
              aria-hidden="true"
            >
              <defs>
                <linearGradient id="aeraBrandMoon" x1="4" y1="4" x2="18" y2="20" gradientUnits="userSpaceOnUse">
                  <stop offset="0%" stopColor="#FFFFFF" />
                  <stop offset="100%" stopColor="#B8CDEF" />
                </linearGradient>
                <linearGradient id="aeraBrandOrbit" x1="2" y1="18" x2="22" y2="6" gradientUnits="userSpaceOnUse">
                  <stop offset="0%" stopColor="#F4F6FA" stopOpacity="0.16" />
                  <stop offset="55%" stopColor="#F4F6FA" stopOpacity="0.78" />
                  <stop offset="100%" stopColor="#5FB89A" stopOpacity="0.88" />
                </linearGradient>
              </defs>
              {/* Tilted celestial orbit */}
              <ellipse
                cx="12"
                cy="12.2"
                rx="9.4"
                ry="3.9"
                transform="rotate(-26 12 12.2)"
                stroke="url(#aeraBrandOrbit)"
                strokeWidth="1.15"
                className="origin-center transition-transform duration-500 ease-out group-hover:rotate-[10deg]"
              />
              {/* Sculpted crescent moon */}
              <path
                d="M14.7 6.3a6.2 6.2 0 1 0 3 10.7 5 5 0 0 1-5.8-8.1 5 5 0 0 1 2.8-2.6Z"
                fill="url(#aeraBrandMoon)"
              />
              {/* Gleaming 4-point star on upper orbit rim */}
              <path
                d="M17.8 5.2l.48 1.32 1.32.48-1.32.48-.48 1.32-.48-1.32-1.32-.48 1.32-.48.48-1.32Z"
                fill="#F4F6FA"
              />
            </svg>
          </span>
          <span
            className="bg-clip-text text-[13.5px] font-semibold tracking-[0.06em] text-transparent"
            style={{
              backgroundImage: 'linear-gradient(180deg, #FFFFFF 12%, #C9D8F0 100%)',
              filter: 'drop-shadow(0 1px 4px rgba(6, 10, 22, 0.55))',
            }}
          >
            Aera
          </span>
        </button>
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
              className="relative cursor-pointer rounded-full px-3.5 py-1.5 text-[12.5px] font-medium transition-colors"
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
