import React, { useEffect, useRef, useState } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import type { ActiveWeather } from '../utils/weather';
import { CelestialAstrolabe } from './CelestialAstrolabe';

export type MascotState = 'idle' | 'scanning' | 'done' | 'alert' | 'sleepy';

interface MascotStageProps {
  state: MascotState;
  weather?: ActiveWeather;
  /** 0..100 health score driving lunar illumination phase */
  healthScore?: number;
  /** Compact corner companion mode for results & about views */
  compact?: boolean;
  /** Medium center-stage sizing (e.g. Clean page active scanning stage) */
  medium?: boolean;
  onPoke?: () => void;
}

/**
 * Aera Celestial Astrolabe Stage (Layer 3):
 * - Retina-sharp 3D lunar phase + orbital astrolabe rings that unify with macOS native glass & weather.
 * - Supports global gentle cursor parallax, drag-to-tilt gyroscope interaction, and click light-pulse ripples.
 */
export const MascotStage: React.FC<MascotStageProps> = ({
  state,
  weather = 'starry',
  healthScore = 95,
  compact = false,
  medium = false,
  onPoke,
}) => {
  const prefersReduced = Boolean(useReducedMotion());
  const stageRef = useRef<HTMLDivElement | null>(null);
  const draggingRef = useRef<{ active: boolean; startX: number; startY: number; moved: boolean }>({
    active: false,
    startX: 0,
    startY: 0,
    moved: false,
  });

  const [pulseTick, setPulseTick] = useState(0);
  const [tilt, setTilt] = useState({ x: 0, y: 0 });

  useEffect(() => {
    if (compact || prefersReduced) {
      setTilt({ x: 0, y: 0 });
      return;
    }

    const onWindowMove = (e: PointerEvent) => {
      if (draggingRef.current.active) {
        const dx = (e.clientX - draggingRef.current.startX) / 90;
        const dy = (e.clientY - draggingRef.current.startY) / 90;
        if (Math.abs(dx) > 0.05 || Math.abs(dy) > 0.05) {
          draggingRef.current.moved = true;
        }
        setTilt({
          x: Math.max(-1.8, Math.min(1.8, dx)),
          y: Math.max(-1.6, Math.min(1.6, dy)),
        });
        return;
      }

      const el = stageRef.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      const cx = rect.left + rect.width / 2;
      const cy = rect.top + rect.height / 2;
      const nx = Math.max(-1, Math.min(1, (e.clientX - cx) / Math.max(260, window.innerWidth * 0.42)));
      const ny = Math.max(-1, Math.min(1, (e.clientY - cy) / Math.max(220, window.innerHeight * 0.42)));
      setTilt({ x: nx * 0.78, y: ny * 0.68 });
    };

    const onWindowUp = () => {
      if (draggingRef.current.active) {
        draggingRef.current.active = false;
        setTilt({ x: 0, y: 0 });
      }
    };

    const onWindowLeave = () => {
      if (!draggingRef.current.active) setTilt({ x: 0, y: 0 });
    };

    window.addEventListener('pointermove', onWindowMove, { passive: true });
    window.addEventListener('pointerup', onWindowUp);
    window.addEventListener('pointercancel', onWindowUp);
    document.addEventListener('mouseleave', onWindowLeave);
    return () => {
      window.removeEventListener('pointermove', onWindowMove);
      window.removeEventListener('pointerup', onWindowUp);
      window.removeEventListener('pointercancel', onWindowUp);
      document.removeEventListener('mouseleave', onWindowLeave);
    };
  }, [compact, prefersReduced]);

  const handlePointerDown = (e: React.PointerEvent) => {
    if (compact || prefersReduced) return;
    draggingRef.current = {
      active: true,
      startX: e.clientX,
      startY: e.clientY,
      moved: false,
    };
  };

  const handleClick = () => {
    if (draggingRef.current.moved) {
      draggingRef.current.moved = false;
      return;
    }
    setPulseTick((n) => n + 1);
    onPoke?.();
  };

  const sizeStyle = compact
    ? { width: 64, height: 64 }
    : medium
      ? { width: 204, height: 204 }
      : {
          height: 'clamp(190px, 38vh, 310px)',
          width: 'clamp(190px, 38vh, 310px)',
        };

  return (
    <motion.div
      ref={stageRef}
      role="button"
      tabIndex={0}
      aria-label="Aera Celestial Astrolabe"
      onPointerDown={handlePointerDown}
      onClick={handleClick}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') handleClick();
      }}
      whileTap={prefersReduced ? undefined : { scale: 0.97 }}
      className={`relative flex shrink-0 select-none items-center justify-center focus:outline-none ${
        compact ? 'cursor-pointer' : 'cursor-grab active:cursor-grabbing'
      }`}
      style={sizeStyle}
    >
      <CelestialAstrolabe
        state={state}
        weather={weather}
        healthScore={healthScore}
        compact={compact}
        reducedMotion={prefersReduced}
        tiltX={tilt.x}
        tiltY={tilt.y}
        pulseTick={pulseTick}
      />
    </motion.div>
  );
};
