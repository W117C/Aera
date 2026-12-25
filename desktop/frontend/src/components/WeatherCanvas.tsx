import React, { useEffect, useRef } from 'react';
import { ActiveWeather } from '../utils/weather';

interface WeatherCanvasProps {
  weather: ActiveWeather;
  cpuUsage: number;
  onSnowAccumulation?: (level: number) => void;
}

interface Flake {
  x: number;
  y: number;
  r: number;
  vy: number;
  vx: number;
  phase: number;
  alpha: number;
  layer: 0 | 1 | 2; // 0 = far, 1 = mid, 2 = near
}

interface Drop {
  x: number;
  y: number;
  len: number;
  vy: number;
  vx: number;
  alpha: number;
}

interface Star {
  x: number;
  y: number;
  r: number;
  baseAlpha: number;
  speed: number;
  phase: number;
}

interface MistBand {
  x: number;
  y: number;
  rx: number;
  ry: number;
  vx: number;
  alpha: number;
}

// Pre-rendered offscreen sprites eliminate per-frame createRadialGradient GPU allocations.
let bokehSprite: HTMLCanvasElement | null = null;
function getBokehSprite(): HTMLCanvasElement {
  if (bokehSprite) return bokehSprite;
  const s = 24;
  const c = document.createElement('canvas');
  c.width = s;
  c.height = s;
  const gctx = c.getContext('2d');
  if (gctx) {
    const g = gctx.createRadialGradient(s / 2, s / 2, 0.5, s / 2, s / 2, s / 2);
    g.addColorStop(0, 'rgba(244, 246, 250, 1)');
    g.addColorStop(0.6, 'rgba(244, 246, 250, 0.45)');
    g.addColorStop(1, 'rgba(244, 246, 250, 0)');
    gctx.fillStyle = g;
    gctx.fillRect(0, 0, s, s);
  }
  bokehSprite = c;
  return c;
}

let moonGlowSprite: HTMLCanvasElement | null = null;
function getMoonGlowSprite(): HTMLCanvasElement {
  if (moonGlowSprite) return moonGlowSprite;
  const s = 168;
  const c = document.createElement('canvas');
  c.width = s;
  c.height = s;
  const gctx = c.getContext('2d');
  if (gctx) {
    const g = gctx.createRadialGradient(s / 2, s / 2, 6, s / 2, s / 2, s / 2);
    g.addColorStop(0, 'rgba(244, 246, 250, 0.16)');
    g.addColorStop(1, 'rgba(244, 246, 250, 0)');
    gctx.fillStyle = g;
    gctx.fillRect(0, 0, s, s);
  }
  moonGlowSprite = c;
  return c;
}

/**
 * Layer 1 Weather Particle Engine (GPU-slimmed):
 * - 1× backing store cuts WebKit GPU texture memory by 4× vs Retina 2×
 * - Pre-baked bokeh/moon sprites eliminate per-frame gradient allocations
 * - Adaptive FPS: 18fps for starry/mist, 30fps for snow/rain, 8fps unfocused, 0fps hidden
 */
