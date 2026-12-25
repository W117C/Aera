import React, { useEffect, useRef } from 'react';
import type { ActiveWeather } from '../utils/weather';
import type { MascotState } from './MascotStage';

interface CelestialAstrolabeProps {
  state: MascotState;
  weather?: ActiveWeather;
  /** 0..100 system health score controlling lunar illumination phase when idle */
  healthScore?: number;
  compact?: boolean;
  reducedMotion?: boolean;
  tiltX?: number;
  tiltY?: number;
  pulseTick?: number;
}

// Fast deterministic integer hash (no Math.sin — ~16x faster on WebKit cold start)
function hash2(x: number, y: number): number {
  let n = Math.imul(x | 0, 374761393) + Math.imul(y | 0, 668265263);
  n = Math.imul(n ^ (n >>> 13), 1274126177);
  return ((n ^ (n >>> 16)) >>> 0) / 4294967295;
}

function smoothNoise(x: number, y: number): number {
  const ix = Math.floor(x);
  const iy = Math.floor(y);
  const fx = x - ix;
  const fy = y - iy;
  const ux = fx * fx * (3 - 2 * fx);
  const uy = fy * fy * (3 - 2 * fy);
  const a = hash2(ix, iy);
  const b = hash2(ix + 1, iy);
  const c = hash2(ix, iy + 1);
  const d = hash2(ix + 1, iy + 1);
  return a + (b - a) * ux + (c - a) * uy + (a - b - c + d) * ux * uy;
}

function fbm(x: number, y: number): number {
  let v = 0;
  let amp = 0.54;
  let freq = 1;
  for (let i = 0; i < 3; i++) {
    v += amp * smoothNoise(x * freq, y * freq);
    freq *= 2.05;
    amp *= 0.48;
  }
  return v;
}

let cachedMoonTex: HTMLCanvasElement | null = null;
let quickMoonTex: HTMLCanvasElement | null = null;

// Instant (<0.2ms) placeholder moon sphere for Frame 0 so cold-start NEVER stalls the main thread.
function getQuickMoonCanvas(): HTMLCanvasElement {
  if (quickMoonTex) return quickMoonTex;
  const size = 128;
  const c = document.createElement('canvas');
  c.width = size;
  c.height = size;
  const ctx = c.getContext('2d');
  if (ctx) {
    const g = ctx.createRadialGradient(size * 0.42, size * 0.38, size * 0.08, size * 0.5, size * 0.5, size * 0.5);
    g.addColorStop(0, 'rgba(242, 246, 254, 1)');
    g.addColorStop(0.7, 'rgba(218, 226, 242, 0.98)');
    g.addColorStop(1, 'rgba(182, 194, 218, 0.95)');
    ctx.fillStyle = g;
    ctx.beginPath();
    ctx.arc(size / 2, size / 2, size / 2 - 1, 0, Math.PI * 2);
    ctx.fill();
  }
  quickMoonTex = c;
  return c;
}

function buildLunarSurfaceCanvas(): HTMLCanvasElement {
  if (cachedMoonTex) return cachedMoonTex;
  const size = 128;
  const c = document.createElement('canvas');
  c.width = size;
  c.height = size;
  const ctx = c.getContext('2d');
  if (!ctx) return c;

  const img = ctx.createImageData(size, size);
  const data = img.data;
  const half = size / 2;

  for (let py = 0; py < size; py++) {
    for (let px = 0; px < size; px++) {
      const nx = (px - half) / half;
      const ny = (py - half) / half;
      const r2 = nx * nx + ny * ny;
      const idx = (py * size + px) * 4;
      if (r2 > 1.0) {
        data[idx + 3] = 0;
        continue;
      }

      const nz = Math.sqrt(Math.max(0, 1 - r2));
      const sx = nx / (0.65 + 0.35 * nz);
      const sy = ny / (0.65 + 0.35 * nz);

      const mare = fbm(sx * 2.1 + 3.4, sy * 2.1 + 1.7);
      const detail = fbm(sx * 5.8 + 8.1, sy * 5.8 + 4.3);
      const mareShade = mare < 0.48 ? 0.78 + (mare / 0.48) * 0.16 : 0.94 + (mare - 0.48) * 0.12;
      const grain = 0.94 + detail * 0.10;
      const limb = 0.76 + 0.24 * Math.pow(nz, 0.55);

      const lum = Math.min(1, mareShade * grain * limb);
      data[idx] = Math.round(234 * lum);
      data[idx + 1] = Math.round(240 * lum);
      data[idx + 2] = Math.round(252 * lum);
      const edgeAlpha = r2 > 0.96 ? Math.max(0, (1 - Math.sqrt(r2)) / 0.02) : 1;
      data[idx + 3] = Math.round(255 * Math.min(1, edgeAlpha));
    }
  }
  ctx.putImageData(img, 0, 0);
  cachedMoonTex = c;
  return c;
}

