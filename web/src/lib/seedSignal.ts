import { contraction, echoDelay } from './pulse';
import { initialTrace } from './theme';
import { streamFit } from './streamFit';
import type { Release } from './types';

type Sample = {
  row: Release;
  selected: boolean;
  checking: boolean;
  active: boolean;
  reduced: boolean;
};
type Cell = {
  canvas: HTMLCanvasElement;
  sample: Sample;
  offset: number;
  dirty: boolean;
  w: number;
  h: number;
  ctx?: CanvasRenderingContext2D;
};

function delay(key: string) {
  let value = 0;
  for (const char of key) value = (value * 31 + char.charCodeAt(0)) | 0;
  return Math.abs(value % 240);
}

// One observer and one frame clock for the whole column. Sleeping cells never
// allocate a canvas backing store until they first enter the viewport.
export function createSignals(visibleRows: (ids: string[]) => void) {
  const cells = new Map<HTMLCanvasElement, Cell>();
  const visible = new Set<Cell>();
  let intersect: IntersectionObserver, resize: ResizeObserver, theme: MutationObserver;
  let frame = 0,
    last = 0;
  let colors: ReturnType<typeof initialTrace> & { base: string };
  function color() {
    colors = {
      ...initialTrace(),
      base: getComputedStyle(document.documentElement).getPropertyValue('--base').trim()
    };
    for (const c of visible) c.dirty = true;
    schedule();
  }
  function report() {
    visibleRows(Array.from(visible, (c) => c.sample.row.id));
    schedule();
  }
  function schedule() {
    if (!frame && visible.size && !document.hidden) frame = requestAnimationFrame(paint);
  }
  function paint(now: number) {
    frame = 0;
    if (document.hidden) return;
    if (now - last < 30) {
      schedule();
      return;
    }
    last = now;
    let moving = false;
    for (const c of visible) {
      const { sample: s, w, h, ctx } = c;
      if (!s.active || !ctx || !w || !h) continue;
      const animate = s.selected && !s.reduced;
      if (!c.dirty && !animate) continue;
      c.dirty = false;
      ctx.clearRect(0, 0, w, h);
      const { power, rank } = streamFit(s.row);
      if (rank === undefined && !(s.checking && animate)) continue;
      moving ||= animate && (power > 0 || s.checking);
      const period = 2150 - 1210 * power;
      const t = (now + c.offset) % period;
      const hue = s.selected ? colors.base : colors.hot;
      if (!power) {
        ctx.lineWidth = 1;
        ctx.strokeStyle = hue;
        ctx.globalAlpha = 0.27;
        ctx.beginPath();
        ctx.moveTo(0, h / 2);
        ctx.lineTo(w, h / 2);
        ctx.stroke();
      } else {
        for (const v of [-3, 3, -2, 2, -1, 1, 0]) {
          const echo = v === 3;
          const beat = !animate ? 0.68 : contraction(t - (echo ? echoDelay : 0));
          const amplitude = h * (0.19 + 0.34 * beat) * power;
          ctx.lineWidth = v === 0 ? 0.8 + power : 0.75;
          ctx.globalAlpha = (v === 0 ? 0.85 : echo ? 0.44 : 0.26) * (0.5 + 0.5 * power);
          ctx.strokeStyle = s.selected ? hue : v === 0 ? hue : echo ? colors.echo : colors.accent;
          ctx.beginPath();
          const steps = Math.max(50, Math.round(w * 0.83));
          for (let i = 0; i <= steps; i++) {
            const x = i / steps,
              u = x - 0.38;
            const z = u - v * 0.007 - (echo ? 0.025 * beat : 0);
            const peak = Math.sin(47 * z) * Math.exp(-z * z * 106);
            const tail = 0.16 * Math.sin(x * 18 + v * 0.45) * Math.sin(Math.PI * x);
            const y = h / 2 + amplitude * (peak + tail) + v * 0.46 * power * Math.sin(Math.PI * x);
            if (i) ctx.lineTo(x * w, y);
            else ctx.moveTo(0, y);
          }
          ctx.stroke();
        }
      }
      if (s.checking && animate) {
        ctx.fillStyle = hue;
        ctx.globalAlpha = 0.6;
        ctx.fillRect(((now % 900) / 900) * w, 1, 1, h - 2);
      }
    }
    if (moving) schedule();
  }
  function start() {
    color();
    theme = new MutationObserver(color);
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ['style'] });
    document.addEventListener('visibilitychange', schedule);
    intersect = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          const c = cells.get(entry.target as HTMLCanvasElement);
          if (c) {
            if (entry.isIntersecting) {
              visible.add(c);
              resize.observe(c.canvas);
            } else {
              visible.delete(c);
              resize.unobserve(c.canvas);
            }
          }
        }
        report();
      },
      { threshold: 0.05 }
    );
    resize = new ResizeObserver((entries) => {
      for (const entry of entries) {
        const canvas = entry.target as HTMLCanvasElement;
        const c = cells.get(canvas);
        if (!c) continue;
        c.dirty = true;
        c.w = entry.contentRect.width;
        c.h = entry.contentRect.height;
        if (!c.w || !c.h) continue;
        const scale = Math.min(2, window.devicePixelRatio || 1);
        canvas.width = Math.round(c.w * scale);
        canvas.height = Math.round(c.h * scale);
        c.ctx = canvas.getContext('2d') || undefined;
        c.ctx?.setTransform(scale, 0, 0, scale, 0, 0);
      }
      schedule();
    });
  }
  return (canvas: HTMLCanvasElement, sample: Sample) => {
    if (!cells.size) start();
    const cell: Cell = { canvas, sample, dirty: true, offset: delay(sample.row.id), w: 0, h: 0 };
    cells.set(canvas, cell);
    intersect.observe(canvas);

    return {
      update(value: Sample) {
        cell.dirty = true;
        cell.sample = value;
        schedule();
      },
      destroy() {
        resize.unobserve(canvas);
        intersect.unobserve(canvas);
        cells.delete(canvas);
        if (visible.delete(cell)) report();
        if (!cells.size) {
          theme.disconnect();
          resize.disconnect();
          intersect.disconnect();
          document.removeEventListener('visibilitychange', schedule);
          cancelAnimationFrame(frame);
          frame = 0;
        }
      }
    };
  };
}
