import { test, expect, type Page } from '@playwright/test';
import type { Item } from '../src/lib/types';

const lastFilm: Item = {
  key: 'local.1',
  title: { id: 'local', kind: 'local', name: 'Afterglow' },
  release: 'Afterglow',
  file: { id: 1, path: 'Afterglow.mkv', length: 1 },
  position: 1200,
  duration: 5400,
  updated: 1,
  finished: false,
  subOff: false,
  controls: { scale: 'Fit', compressor: 'Off', volume: 95 }
};

async function home(page: Page, resume = false) {
  await page.clock.install({ time: new Date('2026-01-01T12:00:00Z') });
  await page.clock.pauseAt(new Date('2026-01-01T12:00:01Z'));
  await page.route('**/api/history*', (route) => route.fulfill({ json: resume ? [lastFilm] : [] }));
  await page.goto('/?advanced');
  await expect(page.locator('h1:visible')).toHaveText(resume ? 'Afterglow' : 'What’s on tonight?');
  await page.evaluate(() => document.fonts.ready);
  await page.clock.runFor(64);
}

// Measure the rendered ink in the centre of the trace, independent of the canvas's CSS size.
async function pulse(page: Page) {
  return page.locator('canvas.signal').evaluate((canvas: HTMLCanvasElement) => {
    const { width, height } = canvas;
    const strip = Math.round(width / 6);
    const { data } = canvas.getContext('2d')!.getImageData((width - strip) / 2, 0, strip, height);
    let first = height,
      last = -1;
    for (let i = 3; i < data.length; i += 4) {
      if (data[i] < 24) continue;
      const row = Math.floor(i / (4 * strip));
      first = Math.min(row, first);
      last = row;
    }
    return { extent: last - first + 1, margin: Math.min(first, height - 1 - last) };
  });
}

for (const resume of [false, true]) {
  test(
    (resume ? 'resume' : 'empty') + ' home has a visible pulse without clipping or layout shifts',
    async ({ page }) => {
      await page.emulateMedia({ reducedMotion: 'no-preference' });
      await page.setViewportSize({ width: 2752, height: 1152 });
      await home(page, resume);
      const heading = page.locator('h1:visible');
      const before = await heading.boundingBox();
      const samples = [];
      for (let i = 0; i < 36; i++) {
        samples.push(await pulse(page));
        await page.clock.runFor(48);
      }
      const heights = samples.map((s) => s.extent);
      expect(Math.max(...heights) - Math.min(...heights)).toBeGreaterThan(20);
      expect(Math.min(...samples.map((s) => s.margin))).toBeGreaterThan(0);
      expect(await heading.boundingBox()).toEqual(before);
    }
  );
}

test('reduced motion keeps the waveform, and hiding Home suspends rendering', async ({ page }) => {
  await home(page);
  const still = await pulse(page);
  expect(still.extent).toBeGreaterThan(16);
  await page.clock.runFor(1700);
  expect(await pulse(page)).toEqual(still);
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await expect(page.locator('.console')).not.toHaveClass(/reduced/);
  await page.clock.runFor(144);
  expect(await pulse(page)).not.toEqual(still);
  const hide = (hidden: boolean) =>
    page.evaluate((value) => {
      Object.defineProperty(document, 'hidden', { value, configurable: true });
      document.dispatchEvent(new Event('visibilitychange'));
    }, hidden);
  await hide(true);
  const frozen = await pulse(page);
  await page.clock.runFor(2000);
  expect(await pulse(page)).toEqual(frozen);
  await hide(false);
  await page.clock.runFor(800);
  expect(await pulse(page)).not.toEqual(frozen);
});

test('the trace goes still while mpv owns playback', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await home(page, true);
  await page.route('**/api/open', (route) =>
    route.fulfill({
      json: {
        id: 'test',
        revision: 10,
        state: 'playing',
        active: true,
        title: lastFilm.title,
        position: 12,
        duration: 5400
      }
    })
  );
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: 'Stop' })).toBeVisible();
  await page.clock.runFor(192);
  const asleep = await pulse(page);
  expect(asleep.extent).toBeLessThanOrEqual(3);
  await page.clock.runFor(1900);
  expect(await pulse(page)).toEqual(asleep);
});