interface Vec3 {
  x: number;
  y: number;
  z: number;
}

function rotatePoint(p: Vec3, rx: number, ry: number, rz: number): Vec3 {
  // Z rotation
  const cz = Math.cos(rz);
  const sz = Math.sin(rz);
  const x1 = p.x * cz - p.y * sz;
  const y1 = p.x * sz + p.y * cz;
  const z1 = p.z;
  // X rotation
  const cx = Math.cos(rx);
  const sx = Math.sin(rx);
  const x2 = x1;
  const y2 = y1 * cx - z1 * sx;
  const z2 = y1 * sx + z1 * cx;
  // Y rotation
  const cy = Math.cos(ry);
  const sy = Math.sin(ry);
  return {
    x: x2 * cy + z2 * sy,
    y: y2,
    z: -x2 * sy + z2 * cy,
  };
}

function getCoronaRGB(state: MascotState, weather: ActiveWeather): [number, number, number] {
  if (state === 'alert') return [240, 138, 138]; // Blush Pink #F08A8A
  if (state === 'done') return [95, 184, 154]; // Safe Pine #5FB89A
  if (state === 'scanning') return [134, 188, 252]; // Crisp Celestial Ice
  if (state === 'sleepy') return [156, 174, 218]; // Tranquil Moonlight
  switch (weather) {
    case 'snow':
      return [220, 234, 252];
    case 'rain':
      return [112, 168, 240];
    case 'mist':
      return [208, 222, 244];
    default: // starry
      return [182, 198, 244];
  }
}

function computeTargetIllumination(state: MascotState, healthScore: number): number {
  if (state === 'done') return 1.0; // Full radiant Moon
  if (state === 'alert') return 0.16; // Dramatic eclipse crescent
  if (state === 'sleepy') return 0.25; // Serene late-night crescent
  if (state === 'scanning') return 0.78;
  // Idle: maps health score cleanly to lunar phase (95+ -> full moon, 70 -> gibbous, 45 -> crescent)
  const clamped = Math.max(0, Math.min(100, healthScore));
  return 0.20 + Math.pow(clamped / 100, 1.35) * 0.80;
}

/**
 * Aera Celestial Astrolabe (月相星象仪):
 * - Sculpted procedural 3D lunar sphere whose phase reflects system health & cleanup state
 * - True depth-sorted 3D orbital astrolabe rings with precision graduation ticks & glowing star nodes
 * - Responds to all 4 weather scenes, cursor 3D parallax, drag-tilt, and click shockwave ripples
 */