export const WeatherCanvas: React.FC<WeatherCanvasProps> = ({
  weather,
  cpuUsage,
  onSnowAccumulation,
}) => {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const cpuRef = useRef(cpuUsage);
  const snowAccRef = useRef(0);

  useEffect(() => {
    cpuRef.current = cpuUsage;
  }, [cpuUsage]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d', { alpha: true, desynchronized: true });
    if (!ctx) return;

    const mqReduce = window.matchMedia('(prefers-reduced-motion: reduce)');
    let reducedMotion = mqReduce.matches;
    const onReduceChange = (e: MediaQueryListEvent) => {
      reducedMotion = e.matches;
    };
    mqReduce.addEventListener('change', onReduceChange);

    let width = window.innerWidth;
    let height = window.innerHeight;
    let windowFocused = document.hasFocus();

    const resize = () => {
      width = window.innerWidth;
      height = window.innerHeight;
      // 1× backing canvas for atmospheric particles uses 4× less GPU texture memory with identical look
      canvas.width = Math.max(1, Math.floor(width));
      canvas.height = Math.max(1, Math.floor(height));
      canvas.style.width = `${width}px`;
      canvas.style.height = `${height}px`;
    };
    resize();
    window.addEventListener('resize', resize);

    const flakes: Flake[] = [];
    const layerSpecs: Array<{
      layer: 0 | 1 | 2;
      count: number;
      rMin: number;
      rMax: number;
      vyMin: number;
      vyMax: number;
      aMin: number;
      aMax: number;
    }> = [
      { layer: 0, count: 28, rMin: 0.9, rMax: 1.6, vyMin: 12, vyMax: 22, aMin: 0.22, aMax: 0.4 },
      { layer: 1, count: 22, rMin: 2.0, rMax: 3.3, vyMin: 26, vyMax: 44, aMin: 0.48, aMax: 0.72 },
      { layer: 2, count: 12, rMin: 4.0, rMax: 6.2, vyMin: 48, vyMax: 72, aMin: 0.6, aMax: 0.85 },
    ];
    for (const spec of layerSpecs) {
      for (let i = 0; i < spec.count; i++) {
        flakes.push({
          x: Math.random() * width,
          y: Math.random() * height,
          r: spec.rMin + Math.random() * (spec.rMax - spec.rMin),
          vy: spec.vyMin + Math.random() * (spec.vyMax - spec.vyMin),
          vx: (Math.random() - 0.5) * (spec.layer === 2 ? 20 : 11),
          phase: Math.random() * Math.PI * 2,
          alpha: spec.aMin + Math.random() * (spec.aMax - spec.aMin),
          layer: spec.layer,
        });
      }
    }

    const drops: Drop[] = Array.from({ length: 56 }, () => ({
      x: Math.random() * width,
      y: Math.random() * height,
      len: 12 + Math.random() * 18,
      vy: 420 + Math.random() * 220,
      vx: -62 - Math.random() * 24,
      alpha: 0.14 + Math.random() * 0.24,
    }));

    const stars: Star[] = Array.from({ length: 58 }, () => ({
      x: Math.random() * width,
      y: Math.random() * (height * 0.78),
      r: 0.7 + Math.random() * 1.35,
      baseAlpha: 0.25 + Math.random() * 0.55,
      speed: 0.5 + Math.random() * 1.4,
      phase: Math.random() * Math.PI * 2,
    }));

    const mistBands: MistBand[] = Array.from({ length: 5 }, (_, i) => ({
      x: (i / 5) * width,
      y: height * (0.2 + (i % 4) * 0.22),
      rx: 260 + Math.random() * 200,
      ry: 70 + Math.random() * 50,
      vx: 6 + Math.random() * 9,
      alpha: 0.05 + Math.random() * 0.05,
    }));

    const bokeh = getBokehSprite();
    const moonGlow = getMoonGlowSprite();

    let rafId = 0;
    let lastDraw = performance.now();
    let elapsed = 0;
    let lastAccEmit = 0;

    const densityFactor = () => {
      const cpu = cpuRef.current;
      if (cpu >= 82) return 0.3;
      if (cpu >= 60) return 0.6;
      return 1;
    };

    const targetFrameMs = () => {
      if (!windowFocused) return 125; // ~8fps when unfocused
      if (weather === 'starry' || weather === 'mist') return 55; // ~18fps
      return cpuRef.current >= 75 ? 50 : 33; // ~30fps normal, ~20fps busy
    };

    const drawFrame = (now: number) => {
      if (document.hidden) {
        rafId = 0;
        return;
      }

      const elapsedMs = now - lastDraw;
      if (elapsedMs < targetFrameMs() && !reducedMotion) {
        rafId = requestAnimationFrame(drawFrame);
        return;
      }

      const dt = reducedMotion ? 0 : Math.min(elapsedMs / 1000, 0.12);
      lastDraw = now;
      elapsed += dt;

      ctx.clearRect(0, 0, width, height);
      const scale = densityFactor();

      if (weather === 'snow') {
        snowAccRef.current = Math.min(1, snowAccRef.current + (reducedMotion ? 0.01 : dt * 0.025));
      } else {
        snowAccRef.current = Math.max(0, snowAccRef.current - dt * 0.12);
      }
      if (onSnowAccumulation && now - lastAccEmit > 600) {
        lastAccEmit = now;
        onSnowAccumulation(snowAccRef.current);
      }

      if (weather === 'starry') {
        ctx.drawImage(moonGlow, width - 176, 8);
        const activeCount = Math.max(16, Math.floor(stars.length * scale));
        for (let i = 0; i < activeCount; i++) {
          const s = stars[i];
          const twinkle = reducedMotion ? 1 : 0.6 + 0.4 * Math.sin(elapsed * s.speed + s.phase);
          ctx.fillStyle = `rgba(244, 246, 250, ${(s.baseAlpha * twinkle).toFixed(3)})`;
          ctx.beginPath();
          ctx.arc(s.x, s.y, s.r, 0, Math.PI * 2);
          ctx.fill();
        }
      } else if (weather === 'snow') {
        const activeCount = Math.max(16, Math.floor(flakes.length * scale));
        for (let i = 0; i < activeCount; i++) {
          const f = flakes[i];
          if (dt > 0) {
            f.y += f.vy * dt;
            f.x += (f.vx + Math.sin(elapsed * (0.9 + f.layer * 0.35) + f.phase) * (10 + f.layer * 6)) * dt;
            if (f.y > height + 10) {
              f.y = -10;
              f.x = Math.random() * width;
            }
            if (f.x < -12) f.x = width + 12;
            if (f.x > width + 12) f.x = -12;
          }

          if (f.layer === 2) {
            ctx.globalAlpha = f.alpha;
            ctx.drawImage(bokeh, f.x - f.r, f.y - f.r, f.r * 2, f.r * 2);
            ctx.globalAlpha = 1;
          } else {
            ctx.fillStyle = `rgba(244, 246, 250, ${f.alpha.toFixed(3)})`;
            ctx.beginPath();
            ctx.arc(f.x, f.y, f.r, 0, Math.PI * 2);
            ctx.fill();
          }
        }
      } else if (weather === 'rain') {
        const activeCount = Math.max(16, Math.floor(drops.length * scale));
        ctx.lineCap = 'round';
        ctx.lineWidth = 1.1;
        for (let i = 0; i < activeCount; i++) {
          const d = drops[i];
          if (dt > 0) {
            d.y += d.vy * dt;
            d.x += d.vx * dt;
            if (d.y > height + 24 || d.x < -24) {
              d.y = -20 - Math.random() * 80;
              d.x = Math.random() * (width + 120);
            }
          }
          ctx.strokeStyle = `rgba(244, 246, 250, ${d.alpha.toFixed(3)})`;
          ctx.beginPath();
          ctx.moveTo(d.x, d.y);
          ctx.lineTo(d.x + d.vx * 0.032, d.y + d.len);
          ctx.stroke();
        }
      } else if (weather === 'mist') {
        const activeCount = Math.max(3, Math.floor(mistBands.length * scale));
        for (let i = 0; i < activeCount; i++) {
          const m = mistBands[i];
          if (dt > 0) {
            m.x += m.vx * dt;
            if (m.x - m.rx > width) m.x = -m.rx;
          }
          ctx.globalAlpha = m.alpha * 3.2;
          ctx.drawImage(moonGlow, m.x - m.rx, m.y - m.ry, m.rx * 2, m.ry * 2);
          ctx.globalAlpha = 1;
        }
      }

      if (!reducedMotion) {
        rafId = requestAnimationFrame(drawFrame);
      }
    };

    const startLoop = () => {
      if (document.hidden || rafId) return;
      lastDraw = performance.now();
      rafId = requestAnimationFrame(drawFrame);
    };

    const onVisibility = () => {
      if (document.hidden) {
        if (rafId) {
          cancelAnimationFrame(rafId);
          rafId = 0;
        }
      } else {
        startLoop();
      }
    };
    const onFocus = () => {
      windowFocused = true;
    };
    const onBlur = () => {
      windowFocused = false;
    };

    document.addEventListener('visibilitychange', onVisibility);
    window.addEventListener('focus', onFocus);
    window.addEventListener('blur', onBlur);
    // Defer initial weather particle canvas start slightly so native macOS frosted window opens smoothly at 60fps
    const delayTimer = window.setTimeout(() => {
      if (canvasRef.current) canvasRef.current.style.opacity = '1';
      startLoop();
    }, 220);

    return () => {
      window.clearTimeout(delayTimer);
      document.removeEventListener('visibilitychange', onVisibility);
      window.removeEventListener('focus', onFocus);
      window.removeEventListener('blur', onBlur);
      window.removeEventListener('resize', resize);
      mqReduce.removeEventListener('change', onReduceChange);
      if (rafId) cancelAnimationFrame(rafId);
    };
  }, [weather, onSnowAccumulation]);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      className="pointer-events-none fixed inset-0 z-10 transition-opacity duration-500"
      style={{ opacity: 0 }}
    />
  );
};