// Keep the real session stream. Inject only the picker event into this tab.
// The Go stream test covers the file replacements and event serialization.
async function themePreview(page: Page) {
  await page.addInitScript(() => {
    window.EventSource = class extends EventSource {
      constructor(url: string | URL, init?: EventSourceInit) {
        super(url, init);
        window.addEventListener('desktop-choice', (event) => {
          this.dispatchEvent(new MessageEvent('theme', { data: (event as CustomEvent).detail }));
        });
      }
    };
  });
  await home(page);
  await page.waitForFunction(
    () => document.documentElement.style.getPropertyValue('--base') === '#160910'
  );
  return () =>
    page.evaluate(() => {
      const theme = {
        name: 'Rose paper',
        scheme: 'light',
        colors: {
          base: '#f2e6e8',
          panel: '#ead5dd',
          raised: '#eedee3',
          border: '#d3a4b3',
          'rail-color': '#b58494',
          text: '#36121e',
          soft: '#4d2b36',
          accent: '#982747',
          hot: '#6f1234',
          dim: '#673045',
          hover: '#551228',
          echo: '#b36177'
        }
      };
      window.dispatchEvent(new CustomEvent('desktop-choice', { detail: JSON.stringify(theme) }));
    });
}

// Sample the solid trace, excluding the dimmer echoes and antialiased edges.
function ink(page: Page, fraction: number, rgb: number[]) {
  return page.locator('canvas.signal').evaluate(
    (canvas: HTMLCanvasElement, { fraction, rgb }) => {
      const { width, height } = canvas;
      const strip = Math.floor(width * 0.09);
      const { data } = canvas.getContext('2d')!.getImageData(width * fraction, 0, strip, height);
      let matches = 0;
      for (let i = 0; i < data.length; i += 4) {
        if (data[i + 3] > 215 && rgb.every((value, j) => Math.abs(value - data[i + j]) < 9))
          matches++;
      }
      return matches;
    },
    { fraction, rgb }
  );
}

const velvetHot = [255, 128, 152];
const paperHot = [111, 18, 52];

test('the next beat carries desktop ink out from the centre without shifting the title', async ({
  page
}) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  const preview = await themePreview(page);
  const title = page.locator('h1:visible');
  const box = await title.boundingBox();
  await preview();
  await page.clock.runFor(160);
  await expect(title).toHaveCSS('color', 'rgb(54, 18, 30)');
  expect(await ink(page, 0.455, paperHot)).toBeGreaterThan(15);
  expect(await ink(page, 0.05, velvetHot)).toBeGreaterThan(15);
  expect(await ink(page, 0.86, velvetHot)).toBeGreaterThan(15);
  await page.clock.runFor(460);
  expect(await ink(page, 0.05, paperHot)).toBeGreaterThan(15);
  expect(await ink(page, 0.86, paperHot)).toBeGreaterThan(15);
  expect(await title.boundingBox()).toEqual(box);
});

test('reduced motion applies a desktop preview across the entire trace immediately', async ({
  page
}) => {
  const preview = await themePreview(page);
  await preview();
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'light');
  await expect(page.locator('meta[name=theme-color]')).toHaveAttribute('content', '#f2e6e8');
  expect(await ink(page, 0.05, paperHot)).toBeGreaterThan(15);
  expect(await ink(page, 0.455, paperHot)).toBeGreaterThan(15);
  const still = await pulse(page);
  await page.clock.runFor(560);
  expect(await pulse(page)).toEqual(still);
});

test('the marquee moves without moving the controls, and freezes for reduced motion', async ({
  page
}) => {
  await home(page, true);
  const scene = page.locator('.street canvas');
  const lights = () =>
    scene.evaluate((el: HTMLCanvasElement) => {
      const ctx = el.getContext('2d')!;
      return Array.from(ctx.getImageData(300, 105, 240, 1).data);
    });
  const before = await lights();
  const bounds = await page.locator('.hero .actions').boundingBox();
  await page.clock.runFor(500);
  expect(await lights()).toEqual(before);
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await expect(page.locator('.console')).not.toHaveClass(/reduced/);
  const first = await lights();
  await page.clock.runFor(430);
  expect(await lights()).not.toEqual(first);
  expect(await page.locator('.hero .actions').boundingBox()).toEqual(bounds);
  await page.evaluate(() => {
    Object.defineProperty(document, 'hidden', { value: true, configurable: true });
    document.dispatchEvent(new Event('visibilitychange'));
  });
  const asleep = await lights();
  await page.clock.runFor(600);
  expect(await lights()).toEqual(asleep);
});