export const CelestialAstrolabe: React.FC<CelestialAstrolabeProps> = ({
  state,
  weather = 'starry',
  healthScore = 95,
  compact = false,
  reducedMotion = false,
  tiltX = 0,
  tiltY = 0,
  pulseTick = 0,
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const liveRef = useRef({
    state,
    weather,
    healthScore,
    compact,
    reducedMotion,
    targetTiltX: tiltX,
    targetTiltY: tiltY,
    curTiltX: 0,
    curTiltY: 0,
    curPhase: computeTargetIllumination(state, healthScore),
    curRgb: getCoronaRGB(state, weather) as [number, number, number],
    curScanMix: state === 'scanning' ? 1 : 0,
    pulseProgress: 1, // 0..1 active ripple
    spinBoost: 0,
    lastPulseTick: pulseTick,
  });

  useEffect(() => {
    const cur = liveRef.current;
    cur.state = state;
    cur.weather = weather;
    cur.healthScore = healthScore;
    cur.compact = compact;
    cur.reducedMotion = reducedMotion;
    cur.targetTiltX = tiltX;
    cur.targetTiltY = tiltY;
    if (pulseTick !== cur.lastPulseTick) {
      cur.lastPulseTick = pulseTick;
      cur.pulseProgress = 0;
      cur.spinBoost = 1.0;
    }
  }, [state, weather, healthScore, compact, reducedMotion, tiltX, tiltY, pulseTick]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    let moonTex: HTMLCanvasElement = cachedMoonTex ?? getQuickMoonCanvas();
    let texVersion = cachedMoonTex ? 1 : 0;
    let lastLitCacheKey = '';
    const texTimer = cachedMoonTex
      ? 0
      : window.setTimeout(() => {
          moonTex = buildLunarSurfaceCanvas();
          texVersion = 1;
        }, 70);
    // Reusable offscreen buffers for sharp crescent / gibbous terminator compositing (zero per-frame allocs)
    const moonBuf = document.createElement('canvas');
    moonBuf.width = 256;
    moonBuf.height = 256;
    const moonCtx = moonBuf.getContext('2d');

    const litMask = document.createElement('canvas');
    litMask.width = 256;
    litMask.height = 256;
    const lctx = litMask.getContext('2d');

    let width = 200;
    let height = 200;
    let dpr = 1;

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      width = Math.max(48, rect.width);
      height = Math.max(48, rect.height);
      const cw = Math.round(width * dpr);
      const ch = Math.round(height * dpr);
      if (canvas.width !== cw || canvas.height !== ch) {
        canvas.width = cw;
        canvas.height = ch;
      }
    };
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(canvas);

    let rafId = 0;
    let lastTs = performance.now();
    let elapsed = 0;
    let orbitPhase = 0;
    let curSpeed = 0.85;
    let gimbalA = 0;
    let gimbalB = 0;
    let gimbalC = 0;
    let curGimbalSpeed = 0.18;

    // 3D ring helper: draws either back half (z < 0) or front half (z >= 0) with seamless z=0 crossings
    const drawOrbitalRing = (
      cx: number,
      cy: number,
      radius: number,
      rx: number,
      ry: number,
      rz: number,
      half: 'back' | 'front',
      baseAlpha: number,
      lineWidth: number,
      rgb: [number, number, number],
      ticks: number,
      nodes: Array<{ angle: number; size: number; bright: boolean; dir: 1 | -1 }>,
      trailIntensity: number
    ) => {
      const steps = compact ? 72 : 128;
      const fov = radius * 5.2;

      const project = (theta: number) => {
        const raw: Vec3 = { x: Math.cos(theta) * radius, y: Math.sin(theta) * radius, z: 0 };
        const p = rotatePoint(raw, rx, ry, rz);
        const persp = fov / (fov - p.z);
        return { sx: cx + p.x * persp, sy: cy + p.y * persp, z: p.z, persp };
      };

      // Draw continuous ring arc on the requested depth side with interpolated z=0 seam points (no gaps!)
      ctx.lineWidth = lineWidth;
      ctx.lineCap = 'round';
      ctx.strokeStyle = `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${(half === 'front' ? baseAlpha : baseAlpha * 0.42).toFixed(3)})`;

      let prev = project(0);
      let prevOn = half === 'back' ? prev.z < 0 : prev.z >= 0;
      let drawing = false;
      ctx.beginPath();
      if (prevOn) {
        ctx.moveTo(prev.sx, prev.sy);
        drawing = true;
      }

      for (let i = 1; i <= steps; i++) {
        const theta = (i / steps) * Math.PI * 2;
        const curr = project(theta);
        const currOn = half === 'back' ? curr.z < 0 : curr.z >= 0;

        if (prevOn && currOn) {
          ctx.lineTo(curr.sx, curr.sy);
        } else if (prevOn && !currOn) {
          const denom = prev.z - curr.z;
          const t = Math.abs(denom) > 1e-5 ? prev.z / denom : 0.5;
          ctx.lineTo(prev.sx + (curr.sx - prev.sx) * t, prev.sy + (curr.sy - prev.sy) * t);
          ctx.stroke();
          ctx.beginPath();
          drawing = false;
        } else if (!prevOn && currOn) {
          const denom = prev.z - curr.z;
          const t = Math.abs(denom) > 1e-5 ? prev.z / denom : 0.5;
          ctx.moveTo(prev.sx + (curr.sx - prev.sx) * t, prev.sy + (curr.sy - prev.sy) * t);
          ctx.lineTo(curr.sx, curr.sy);
          drawing = true;
        }
        prev = curr;
        prevOn = currOn;
      }
      if (drawing) {
        ctx.stroke();
      }

      // Precision astrolabe degree tick marks (hero/medium only)
      if (!compact && ticks > 0) {
        for (let i = 0; i < ticks; i++) {
          const theta = (i / ticks) * Math.PI * 2;
          const isMajor = i % 6 === 0;
          const p0 = rotatePoint({ x: Math.cos(theta) * radius, y: Math.sin(theta) * radius, z: 0 }, rx, ry, rz);
          const onSide = half === 'back' ? p0.z < 0 : p0.z >= 0;
          if (!onSide) continue;
          const tickLen = isMajor ? radius * 0.055 : radius * 0.025;
          const rIn = radius - tickLen;
          const p1 = rotatePoint({ x: Math.cos(theta) * rIn, y: Math.sin(theta) * rIn, z: 0 }, rx, ry, rz);
          const persp0 = fov / (fov - p0.z);
          const persp1 = fov / (fov - p1.z);
          const depthFactor = half === 'front' ? 0.65 + 0.35 * (p0.z / radius) : 0.25;
          ctx.beginPath();
          ctx.moveTo(cx + p0.x * persp0, cy + p0.y * persp0);
          ctx.lineTo(cx + p1.x * persp1, cy + p1.y * persp1);
          ctx.lineWidth = isMajor ? 1.1 : 0.65;
          ctx.strokeStyle = `rgba(244, 246, 250, ${(baseAlpha * depthFactor * (isMajor ? 0.95 : 0.5)).toFixed(3)})`;
          ctx.stroke();
        }
      }

      // Orbiting luminous star beads + silky dual-layer tapered comet light ribbons
      for (const node of nodes) {
        if (trailIntensity > 0.03) {
          const trailSegs = compact ? 12 : 28;
          const maxSpan = (node.bright ? 1.25 : 0.78) * trailIntensity;
          ctx.lineCap = 'butt';
          for (let s = 0; s < trailSegs; s++) {
            const t0 = s / trailSegs;
            const t1 = (s + 1) / trailSegs;
            const tMid = (t0 + t1) * 0.5;
            const a0 = node.angle - node.dir * t0 * maxSpan;
            const a1 = node.angle - node.dir * t1 * maxSpan;
            const p0 = project(a0);
            const p1 = project(a1);
            const onSide = half === 'back' ? p0.z < 0 && p1.z < 0 : p0.z >= 0 && p1.z >= 0;
            if (!onSide) continue;

            // Smooth exponential falloff & continuous snow-white -> corona-RGB color ramp (zero abrupt steps)
            const fade = Math.pow(1 - tMid, 2.25);
            const depthAlpha = half === 'front' ? 1.0 : 0.36;
            const mix = Math.min(1, tMid * 1.45);
            const cr = Math.round(244 + (rgb[0] - 244) * mix);
            const cg = Math.round(246 + (rgb[1] - 246) * mix);
            const cb = Math.round(250 + (rgb[2] - 250) * mix);
            const headR = node.size * p0.persp;

            // Soft outer atmospheric bloom ribbon
            ctx.beginPath();
            ctx.moveTo(p0.sx, p0.sy);
            ctx.lineTo(p1.sx, p1.sy);
            ctx.lineWidth = Math.max(0.8, headR * 1.55 * fade);
            ctx.strokeStyle = `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${(fade * depthAlpha * trailIntensity * 0.24).toFixed(3)})`;
            ctx.stroke();

            // Razor-fine luminous inner core filament
            ctx.beginPath();
            ctx.moveTo(p0.sx, p0.sy);
            ctx.lineTo(p1.sx, p1.sy);
            ctx.lineWidth = Math.max(0.35, headR * 0.58 * fade);
            ctx.strokeStyle = `rgba(${cr}, ${cg}, ${cb}, ${(fade * depthAlpha * trailIntensity * 0.88).toFixed(3)})`;
            ctx.stroke();
          }
          ctx.lineCap = 'round';
        }

        const pt = project(node.angle);
        const onSide = half === 'back' ? pt.z < 0 : pt.z >= 0;
        if (!onSide) continue;
        const rDot = node.size * pt.persp * (1 + trailIntensity * 0.12);
        const alpha = half === 'front' ? 0.96 : 0.42;

        // Soft glowing aura around star bead
        if (node.bright) {
          const glowMult = 4.0 + trailIntensity * 1.4;
          const g = ctx.createRadialGradient(pt.sx, pt.sy, 0, pt.sx, pt.sy, rDot * glowMult);
          g.addColorStop(0, `rgba(244, 246, 250, ${(alpha * 0.88).toFixed(3)})`);
          g.addColorStop(0.35, `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${(alpha * 0.40).toFixed(3)})`);
          g.addColorStop(1, `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, 0)`);
          ctx.fillStyle = g;
          ctx.beginPath();
          ctx.arc(pt.sx, pt.sy, rDot * glowMult, 0, Math.PI * 2);
          ctx.fill();
        }

        ctx.fillStyle = `rgba(244, 246, 250, ${alpha.toFixed(3)})`;
        ctx.beginPath();
        ctx.arc(pt.sx, pt.sy, rDot, 0, Math.PI * 2);
        ctx.fill();
      }
    };

    const drawLunarSphere = (
      cx: number,
      cy: number,
      moonR: number,
      phase: number,
      rgb: [number, number, number],
      isAlert: boolean,
      isScanning: boolean,
      tiltXCur: number,
      tiltYCur: number,
      t: number
    ) => {
      if (!moonCtx) return;
      const S = 256;
      const half = S / 2;
      const rad = half - 2;

      moonCtx.clearRect(0, 0, S, S);

      // 1. Base shadowed dark sphere (translucent midnight earthshine)
      moonCtx.save();
      moonCtx.beginPath();
      moonCtx.arc(half, half, rad, 0, Math.PI * 2);
      moonCtx.clip();

      const darkGrad = moonCtx.createRadialGradient(
        half - rad * 0.25,
        half - rad * 0.25,
        rad * 0.1,
        half,
        half,
        rad
      );
      darkGrad.addColorStop(0, 'rgba(30, 42, 68, 0.92)');
      darkGrad.addColorStop(1, 'rgba(13, 19, 34, 0.96)');
      moonCtx.fillStyle = darkGrad;
      moonCtx.fillRect(0, 0, S, S);

      // Whisper-faint lunar texture on dark side (earthshine)
      moonCtx.globalAlpha = 0.16;
      moonCtx.drawImage(moonTex, 0, 0, S, S);

      // 2. Compute smooth 3D lit lunar phase mask (CACHED by quantized phase so WebKit NEVER runs
      // CPU blur(7px) on every animation frame!)
      const p = Math.max(0.03, Math.min(1.0, phase));
      if (lctx) {
        const cacheKey = `${texVersion}:${Math.round(p * 100)}`;
        if (cacheKey !== lastLitCacheKey) {
          lastLitCacheKey = cacheKey;
          lctx.globalCompositeOperation = 'source-over';
          lctx.filter = 'none';
          lctx.clearRect(0, 0, S, S);
          lctx.drawImage(moonTex, 0, 0, S, S);

          // Apply crisp spherical phase shadow using soft feathered ellipse terminator
          lctx.globalCompositeOperation = 'destination-in';
          lctx.filter = 'blur(7px)';
          lctx.fillStyle = '#ffffff';
          lctx.beginPath();
          // Right semicircle lit (waxing toward full from right-top)
          lctx.arc(half, half, rad + 4, -Math.PI / 2, Math.PI / 2, false);
          // Terminator ellipse width shifts from +rad (thin crescent) -> 0 (half) -> -rad (full)
          const termX = Math.abs(1 - 2 * p) * (rad + 2);
          if (p < 0.5) {
            // Crescent: carve inward from the left of the right semicircle
            lctx.ellipse(half, half, termX, rad + 4, 0, Math.PI / 2, -Math.PI / 2, true);
          } else {
            // Gibbous -> Full: extend outward into the left hemisphere
            lctx.ellipse(half, half, termX, rad + 4, 0, Math.PI / 2, -Math.PI / 2, false);
          }
          lctx.closePath();
          lctx.fill();
          lctx.filter = 'none';
        }

        // Slight aesthetic tilt (-16 deg) + subtle mouse parallax rotation
        moonCtx.save();
        moonCtx.globalAlpha = 1;
        moonCtx.translate(half, half);
        moonCtx.rotate((-16 * Math.PI) / 180 + tiltXCur * 0.12);
        moonCtx.translate(-half, -half);
        moonCtx.drawImage(litMask, 0, 0);
        moonCtx.restore();
      }

      // 3. Soft directional specular sheen driven by cursor parallax
      moonCtx.globalAlpha = 1;
      const sheenX = half + rad * (0.34 - tiltXCur * 0.22);
      const sheenY = half + rad * (-0.32 - tiltYCur * 0.22);
      const sheen = moonCtx.createRadialGradient(sheenX, sheenY, rad * 0.05, sheenX, sheenY, rad * 1.1);
      sheen.addColorStop(0, `rgba(255, 255, 255, ${(0.18 + 0.14 * p).toFixed(3)})`);
      sheen.addColorStop(0.55, `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, 0.06)`);
      sheen.addColorStop(1, 'rgba(0, 0, 0, 0)');
      moonCtx.fillStyle = sheen;
      moonCtx.fillRect(0, 0, S, S);

      // Scanning soft equatorial light sweep
      if (isScanning) {
        const sweepY = ((Math.sin(t * 2.2) * 0.5 + 0.5) * 1.2 - 0.1) * S;
        const sg = moonCtx.createLinearGradient(0, sweepY - 26, 0, sweepY + 26);
        sg.addColorStop(0, 'rgba(134, 188, 252, 0)');
        sg.addColorStop(0.5, 'rgba(244, 246, 250, 0.24)');
        sg.addColorStop(1, 'rgba(134, 188, 252, 0)');
        moonCtx.fillStyle = sg;
        moonCtx.fillRect(0, 0, S, S);
      }

      // 4. Crisp Fresnel atmospheric rim highlight
      moonCtx.strokeStyle = isAlert
        ? 'rgba(240, 138, 138, 0.72)'
        : `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${(0.28 + 0.22 * p).toFixed(3)})`;
      moonCtx.lineWidth = isAlert ? 4.5 : 2.5;
      moonCtx.beginPath();
      moonCtx.arc(half, half, rad - 1, 0, Math.PI * 2);
      moonCtx.stroke();

      moonCtx.restore();

      // Composite moon buffer cleanly onto main Retina canvas
      ctx.drawImage(moonBuf, cx - moonR, cy - moonR, moonR * 2, moonR * 2);
    };

    const render = (now: number) => {
      rafId = requestAnimationFrame(render);
      if (document.hidden) return;

      const cur = liveRef.current;
      const isFastMotion =
        cur.state === 'scanning' ||
        cur.spinBoost > 0.08 ||
        cur.pulseProgress < 0.99 ||
        Math.abs(cur.targetTiltX - cur.curTiltX) > 0.02;
      const minFrameMs = isFastMotion ? 14 : document.hasFocus() ? 33 : 80;
      const elapsedMs = now - lastTs;
      if (elapsedMs < minFrameMs) return;

      const dt = Math.min(elapsedMs / 1000, 0.06);
      lastTs = now;

      if (!cur.reducedMotion) {
        elapsed += dt;
      }

      const ease = 1 - Math.exp(-dt * 7.5);
      cur.curTiltX += (cur.targetTiltX - cur.curTiltX) * ease;
      cur.curTiltY += (cur.targetTiltY - cur.curTiltY) * ease;

      const targetPhase = computeTargetIllumination(cur.state, cur.healthScore);
      cur.curPhase += (targetPhase - cur.curPhase) * (1 - Math.exp(-dt * 3.5));

      const targetRgb = getCoronaRGB(cur.state, cur.weather);
      const colorEase = 1 - Math.exp(-dt * 3.2);
      cur.curRgb = [
        cur.curRgb[0] + (targetRgb[0] - cur.curRgb[0]) * colorEase,
        cur.curRgb[1] + (targetRgb[1] - cur.curRgb[1]) * colorEase,
        cur.curRgb[2] + (targetRgb[2] - cur.curRgb[2]) * colorEase,
      ];
      const rgb: [number, number, number] = [
        Math.round(cur.curRgb[0]),
        Math.round(cur.curRgb[1]),
        Math.round(cur.curRgb[2]),
      ];

      const targetScan = cur.state === 'scanning' ? 1 : 0;
      cur.curScanMix += (targetScan - cur.curScanMix) * (1 - Math.exp(-dt * 4));

      if (cur.pulseProgress < 1) {
        cur.pulseProgress = Math.min(1, cur.pulseProgress + dt * 1.15);
      }
      cur.spinBoost *= Math.exp(-dt * 2.8);

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, width, height);

      const cx = width / 2;
      const cy = height / 2;
      const minDim = Math.min(width, height);
      const breath = cur.reducedMotion ? 0 : Math.sin(elapsed * 1.4) * 0.015;
      const moonR = minDim * (cur.compact ? 0.25 : 0.215) * (1 + breath);

      // 1. Soft radial lunar corona bloom
      const coronaR = minDim * (cur.state === 'alert' ? 0.46 : 0.48);
      const pulseAlpha =
        cur.state === 'alert'
          ? 0.26 + Math.sin(elapsed * 4.2) * 0.08
          : cur.state === 'sleepy'
            ? 0.14
            : 0.22 + cur.curPhase * 0.08;
      const corona = ctx.createRadialGradient(cx, cy, moonR * 0.55, cx, cy, coronaR);
      corona.addColorStop(0, `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${pulseAlpha.toFixed(3)})`);
      corona.addColorStop(0.55, `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${(pulseAlpha * 0.30).toFixed(3)})`);
      corona.addColorStop(1, `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, 0)`);
      ctx.fillStyle = corona;
      ctx.beginPath();
      ctx.arc(cx, cy, coronaR, 0, Math.PI * 2);
      ctx.fill();

      // 2. Click shockwave pulse ring + rhythmic orbital pulse while actively scanning
      if (cur.pulseProgress < 1 && !cur.reducedMotion) {
        const pr = moonR + cur.pulseProgress * (minDim * 0.34);
        const pa = (1 - cur.pulseProgress) * 0.55;
        ctx.beginPath();
        ctx.arc(cx, cy, pr, 0, Math.PI * 2);
        ctx.lineWidth = 1.4;
        ctx.strokeStyle = `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${pa.toFixed(3)})`;
        ctx.stroke();
      }
      if (cur.curScanMix > 0.08 && !cur.reducedMotion && !cur.compact) {
        const scanWave = (elapsed * 0.72) % 1;
        const sr = moonR + scanWave * (minDim * 0.32);
        const sa = (1 - scanWave) * 0.34 * cur.curScanMix;
        ctx.beginPath();
        ctx.arc(cx, cy, sr, 0, Math.PI * 2);
        ctx.lineWidth = 1.1;
        ctx.strokeStyle = `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${sa.toFixed(3)})`;
        ctx.stroke();
      }

      // Smoothly integrate BOTH bead orbital speed AND 3D ring-cage gimbal speed (flywheel inertia!)
      const targetSpeed =
        cur.state === 'scanning'
          ? 7.8
          : cur.state === 'alert'
            ? 2.2
            : cur.state === 'sleepy'
              ? 0.35
              : 0.85;
      const desiredSpeed = targetSpeed + cur.spinBoost * 4.5;
      const accelRate = desiredSpeed > curSpeed ? 3.4 : 2.1;
      curSpeed += (desiredSpeed - curSpeed) * (1 - Math.exp(-dt * accelRate));

      // Actual 3D ring hoops physically spin & tumble through 3D space like a tri-axial celestial gyroscope!
      const targetGimbalSpeed =
        cur.state === 'scanning'
          ? 3.85
          : cur.state === 'alert'
            ? 0.65
            : cur.state === 'sleepy'
              ? 0.06
              : 0.18;
      const desiredGimbal = targetGimbalSpeed + cur.spinBoost * 2.4;
      const gimbalAccel = desiredGimbal > curGimbalSpeed ? 3.2 : 1.8;
      curGimbalSpeed += (desiredGimbal - curGimbalSpeed) * (1 - Math.exp(-dt * gimbalAccel));

      if (!cur.reducedMotion) {
        orbitPhase += dt * curSpeed;
        gimbalA += dt * curGimbalSpeed * 1.15;
        gimbalB += dt * curGimbalSpeed * 0.88;
        gimbalC += dt * curGimbalSpeed * 0.66;
      }

      const trailIntensity = cur.reducedMotion ? 0 : Math.min(1, Math.max(0, (curSpeed - 1.35) / 5.4));

      const tiltXRad = cur.curTiltY * 0.38;
      const tiltYRad = cur.curTiltX * 0.42;

      // Ring 1 (Inner Equatorial Astrolabe — physically tumbles around X & Y in 3D space!)
      const r1 = minDim * (cur.compact ? 0.38 : 0.325);
      const r1x = 1.08 + gimbalA + tiltXRad;
      const r1y = 0.32 + gimbalB * 0.65 + tiltYRad;
      const r1z = orbitPhase * 0.55;
      const r1Nodes = [
        { angle: orbitPhase * 1.05, size: cur.compact ? 2.0 : 2.6, bright: true, dir: 1 as const },
        { angle: orbitPhase * 1.05 + Math.PI, size: cur.compact ? 1.3 : 1.7, bright: cur.curScanMix > 0.3, dir: 1 as const },
      ];

      // Ring 2 (Inclined Ecliptic Astrolabe — counter-tumbles orthogonally in 3D space!)
      const r2 = minDim * (cur.compact ? 0.45 : 0.405);
      const r2x = -0.92 - gimbalB * 0.95 + tiltXRad * 1.15;
      const r2y = -0.48 + gimbalA * 0.82 + tiltYRad * 1.15;
      const r2z = -orbitPhase * 0.48;
      const r2Nodes = [
        { angle: -orbitPhase * 1.2 + 0.9, size: cur.compact ? 1.8 : 2.3, bright: true, dir: -1 as const },
        { angle: -orbitPhase * 1.2 + 0.9 + Math.PI, size: cur.compact ? 1.2 : 1.6, bright: cur.curScanMix > 0.4, dir: -1 as const },
      ];

      // Ring 3 (Outer Celestial Caliper Ring — sweeping third-axis 3D gimbal rotation!)
      const r3 = minDim * 0.465;
      const r3x = 0.44 + gimbalC * 0.92 + tiltXRad * 0.75;
      const r3y = -0.22 - gimbalA * 0.58 + tiltYRad * 0.75;
      const r3z = orbitPhase * 0.34;
      const r3Nodes = [
        { angle: orbitPhase * 0.85 + 2.1, size: 2.1, bright: true, dir: 1 as const },
        { angle: orbitPhase * 0.85 + 5.2, size: 1.5, bright: cur.curScanMix > 0.3, dir: 1 as const },
      ];

      // 3. Draw BACK halves of all rings behind the Moon
      if (!cur.compact) {
        drawOrbitalRing(cx, cy, r3, r3x, r3y, r3z, 'back', 0.20 + cur.curScanMix * 0.30, 0.9, rgb, 36, r3Nodes, trailIntensity);
      }
      drawOrbitalRing(cx, cy, r2, r2x, r2y, r2z, 'back', 0.34 + cur.curScanMix * 0.26, 1.05, rgb, 0, r2Nodes, trailIntensity);
      drawOrbitalRing(cx, cy, r1, r1x, r1y, r1z, 'back', 0.46 + cur.curScanMix * 0.26, 1.15, rgb, 48, r1Nodes, trailIntensity);

      // 4. Draw sculpted 3D Lunar Sphere in the center
      drawLunarSphere(
        cx,
        cy,
        moonR,
        cur.curPhase,
        rgb,
        cur.state === 'alert',
        cur.state === 'scanning',
        cur.curTiltX,
        cur.curTiltY,
        elapsed
      );

      // 5. Draw FRONT halves of all rings wrapping cleanly in front of the Moon
      drawOrbitalRing(cx, cy, r1, r1x, r1y, r1z, 'front', 0.56 + cur.curScanMix * 0.30, 1.2, rgb, 48, r1Nodes, trailIntensity);
      drawOrbitalRing(cx, cy, r2, r2x, r2y, r2z, 'front', 0.42 + cur.curScanMix * 0.28, 1.05, rgb, 0, r2Nodes, trailIntensity);
      if (!cur.compact) {
        drawOrbitalRing(cx, cy, r3, r3x, r3y, r3z, 'front', 0.24 + cur.curScanMix * 0.34, 0.95, rgb, 36, r3Nodes, trailIntensity);
      }
    };

    rafId = requestAnimationFrame(render);

    return () => {
      if (texTimer) window.clearTimeout(texTimer);
      cancelAnimationFrame(rafId);
      ro.disconnect();
    };
  }, []);

  return <canvas ref={canvasRef} aria-hidden="true" className="h-full w-full" />;
};
