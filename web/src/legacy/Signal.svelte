<script lang="ts">
  import { onMount } from 'svelte';
  import { lobe, contraction as heartbeat, echoDelay } from '../lib/pulse';
  import { initialTrace, type TraceColors } from '../lib/theme';

  type Props = {
    mode: string;
    reduced: boolean;
    large: boolean;
    home: boolean;
    colors?: TraceColors;
  };
  let { mode, reduced, large, home, colors }: Props = $props();
  let canvas: HTMLCanvasElement;
  let restart: (() => void) | undefined;
  $effect(() => {
    mode;
    reduced;
    large;
    home;
    colors;
    restart?.();
  });

  onMount(() => {
    const ctx = canvas.getContext('2d')!;
    const { sin, cos, exp } = Math;
    const start = performance.now();
    let frame = 0,
      timer = 0,
      previous = '',
      settle = -Infinity;
    let beat = -Infinity,
      nextBeat = -Infinity,
      wasHome = false,
      lastPaint = -Infinity;
    let w = 0,
      h = 0;

    // A theme enters on the centre beat and travels to both ends. Retain
    // overlapping fronts during rapid previews so Escape can reverse a change.
    const sweep = 455;
    const inks = [{ at: -Infinity, colors: initialTrace() }];

    function updateInks(now: number) {
      const current = inks[inks.length - 1].colors;
      if (
        colors &&
        (colors.hot !== current.hot ||
          colors.accent !== current.accent ||
          colors.echo !== current.echo)
      ) {
        inks.push({ at: now, colors });
        if (home && mode === 'idle') nextBeat = -Infinity;
      }
      if (document.hidden || reduced || mode === 'sleep' || mode === 'failed') {
        inks.splice(0, inks.length - 1);
      }
    }

    function stroke(role: keyof TraceColors, now: number) {
      if (inks.length === 1) return inks[0].colors[role];
      const gradient = ctx.createLinearGradient(0, 0, w, 0);
      for (let i = 1; i < inks.length; i++) {
        const edge = 0.5 - 0.55 * ((now - inks[i].at) / sweep);
        const outer = Math.max(0, edge - 0.05);
        const inner = Math.min(0.5, edge + 0.05);
        gradient.addColorStop(outer, inks[i - 1].colors[role]);
        gradient.addColorStop(inner, inks[i].colors[role]);
        gradient.addColorStop(1 - inner, inks[i].colors[role]);
        gradient.addColorStop(1 - outer, inks[i - 1].colors[role]);
      }
      return gradient;
    }

    function resize() {
      const box = canvas.getBoundingClientRect();
      w = box.width;
      h = box.height;
      const scale = Math.min(3, window.devicePixelRatio || 1);
      canvas.width = Math.round(w * scale);
      canvas.height = Math.round(h * scale);
      ctx.setTransform(scale, 0, 0, scale, 0, 0);
      if (!document.hidden) paint(performance.now());
    }

    function paint(now: number) {
      if (!w || !h) return;
      lastPaint = now;
      ctx.clearRect(0, 0, w, h);
      const time = reduced ? 0 : (now - start) / 1000;
      const active = mode === 'resolving' || mode === 'buffering';
      const quiet = mode === 'failed' || mode === 'sleep' || reduced;
      const atHome = home && mode === 'idle';
      const living = atHome && !reduced;
      const spread = mode === 'sleep' ? 0 : reduced ? 1 : Math.min(1, (now - settle) / 440);
      const amplitude = large ? Math.min(h * 0.447, w * 0.071) : Math.min(h * 0.34, 32);
      while (inks.length > 1 && now >= inks[1].at + sweep) inks.shift();
      const hot = stroke('hot', now),
        echo = stroke('echo', now),
        accent = stroke('accent', now);
      const steps = Math.max(300, Math.round(w / 1.35));
      for (const v of [-3, 3, -1, 1, -2, 2, 0]) {
        const dashed = Math.abs(v) % 2 === 1;
        const age = Number.isFinite(beat) ? now - beat - (v === 3 ? echoDelay : 0) : -1;
        const contraction = living ? heartbeat(age) : 0;
        const pulse = living ? contraction : quiet || active ? 0 : lobe(age, 560, 560);
        const shift = (v * 0.0038 + (v === 3 ? 0.014 * pulse : 0)) * spread;
        const phase = v * 0.235 - (living ? (time * 2 * Math.PI) / 8.4 : 0);
        const strength = large
          ? living
            ? 0.84 + 0.26 * contraction
            : 1
          : reduced
            ? 0.68
            : 0.2 + 0.8 * contraction;
        // Two soft ripples leave the centre as each beat subsides.
        const wave = living ? lobe(age - 85, 180, 850) : 0;
        const radius = (age - 135) * 0.00052;
        ctx.beginPath();
        ctx.lineWidth = large
          ? (dashed ? 1.55 : v === 0 ? 2.9 : 1.55) * Math.max(0.7, w / 1080)
          : v === 0
            ? 1.45
            : 1;
        ctx.strokeStyle = v === 0 ? hot : dashed ? echo : accent;
        ctx.globalAlpha = v === 0 ? 0.97 : dashed ? 0.58 : 0.76;
        ctx.setLineDash(dashed ? (large ? [4.6, 8.6] : [3, 7]) : []);
        for (let i = 0; i <= steps; i++) {
          const x = i / steps,
            u = x - 0.5;
          let y = 0;
          if (large || atHome) {
            const z = (u + 0.0075 - shift * 0.54) * (1 + 0.07 * contraction);
            const carrier =
              0.192 * cos((x - 0.013) * 17.85 + phase) * (1 - 0.98 * exp(-z * z * 59.29)) +
              0.02 * sin(x * 24 - phase);
            const peak = 1.07 * exp(-z * z * 529) * sin(z * 111);
            const d = Math.abs(u) - radius;
            const ripple = wave ? wave * sin(60 * d) * exp(-d * d * 145) : 0;
            const signal = peak * strength * (1 + 0.029 * v) + ripple * (large ? 0.14 : 0.27);
            y = large
              ? amplitude * (carrier + signal + 0.012 * v)
              : (v * 0.85 + amplitude * (0.53 * carrier + signal)) * spread;
          } else if (active) {
            const s = mode === 'resolving' ? 1 : 0.48;
            y =
              Math.min(amplitude, 25) *
              (0.55 * sin(x * 11 + time * 2 + v * 0.39 * s) +
                0.25 * sin(23 * x - time * 2.7 + v * 0.53 * s) +
                0.08 * v * s);
          } else {
            const z = u - shift;
            y = v * 0.85 * spread + pulse * 2.8 * sin(119 * z) * exp(-z * z * 235);
          }
          if (!large) y *= Math.min(1, Math.min(x, 1 - x) * 18);
          if (i === 0) ctx.moveTo(0, h / 2 + y);
          else ctx.lineTo(x * w, h / 2 + y);
        }
        ctx.stroke();
      }
      ctx.globalAlpha = 1;
    }

    function stop() {
      window.clearTimeout(timer);
      cancelAnimationFrame(frame);
    }
    function schedule(now: number) {
      if (document.hidden || mode === 'sleep') return;
      const moving = !reduced && mode !== 'failed';
      if (home !== wasHome) {
        nextBeat = -Infinity;
        wasHome = home;
      }
      if (moving && now >= nextBeat) {
        // Only Home beats immediately. Elsewhere allow a long quiet interval.
        beat = nextBeat === -Infinity && !home ? -Infinity : now;
        nextBeat = now + (home ? 1200 + Math.random() * 400 : 4000 + Math.random() * 3000);
      }
      const animate =
        moving &&
        (home ||
          inks.length > 1 ||
          mode === 'resolving' ||
          mode === 'buffering' ||
          now < settle + 450 ||
          now < beat + 1170);
      // The desktop can refresh at 165 Hz. Avoid redrawing the entire trace that often.
      if (!animate || now - lastPaint >= 1000 / 60 - 0.5) paint(now);
      if (animate) frame = requestAnimationFrame(schedule);
      else if (moving)
        timer = window.setTimeout(() => schedule(performance.now()), Math.max(1, nextBeat - now));
    }
    restart = () => {
      stop();
      const now = performance.now();
      if (previous === 'sleep' && mode !== 'sleep') settle = now;
      previous = mode;
      updateInks(now);
      lastPaint = -Infinity;
      if (document.hidden) return;
      if (mode === 'sleep') paint(now);
      else schedule(now);
    };
    const observer = new ResizeObserver(resize);
    observer.observe(canvas);
    document.addEventListener('visibilitychange', restart);
    resize();
    restart();
    return () => {
      stop();
      observer.disconnect();
      document.removeEventListener('visibilitychange', restart!);
    };
  });
</script>

<canvas bind:this={canvas} aria-hidden="true" class={{ large }}></canvas>

<style>
  canvas {
    position: absolute;
    pointer-events: none;
    width: 100%;
    height: var(--rail);
    bottom: 0;
    left: 50%;
    transform: translateX(-50%);
    z-index: 0;
  }
  canvas.large {
    width: var(--art);
    height: calc(var(--art) * 0.19);
    bottom: auto;
    top: calc(49% + var(--art) * 0.052);
    transform: translate(-50%, -50%);
  }
</style>
