import { test, expect, type Page } from '@playwright/test';
import type { Release } from '../src/lib/types';

const base: Release = {
  id: 'ru',
  name: 'Signal RU',
  seeds: 92,
  size: 17 * 2 ** 30,
  quality: '2160p',
  encode: 'HEVC',
  format: 'Remux',
  range: ['Dolby Vision', 'HDR10+'],
  audio: [
    { lang: 'RUS', kind: 'Dub', studio: 'Studio' },
    { lang: 'ENG', kind: 'Original' }
  ],
  subs: [
    { lang: 'ENG', format: 'SRT', types: ['Forced'] },
    { lang: 'RUS', format: 'ASS', types: ['Full'] }
  ],
  score: 100,
  reasons: ['2160p'],
  trackers: ['Video'],
  checkable: true
};
const rows: Release[] = [
  base,
  {
    ...base,
    id: 'en',
    name: 'Signal EN',
    seeds: 10,
    quality: '720p',
    size: 4 * 2 ** 30,
    score: 61,
    audio: [
      { lang: 'RUS', kind: 'Original' },
      { lang: 'ENG', kind: 'Dub' }
    ],
    subs: [{ lang: 'RUS', format: 'PGS', types: ['Forced'] }],
    trackers: ['Movie']
  },
  {
    ...base,
    id: 'zero',
    name: 'Signal Z',
    quality: '1080p',
    seeds: 0,
    size: 8 * 2 ** 30,
    score: 42,
    checkable: false,
    audio: [{ lang: 'RUS', kind: 'Voice-over', variant: 'MVO' }],
    subs: undefined
  },
  {
    ...base,
    id: 'unknown',
    name: 'Signal X',
    quality: '',
    seeds: null,
    size: 0,
    score: 0,
    checkable: false,
    audio: undefined,
    subs: undefined
  }
];
const btn = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const current = (page: Page) => page.locator('button.release.selected');
const all = (page: Page) => page.locator('button.release');

async function load(page: Page, releases = rows) {
  page.on('pageerror', (e) => {
    throw e;
  });
  await page.route('**/api/sources', (r) =>
    r.fulfill({
      contentType: 'application/x-ndjson',
      body: JSON.stringify({ done: 1, total: 1, failed: 0, releases }) + '\n'
    })
  );
  await page.route('**/api/availability', (r) => r.fulfill({ json: [] }));
  await page.goto('/?advanced');
  await btn(page, 'Search titles').click();
  await btn(page, 'Releases').click();
  await page.getByLabel('Search', { exact: true }).fill('Signal');
  await page.keyboard.press('Enter');
  await expect(page.locator('.sources')).toBeVisible();
  await expect(current(page)).toBeVisible();
}

test('match audio roles, subtitle types and languages on the same track', async ({ page }) => {
  await load(page);
  await btn(page, 'Audio filter').click();
  await btn(page, 'Audio type Dub').click();
  await expect(all(page)).toHaveCount(2);
  await btn(page, 'Audio language RUS').click();
  await expect(all(page)).toHaveCount(1);
  await expect(current(page)).toContainText('Signal RU');
  await btn(page, 'Audio type Original').click();
  await expect(all(page)).toHaveCount(2);
  await page.keyboard.press('Escape');
  await expect(btn(page, 'Audio filter')).toHaveAttribute('aria-expanded', 'false');
  await btn(page, 'Subtitles filter').click();
  await btn(page, 'Subtitle language RUS').click();
  await btn(page, 'Subtitle type Forced').click();
  await expect(all(page)).toHaveCount(1);
  await expect(current(page)).toContainText('Signal EN');
  await btn(page, 'Subtitle format SRT').click();
  await expect(all(page)).toHaveCount(0);
  await btn(page, 'Done').click();
  await btn(page, 'Clear filters').click();
  await expect(all(page)).toHaveCount(4);
});

test('bounds, unknowns, pinned view and secondary sort', async ({ page }) => {
  await load(page);
  await btn(page, 'Size filter').click();
  await page.getByLabel('Maximum size in GiB').fill('8');
  await page.getByLabel('Minimum size in GiB').fill('4');
  await expect(all(page)).toHaveCount(2);
  await btn(page, 'Swarm filter').click();
  await page.getByLabel('Minimum seeds').fill('1');
  await expect(all(page)).toHaveCount(1);
  await btn(page, 'Clear').click();
  await btn(page, 'Availability Zero reported').click();
  await expect(current(page)).toContainText('Signal Z');
  await btn(page, 'Reset').click();
  await btn(page, 'Swarm filter').click();
  await btn(page, 'Availability Unknown').click();
  await expect(current(page)).toContainText('Signal X');
  await btn(page, 'Reset').click();
  await btn(page, 'Sort by Resolution').click();
  await expect(current(page)).toContainText('Signal RU');
  await btn(page, 'Sort by Resolution').click();
  await expect(current(page)).toContainText('Signal EN');
  await btn(page, 'Sort by Size').click({ modifiers: ['Shift'] });
  await expect(btn(page, 'Sort by Size')).toContainText('²');
  await btn(page, 'Video filter').click();
  await btn(page, 'Resolution 1080p').click();
  await btn(page, 'Save view').click();
  await expect(btn(page, 'Saved')).toBeVisible();
  await page.reload();
  await btn(page, 'Search titles').click();
  await btn(page, 'Releases').click();
  await page.getByLabel('Search', { exact: true }).fill('Signal');
  await page.keyboard.press('Enter');
  await expect(current(page)).toContainText('Signal Z');
  await expect(all(page)).toHaveCount(1);
});

test('optional checks never run without opt-in, keep selection and distinguish zero from timeout', async ({
  page
}) => {
  let probes = 0;
  await page.route('**/api/check-swarm', (r) => {
    probes++;
    return r.fulfill({ json: { scraped: Date.now(), result: 'count', seeds: 0 } });
  });
  await load(page);
  await page.waitForTimeout(1000);
  expect(probes).toBe(0);
  await btn(page, 'Tests').click();
  await btn(page, 'Tracker').click();
  await expect(current(page).locator('.count.preview')).toHaveText('92');
  await expect(current(page)).toContainText('Signal RU');
  await expect(page.getByText('0 on tracker', { exact: false })).toBeVisible();
  await page.keyboard.press('ArrowDown');
  await page.route('**/api/check-swarm', (r) =>
    r.fulfill({ json: { scraped: Date.now(), result: 'unavailable' } })
  );
  await btn(page, 'Tracker').click();
  await expect(page.getByText('No tracker reply', { exact: false })).toBeVisible();
  await expect(current(page).locator('.count')).toHaveText('10');
  await page.keyboard.press('ArrowDown');
  await expect(btn(page, 'Tracker')).toHaveCount(0);
});

test('only visible rows since the last scroll are checked and cached inspections replace hints', async ({
  page
}) => {
  const reports: string[][] = [];
  const many = Array.from({ length: 60 }, (_, i) => ({
    ...base,
    id: 'r' + i,
    name: 'Signal ' + i,
    score: 100 - i
  }));
  await load(page, many);
  await page.route('**/api/availability', (r) => {
    const ids = r.request().postDataJSON().ids;
    reports.push(ids);
    return r.fulfill({
      json: [
        {
          id: ids[0],
          inspected: true,
          measuredQuality: '1080p',
          dimensions: '1920×804',
          audio: [{ kind: 'Original', lang: 'JPN' }],
          evidence: { peers: 5, seen: Date.now(), metadata: true }
        }
      ]
    });
  });
  await page
    .locator('.sources aside')
    .getByRole('button', { name: /^Stream/i })
    .click();
  await expect(page.getByText('5 peers in TorrServer')).toBeVisible();
  await expect(page.getByText('Inspected file', { exact: false })).toBeVisible();
  await expect(current(page)).toContainText('JPN');
  await expect(current(page)).toContainText('1080p');
  await expect(page.locator('.sources aside')).toContainText('1920×804');
  await page.keyboard.press('PageDown');
  await page.keyboard.press('PageDown');
  await expect.poll(() => reports.at(-1)?.[0]).toBe('r20');
  expect(reports.every((ids) => ids.length > 0 && ids.length <= 15)).toBeTruthy();
  await expect(current(page)).toContainText('Signal 20');
});

test('pulse amplitude, legibility, static reduced motion and keyboard focus', async ({ page }) => {
  await load(
    page,
    rows.map((r) => ({
      ...r,
      evidence: { live: { at: Date.now(), seeds: r.seeds || 0, peers: r.seeds || 0 } }
    }))
  );
  const traces = page.locator('.seed canvas');
  const amplitudes = () =>
    traces.evaluateAll((nodes) =>
      nodes.map((el) => {
        const c = el as HTMLCanvasElement;
        const pixels = c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data;
        let lo = c.height,
          hi = -1;
        for (let i = 3; i < pixels.length; i += 4)
          if (pixels[i] > 30) {
            const y = Math.floor(i / 4 / c.width);
            lo = Math.min(lo, y);
            hi = Math.max(hi, y);
          }
        return hi - lo + 1;
      })
    );
  await expect.poll(async () => (await amplitudes())[0]).toBeGreaterThan(8);
  const [a, b, z, un] = await amplitudes();
  expect(a).toBeGreaterThan(b);
  expect(Math.max(z, un)).toBeLessThan(4);
  const before = await traces.first().evaluate((c: HTMLCanvasElement) => c.toDataURL());
  await page.waitForTimeout(120);
  expect(await traces.first().evaluate((c: HTMLCanvasElement) => c.toDataURL())).toBe(before);
  const pos = await current(page).locator('.count').boundingBox();
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await expect.poll(async () => (await amplitudes())[0]).not.toBe(a);
  expect(await current(page).locator('.count').boundingBox()).toEqual(pos);
  await page.keyboard.press('/');
  await expect(page.getByLabel('Filter results')).toBeFocused();
});

test('responsive columns and a live cancellation when the page is hidden', async ({ page }) => {
  const errors: string[] = [];
  await load(page);
  for (const [width, height] of [
    [2752, 1152],
    [1600, 800],
    [1280, 720],
    [960, 620],
    [865, 655],
    [393, 852]
  ]) {
    await page.setViewportSize({ width, height });
    await expect(btn(page, 'Inspect')).toBeInViewport();
    await expect(current(page)).toBeInViewport();
    errors.push(
      ...(await page
        .locator('.header-row button:visible')
        .evaluateAll((nodes) =>
          nodes.filter((n) => n.scrollWidth > n.clientWidth + 1).map((n) => n.textContent || '')
        ))
    );
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true
    );
  }
  expect(errors).toEqual([]);
  await page.setViewportSize({ width: 1600, height: 840 });
  let queries = 0;
  await page.route('**/api/check-swarm', (r) => {
    queries++;
    return r.fulfill({ json: { scraped: Date.now(), result: 'count', seeds: 42 } });
  });
  await btn(page, 'Tests').click();
  await btn(page, 'Automatic tracker checks').click();
  await page.evaluate(() => {
    Object.defineProperty(document, 'hidden', { value: true, configurable: true });
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await page.waitForTimeout(900);
  expect(queries).toBe(0);
  await page.evaluate(() => {
    delete (document as { hidden?: boolean }).hidden;
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await expect.poll(() => queries).toBe(1);
});

test('Settings exposes distinct profiles, per-indexer search and download routes and test diagnostics', async ({
  page
}) => {
  const changes: unknown[] = [];
  const one = {
    id: 'one',
    name: 'Video',
    language: 'ru',
    automatic: true,
    direct: true,
    proxy: true,
    route: 'auto',
    download: 'same'
  };
  await page.route('**/api/status*', (r) =>
    r.fulfill({
      json: {
        catalog: 'cinemeta',
        engine: true,
        indexers: [
          one,
          { ...one, id: 'account', name: 'Account', automatic: false, route: 'direct' }
        ],
        network: {
          catalogue: 'proxy',
          subtitles: 'proxy',
          proxyOnline: true,
          engine: 'direct',
          proxyJackett: 'http://127.0.0.1:9118'
        },
        jackett: 'http://127.0.0.1:9117',
        cache: 4294967296
      }
    })
  );
  await page.route('**/api/route', (r) => {
    const p = r.request().postDataJSON();
    changes.push(p);
    return r.fulfill({ json: { ...one, ...p } });
  });
  await page.route('**/api/test-indexer', (r) =>
    r.fulfill({ json: { route: 'proxy', ms: 125, at: 1, issue: 'Verification required' } })
  );
  await page.goto('/?advanced');
  await btn(page, 'Settings').click();
  await btn(page, 'Network').click();
  await expect(page.getByRole('link', { name: 'Open proxy' })).toHaveAttribute(
    'href',
    'http://127.0.0.1:9118'
  );
  await expect(page.getByLabel('Fetch route for Account')).toBeDisabled();
  await page.getByLabel('Search route for Video').selectOption('proxy');
  await page.getByLabel('Fetch route for Video').selectOption('direct');
  await btn(page, 'Test Video').click();
  await expect(page.getByText(/Verification required/)).toBeVisible();
  expect(changes).toEqual([
    { id: 'one', route: 'proxy', download: 'same' },
    { id: 'one', route: 'proxy', download: 'direct' }
  ]);
  await page.keyboard.press('Escape');
  await expect(btn(page, 'Network')).toBeVisible();
  await btn(page, 'Network').click();
  await expect(page.getByLabel('Search route for Video')).toHaveValue('proxy');
  await expect(page.getByLabel('Fetch route for Video')).toHaveValue('direct');
  await page.getByLabel('Filter indexers').fill('failed');
  await expect(page.locator('.network .entry')).toHaveCount(1);
  await page.getByLabel('Search route for Video').selectOption('off');
  await expect(page.getByLabel('Fetch route for Video')).toBeDisabled();
  await expect(btn(page, 'Test Video')).toBeDisabled();
  await page.getByLabel('Filter indexers').fill('off');
  await expect(page.locator('.network .entry')).toHaveCount(1);
  await expect(btn(page, 'Test visible')).toBeDisabled();
  await page.getByLabel('Search route for Video').selectOption('auto');
  await page.getByLabel('Filter indexers').clear();
  await expect(btn(page, 'Test Video')).toBeEnabled();
});

test('stopping a long scan keeps releases and refresh starts a new request', async ({ page }) => {
  await page.addInitScript((fixture) => {
    const fetch = window.fetch;
    let first = true;
    window.fetch = (input, init) => {
      if (first && input === '/api/sources') {
        first = false;
        const stream = new ReadableStream({
          start(c) {
            c.enqueue(
              new TextEncoder().encode(
                JSON.stringify({ done: 1, total: 42, failed: 0, releases: [fixture] }) + '\n'
              )
            );
            init?.signal?.addEventListener('abort', () => {
              document.body.dataset.stopped = 'yes';
              c.close();
            });
          }
        });
        return Promise.resolve(new Response(stream));
      }
      return fetch(input, init);
    };
  }, base);
  await load(page);
  await btn(page, 'Stop search').click();
  await expect(page.locator('body')).toHaveAttribute('data-stopped', 'yes');
  await expect(page.getByText('Partial results')).toBeVisible();
  await expect(all(page)).toHaveCount(1);
  await expect(current(page)).toContainText('Signal RU');
  await btn(page, 'Refresh').click();
  await expect(all(page)).toHaveCount(rows.length);
  await expect(page.getByText('Partial results')).toHaveCount(0);
});

test('live mode keeps reported counts, protects account releases and displays the actual stream budget', async ({
  page
}) => {
  const calls: { ids: string[]; speed?: boolean }[] = [];
  let finish: () => void = () => {};
  const gate = new Promise<void>((resolve) => {
    finish = resolve;
  });
  await page.route('**/api/peers', async (r) => {
    const body = r.request().postDataJSON();
    calls.push(body);
    if (!body.speed) await gate;
    return r.fulfill({
      json: body.ids.map((id: string) => ({
        id,
        sample: {
          at: Date.now(),
          peers: id === 'ru' ? 4 : 12,
          seeds: id === 'ru' ? 3 : 10,
          metadata: true,
          ...(body.speed ? { rate: 14000000, bytes: 24000000, millis: 1714, senders: 2 } : {})
        }
      }))
    });
  });
  const fixtures = rows.slice(0, 3).map((r, i) => ({
    ...r,
    live: true,
    sampleable: i < 2,
    duration: 9807,
    seeds: i === 0 ? 642 : 3,
    size: (i === 0 ? 78.63 : 4) * 2 ** 30
  }));
  await load(page, fixtures);
  await expect.poll(() => calls.length).toBe(1);
  expect(calls[0].ids).toEqual(['ru', 'en']);
  await expect(current(page).locator('.count.preview')).toHaveText('642');
  await expect(page.getByText('Finding peers…')).toBeVisible();
  await expect(page.getByText('86 Mb/s target')).toBeVisible();
  await current(page).click(); // Keep the disc selected as live ranking changes.
  finish();
  await expect(page.locator('.sources aside')).toContainText('Reachable');
  await expect(page.locator('.sources aside')).not.toContainText('TOP MATCH');
  const disc = page.locator('button.release').filter({ hasText: 'Signal RU' });
  await expect(disc.locator('.count')).toHaveText('642');
  await btn(page, 'Stream').click();
  await expect(current(page)).toContainText('Signal EN');
  await disc.click();
  await expect(page.locator('.sources aside')).toContainText('Reachable');
  await btn(page, 'Tests').click();
  await btn(page, 'Speed').click();
  await expect(page.locator('.sources aside')).toContainText('112 Mb/s');
  await expect(page.locator('.sources aside')).toContainText('Keeping up');
  expect(calls.at(-1)).toEqual({ ids: ['ru'], speed: true });
  await page.locator('button.release').filter({ hasText: 'Signal Z' }).click();
  await expect(page.locator('.sources aside .fold').first()).not.toContainText(
    /Unmeasured|Played smoothly/
  );
  await expect(btn(page, 'Speed')).toHaveCount(0);
});

test('release pages supply missing Russian tracks and survive a streaming duplicate and a filter', async ({
  page
}) => {
  let pages = 0;
  await page.route('**/api/release-info', async (r) => {
    pages++;
    const { id } = r.request().postDataJSON();
    await new Promise((resolve) => setTimeout(resolve, 140));
    return r.fulfill({
      json: {
        from: 'RuTor',
        audio:
          id === 'ru'
            ? [
                { lang: 'ENG', kind: 'Original' },
                { lang: 'RUS', kind: 'Dub' }
              ]
            : [{ lang: 'ENG', kind: 'Original' }],
        subs:
          id === 'ru'
            ? [{ lang: 'EST' }, { lang: 'ENG' }, { lang: 'RUS', types: ['Forced'] }]
            : undefined,
        noSubs: id !== 'ru',
        duration: 9807,
        codec: 'HEVC'
      }
    });
  });
  const testRows = rows
    .slice(0, 2)
    .map((r) => ({ ...r, audio: undefined, subs: undefined, detail: 'rutor' }));
  // Hold a second indexer's copy until the detailed track response has
  // already been applied. Both entries share the same opaque handle.
  await page.addInitScript((releases) => {
    const fetch = window.fetch;
    window.fetch = async (...args) => {
      if (args[0] !== '/api/sources') return fetch(...args);
      return new Response(
        new ReadableStream({
          start(controller) {
            const batch = (done: number, rows: Release[]) =>
              controller.enqueue(
                new TextEncoder().encode(
                  JSON.stringify({ done, total: 2, failed: 0, releases: rows }) + '\n'
                )
              );
            batch(1, releases);
            window.addEventListener(
              'second-indexer',
              () => {
                batch(2, [{ ...releases[0], trackers: ['Video', 'Later'] }]);
                controller.close();
              },
              { once: true }
            );
          }
        })
      );
    };
  }, testRows);
  await load(page, testRows);
  await expect(current(page)).toContainText('RUS +2');
  await expect(page.locator('.sources aside')).toContainText('RUS Dub');
  await expect(page.locator('.sources aside')).toContainText('RUS Forced');
  await page.evaluate(() => window.dispatchEvent(new Event('second-indexer')));
  await expect(page.locator('.sources aside')).toContainText('Later');
  await expect(page.locator('.sources aside')).toContainText('RUS Dub');
  await btn(page, 'Audio filter').click();
  await btn(page, 'Audio type Dub').click();
  await btn(page, 'Audio language RUS').click();
  await expect(all(page)).toHaveCount(1);
  await page.keyboard.press('Escape');
  await btn(page, 'Reset').click();
  await expect.poll(() => pages).toBe(2);
  await expect(all(page).nth(1)).toContainText('None');
  await btn(page, 'Subtitles filter').click();
  await btn(page, 'Subtitle language None').click();
  await expect(all(page)).toHaveCount(1);
  await expect(current(page)).toContainText('Signal EN');
  await btn(page, 'Subtitle language None').click();
  await btn(page, 'Subtitle language Unknown').click();
  await expect(all(page)).toHaveCount(0);
});

test('a ticket-only source waits for an explicit peer check and never starts a speed test', async ({
  page
}) => {
  const calls: unknown[] = [];
  await page.route('**/api/peers', (r) => {
    calls.push(r.request().postDataJSON());
    return r.fulfill({
      json: [{ id: 'ru', sample: { at: Date.now(), peers: 3, seeds: 1, metadata: true } }]
    });
  });
  await load(page, [{ ...base, live: true, sampleable: false, checkable: true }]);
  await page.waitForTimeout(600);
  expect(calls).toEqual([]);
  await btn(page, 'Tests').click();
  await expect(btn(page, 'Speed')).toHaveCount(0);
  await btn(page, 'Peers').click();
  await expect(page.locator('.sources aside')).toContainText('1 full seed');
  await expect(current(page).locator('.count')).toHaveText('92');
  await expect(btn(page, 'Speed')).toBeVisible();
  expect(calls).toEqual([{ ids: ['ru'], resolve: true }]);
});

test('turning off live mode cancels an active scan and persists across refreshes', async ({
  page
}) => {
  let probes = 0;
  await page.route('**/api/peers', async (r) => {
    probes++;
    await new Promise((resolve) => setTimeout(resolve, 700));
    return r.fulfill({ json: [{ id: 'ru', sample: { at: Date.now(), seeds: 9, peers: 10 } }] });
  });
  await load(page, [{ ...base, live: true, sampleable: true }]);
  await expect.poll(() => probes).toBe(1);
  await btn(page, 'Live peer discovery').click();
  await expect(btn(page, 'Live peer discovery')).toHaveAttribute('aria-pressed', 'false');
  await page.waitForTimeout(800);
  await expect(current(page).locator('.count.preview')).toHaveText('92');
  await btn(page, 'Refresh').click();
  await page.waitForTimeout(400);
  expect(probes).toBe(1);
  await btn(page, 'Live peer discovery').click();
  await expect(page.locator('.sources aside')).toContainText('9 full seeds');
  await expect(current(page).locator('.count')).toHaveText('92');
});

test('a topic can move a previously unknown Russian dub ahead of a higher resolution', async ({
  page
}) => {
  await page.route('**/api/preferences*', async (r) => {
    const data = await (await r.fetch()).json();
    return r.fulfill({ json: { ...data, audio: 'ru', sub: 'ru' } });
  });
  await page.route('**/api/release-info', (r) =>
    r.fulfill({
      json: {
        from: 'RuTor',
        audio: [{ lang: 'RUS', kind: 'Dub' }],
        subs: [{ lang: 'RUS' }]
      }
    })
  );
  await load(page, [
    {
      ...rows[1],
      quality: '2160p',
      score: 420,
      audio: [{ lang: 'ENG', kind: 'Original' }],
      subs: undefined
    },
    { ...rows[0], quality: '1080p', score: 210, audio: undefined, subs: undefined, detail: 'rutor' }
  ]);
  await expect(current(page)).toContainText('Signal RU');
  await expect(page.locator('.sources aside')).toContainText('RUS Dub');
  await expect(page.locator('.sources aside')).toContainText('RUS Listed');
});

test('large sparse torrents flatline and reachability changes only the signal, never the number layout', async ({
  page
}) => {
  const fixture = (id: string, size: number, seeds: number, score: number): Release => ({
    ...base,
    id,
    name: 'Test ' + id,
    live: true,
    size: size * 2 ** 30,
    duration: 7200,
    score,
    evidence: { live: { at: Date.now(), seeds, peers: seeds } }
  });
  await load(page, [
    fixture('heavy', 70, 3, 2000),
    fixture('thin', 37, 3, 1150),
    fixture('small', 2, 3, 500),
    fixture('healthy', 37, 20, 10)
  ]);
  const bar = async (id: string) =>
    page
      .locator('button.release')
      .filter({ hasText: 'Test ' + id })
      .locator('canvas')
      .evaluate((node) => {
        const c = node as HTMLCanvasElement;
        if (c.width < 10) return -1;
        const px = c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data;
        let lo = c.height,
          hi = -1;
        for (let i = 3; i < px.length; i += 4)
          if (px[i] > 32) {
            const y = Math.floor(i / 4 / c.width);
            lo = Math.min(lo, y);
            hi = Math.max(hi, y);
          }
        return hi - lo + 1;
      });
  await expect.poll(() => bar('healthy')).toBeGreaterThan(9);
  expect(await bar('heavy')).toBeLessThanOrEqual(2);
  expect(await bar('thin')).toBeLessThan(5);
  expect(await bar('small')).toBeGreaterThan(await bar('heavy'));
});

test('a speed request during discovery waits for the selected file and stays on its row', async ({
  page
}) => {
  const calls: unknown[] = [];
  let finish: () => void = () => {};
  const gate = new Promise<void>((resolve) => {
    finish = resolve;
  });
  await page.route('**/api/peers', async (r) => {
    const action = r.request().postDataJSON();
    calls.push(action);
    if (!action.speed) await gate;
    return r.fulfill({
      json: [
        {
          id: 'ru',
          sample: {
            at: Date.now(),
            peers: 3,
            seeds: 2,
            metadata: true,
            ...(action.speed ? { rate: 4000000, millis: 1000, bytes: 4000000 } : {})
          }
        }
      ]
    });
  });
  await load(page, [
    { ...base, live: true, sampleable: true },
    { ...rows[1], live: true, sampleable: false, checkable: false }
  ]);
  await expect.poll(() => calls.length).toBe(1);
  await btn(page, 'Tests').click();
  await btn(page, 'Speed').click();
  await expect(page.getByText('Measuring…')).toBeVisible();
  expect(calls).toEqual([{ ids: ['ru'] }]);
  finish();
  await expect(page.locator('.sources aside')).toContainText('32 Mb/s');
  expect(calls).toEqual([{ ids: ['ru'] }, { ids: ['ru'], speed: true }]);
  await all(page).nth(1).click();
  await expect(page.locator('.sources aside')).not.toContainText('32 Mb/s');
});

test('Swarm sort and selection survive local discovery', async ({ page }) => {
  let complete!: () => void;
  const wait = new Promise<void>((resolve) => {
    complete = resolve;
  });
  await page.route('**/api/peers', async (r) => {
    await wait;
    return r.fulfill({
      json: [
        { id: 'ru', sample: { at: Date.now(), peers: 3, seeds: 2, peakSeeds: 1 } },
        { id: 'en', sample: { at: Date.now(), peers: 10, seeds: 9, peakSeeds: 5 } },
        { id: 'zero', sample: { at: Date.now(), peers: 2, seeds: 0, peakSeeds: 0 } }
      ]
    });
  });
  const fixtures = rows.map((r, i) => ({
    ...r,
    live: true,
    sampleable: i < 3,
    seeds: null,
    reports:
      i === 0
        ? [
            { tracker: 'A', seeds: 11 },
            { tracker: 'B', seeds: 42 }
          ]
        : [{ tracker: 'C', seeds: r.seeds }]
  }));
  await load(page, fixtures);
  await btn(page, 'Swarm').click();
  const counts = all(page).locator('.count');
  await expect(counts).toHaveText(['42', '10', '0', '—']);
  await expect(page.locator('.count.preview')).toHaveCount(4);
  await expect(page.locator('.sources [title]')).toHaveCount(0);
  const lit = () =>
    all(page)
      .first()
      .locator('canvas')
      .evaluate((c: HTMLCanvasElement) => {
        const ctx = c.getContext('2d')!;
        if (c.width < 5) return -1;
        return ctx.getImageData(0, 0, c.width, c.height).data.some((x) => x > 0) ? 1 : 0;
      });
  await expect.poll(lit).toBe(0);
  await all(page).nth(1).click();
  await expect(current(page)).toContainText('Signal EN');
  complete();
  await expect(page.locator('.sources aside')).toContainText('9 full seeds');
  await expect(counts).toHaveText(['42', '10', '0', '—']);
  await expect(current(page)).toContainText('Signal EN');
  await expect(page.locator('.count.preview')).toHaveCount(4);
  await expect.poll(lit).toBe(1);
  await btn(page, 'Swarm').click();
  await expect(counts).toHaveText(['0', '10', '42', '—']);
});

test('manual tracker checks preserve pinned positions until an explicit sort', async ({ page }) => {
  await page.route('**/api/check-swarm', (r) =>
    r.fulfill({ json: { scraped: Date.now(), seeds: 1, result: 'count' } })
  );
  await load(
    page,
    rows.map((r) => ({ ...r, quality: '720p' }))
  );
  await btn(page, 'Sort by Resolution').click();
  await btn(page, 'Sort by Swarm').click({ modifiers: ['Shift'] });
  await btn(page, 'Tests').click();
  await btn(page, 'Tracker').click();
  await expect(all(page).locator('.count')).toHaveText(['1', '10', '0', '—']);
  await expect(current(page)).toContainText('Signal RU');
});

test('header reads require a separate click, keep stream evidence and survive a stale poll', async ({
  page
}) => {
  const calls: unknown[] = [];
  const aside = page.locator('.sources aside');
  await page.route('**/api/peers', (r) => {
    const body = r.request().postDataJSON();
    calls.push(body);
    const sample = {
      at: Date.now(),
      peers: 12,
      seeds: 6,
      peakSeeds: 3,
      windowMs: 9000,
      candidates: 180,
      trackerSeeds: 142
    };
    const fileHints = body.header
      ? {
          from: 'File header',
          headerBytes: 1048576,
          measuredQuality: '1080p',
          dimensions: '1920×1080',
          audio: [{ lang: 'RUS' }, { lang: 'JPN', kind: 'Original' }],
          subs: [
            { lang: 'RUS', format: 'ASS', types: ['Forced'] },
            { lang: 'JPN', format: 'PGS', types: ['Embedded'] }
          ]
        }
      : { from: 'Torrent files', subs: [{ lang: 'ITA', format: 'SRT', types: ['External'] }] };
    return r.fulfill({ json: [{ id: 'ru', sample, fileHints }] });
  });
  await load(page, [{ ...base, live: true, sampleable: true }]);
  await page.route('**/api/availability', (r) =>
    r.fulfill({
      json: [
        {
          id: 'ru',
          evidence: {
            live: { at: 1, peers: 2, seeds: 1 },
            fileHints: { from: 'Torrent files', audio: [{ lang: 'DEU' }] }
          }
        }
      ]
    })
  );
  await expect(aside).toContainText('3 full seeds at once');
  await expect(aside).toContainText('180 candidates');
  await expect(aside).toContainText('142 on tracker');
  expect(calls).toEqual([{ ids: ['ru'] }]);
  await expect(aside).not.toContainText(/MiB|Direct IP/);
  await btn(page, 'Tests').click();
  await btn(page, 'Header').click();
  await expect(aside).toContainText('File header');
  await expect(aside).toContainText('1920×1080');
  await expect(aside).toContainText('Dub · Studio');
  await expect(aside).toContainText('ASS · Forced');
  await expect(aside).toContainText('SRT · External');
  await expect(aside).not.toContainText('DEU');
  await expect(btn(page, 'Header')).toHaveCount(0);
  await expect(current(page).locator('.count')).toHaveText('142');
  await expect(current(page)).toContainText('1080p');
  await page.waitForTimeout(600);
  await expect(aside).toContainText('File header');
  await expect(aside).toContainText('JPN');
  expect(calls).toEqual([{ ids: ['ru'] }, { ids: ['ru'], header: true }]);
});

test('manual 20s check works with automatic discovery off and a timeout is not zero', async ({
  page
}) => {
  const calls: unknown[] = [];
  await page.addInitScript(() => localStorage.setItem('takt.livePeers', 'off'));
  await page.route('**/api/peers', (r) => {
    calls.push(r.request().postDataJSON());
    const live =
      calls.length === 1
        ? { peers: 17, seeds: 16, peakSeeds: 7 }
        : { peers: 0, seeds: 0, peakSeeds: 0 };
    return r.fulfill({
      json: [{ id: 'ru', sample: { at: Date.now(), windowMs: 20000, ...live } }]
    });
  });
  await load(page, [{ ...base, live: true, sampleable: true, seeds: 215 }]);
  await expect(current(page).locator('.count.preview')).toHaveText('215');
  await btn(page, 'Tests').click();
  await btn(page, 'Peers').click();
  await expect(current(page).locator('.count')).toHaveText('215');
  await expect(page.locator('.sources aside')).toContainText('7 full seeds at once');
  await btn(page, 'Peers').click();
  await expect(current(page).locator('.count.preview')).toHaveText('215');
  await expect(page.locator('.sources aside')).toContainText('Probe inconclusive');
  await expect(page.locator('.sources aside')).toContainText('no peer reply');
  await expect(page.locator('.sources aside')).not.toContainText('0 full seeds');
  await expect(page.locator('.sources aside')).toContainText('215 reported');
  await expect.poll(() => traceHeight(page)).toBe(0);
  expect(calls).toEqual([
    { ids: ['ru'], deep: true },
    { ids: ['ru'], deep: true }
  ]);
});

async function traceHeight(page: Page) {
  return current(page)
    .locator('canvas')
    .evaluate((node) => {
      const c = node as HTMLCanvasElement;
      if (c.width < 5) return -1;
      const data = c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data;
      let first = c.height,
        last = -1;
      for (let i = 3; i < data.length; i += 4) {
        if (data[i] < 32) continue;
        const y = Math.floor(i / 4 / c.width);
        first = Math.min(first, y);
        last = Math.max(last, y);
      }
      return Math.max(0, last - first + 1);
    });
}

const fifth: Release = {
  ...base,
  id: 'film',
  name: 'Пятый элемент / The Fifth Element (1997)',
  trackers: ['RuTracker.org'],
  reports: [{ tracker: 'RuTracker.org', seeds: 80, peers: 83 }],
  seeds: null,
  size: 59.46 * 2 ** 30,
  duration: 7550,
  live: true,
  sampleable: false,
  checkable: false
};

test('a public miss cannot mask TorrServer connections or count seven peers as seven full seeds', async ({
  page
}) => {
  const requests: string[] = [];
  await page.route('**/api/peers', (r) => {
    requests.push(r.request().postData()!);
    return r.fulfill({ json: [] });
  });
  await load(page, [
    {
      ...fifth,
      evidence: {
        live: { at: Date.now(), peers: 0, seeds: 0, windowMs: 9000, candidates: 9 },
        seen: Date.now(),
        peers: 7
      }
    }
  ]);
  const panel = page.locator('.sources aside');
  await expect(panel).toContainText('Connected locally');
  await expect(panel).toContainText('7 peers in TorrServer');
  await expect(panel).toContainText('80 reported');
  await expect(panel).toContainText('85 Mb/s target');
  await expect(panel).not.toContainText(
    /No peers reached|No public magnet|0 full seeds|High stall risk/
  );
  await expect(current(page).locator('.count.preview')).toHaveText('80');
  await expect.poll(() => traceHeight(page)).toBeGreaterThan(3);
  await expect(btn(page, 'Speed')).toHaveCount(0);
  await btn(page, 'Swarm filter').click();
  await btn(page, 'Availability Peers seen').click();
  await expect(all(page)).toHaveCount(1);
  expect(requests).toEqual([]);
});

test('real playback drives the heartbeat and preserves the selected release as local seed counts arrive', async ({
  page
}) => {
  let release!: () => void;
  const pending = new Promise<void>((done) => {
    release = done;
  });
  const other: Release = {
    ...base,
    id: 'other',
    name: 'Other cut',
    live: true,
    seeds: 48,
    checkable: false
  };
  await load(page, [fifth, other]);
  await page.route('**/api/availability', async (r) => {
    await pending;
    return r.fulfill({
      json: [
        {
          id: 'film',
          evidence: {
            seen: Date.now(),
            peers: 7,
            engineSeeds: 4,
            playback: {
              at: Date.now(),
              playedMs: 44000,
              waitMs: 0,
              startup: { bytes: 120 * 2 ** 20, millis: 10000 },
              duration: 7584,
              videoSize: fifth.size
            }
          }
        }
      ]
    });
  });
  await btn(page, 'Swarm').click();
  await expect(all(page).locator('.count')).toHaveText(['80', '48']);
  await current(page).click();
  await expect.poll(() => traceHeight(page)).toBe(0);
  release();
  await expect(all(page).locator('.count')).toHaveText(['80', '48']);
  await expect(current(page)).toContainText('The Fifth Element');
  await expect(current(page).locator('.count.preview')).toHaveCount(1);
  const panel = page.locator('.sources aside');
  await expect(panel).toContainText('Played smoothly');
  await expect(panel).toContainText('44 s played · 0 stalls');
  await expect(panel).toContainText('101 Mb/s · 120 MiB · 10.0 s');
  await expect(panel).toContainText('67 Mb/s');
  await expect(panel).toContainText('7 peers in TorrServer · 4 full seeds');
  await expect(panel).toContainText('80 reported');
  await expect(panel).not.toContainText(/No public magnet|High stall risk|Unmeasured/);
  await expect.poll(() => traceHeight(page)).toBeGreaterThan(10);
  await btn(page, 'Stream').click();
  await expect(all(page).first()).toContainText('The Fifth Element');
});

test('returning from playback keeps the selected release in view and expires independent observations', async ({
  page
}) => {
  const at = Date.now();
  await page.clock.install({ time: new Date(at) });
  const siblings = Array.from({ length: 35 }, (_, i) => ({
    ...base,
    id: 'release-' + i,
    name: 'Other cut ' + i,
    live: true,
    checkable: false,
    seeds: 60 - i
  }));
  await load(page, [fifth, ...siblings]);
  // The embedded server may already have completed a real session in this run.
  // Keep the simulated player transitions newer than its initial SSE snapshot.
  const snapshot = await (await page.request.get('/api/session')).json();
  const session = {
    id: 'sample',
    revision: snapshot.revision + 1,
    title: { id: 'fifth', kind: 'movie', name: 'The Fifth Element' },
    state: 'playing',
    active: true,
    message: 'Playing',
    position: 31,
    duration: 7584,
    finished: false
  };
  await page.route('**/api/open', (r) => r.fulfill({ json: session }));
  let stopped = false;
  await page.route('**/api/action', (r) => {
    stopped = true;
    return r.fulfill({
      json: { ...session, revision: session.revision + 1, state: 'ended', active: false }
    });
  });
  await page.route('**/api/availability', (r) =>
    r.fulfill({
      json: stopped
        ? [
            {
              id: 'film',
              evidence: {
                seen: at,
                peers: 7,
                engineSeeds: 4,
                playback: { at, videoSize: fifth.size, duration: 7584, playedMs: 31000, waitMs: 0 }
              }
            }
          ]
        : []
    })
  );
  await btn(page, 'Swarm').click();
  await expect(current(page)).toContainText('The Fifth Element');
  await btn(page, 'Play').click();
  await btn(page, 'Stop').click();
  await expect(current(page).locator('.count')).toHaveText('80');
  await expect(all(page).first()).toContainText('The Fifth Element');
  await expect(current(page)).toBeInViewport();
  await expect.poll(() => traceHeight(page)).toBeGreaterThan(10);
  await page.clock.fastForward(122000);
  await expect(current(page).locator('.count.preview')).toHaveText('80');
  await expect(all(page).first()).toContainText('The Fifth Element');
  await expect(current(page)).toBeInViewport();
  await expect(page.locator('.sources aside')).toContainText('Played smoothly');
  await expect(page.locator('.sources aside')).not.toContainText('7 peers in TorrServer');
  await expect.poll(() => traceHeight(page)).toBeGreaterThan(10);
  await page.clock.fastForward(14 * 60000);
  await expect(page.locator('.sources aside .fold').first()).not.toContainText(
    /Unmeasured|Played smoothly/
  );
  await expect.poll(() => traceHeight(page)).toBe(0);
});

test('smooth playback outweighs stale public counts, cache stalls stay distinct and old playback expires', async ({
  page
}) => {
  const at = Date.now();
  const playback = { at, videoSize: fifth.size, duration: 7584, playedMs: 31000, waitMs: 0 };
  await load(page, [
    { ...fifth, evidence: { playback, live: { at, peers: 0, seeds: 0 } } },
    {
      ...fifth,
      id: 'stalled',
      name: 'With stalls',
      evidence: { playback: { ...playback, waitMs: 6100 } }
    },
    {
      ...fifth,
      id: 'stale',
      name: 'Old observation',
      evidence: { playback: { ...playback, at: at - 16 * 60000 } }
    }
  ]);
  await page.route('**/api/availability', (r) =>
    r.fulfill({
      json: [
        {
          id: 'film',
          evidence: {
            live: { at: Date.now(), peers: 0, seeds: 0 },
            playback: { ...playback, at: at - 1000, waitMs: 4000 }
          }
        }
      ]
    })
  );
  await btn(page, 'Stream').click();
  await expect(current(page)).toContainText('The Fifth Element');
  await expect(current(page).locator('.count.preview')).toHaveText('80');
  await expect.poll(() => traceHeight(page)).toBeGreaterThan(10);
  await page.waitForTimeout(650);
  await expect(page.locator('.sources aside')).toContainText('Played smoothly');
  await all(page).filter({ hasText: 'With stalls' }).click();
  await expect(page.locator('.sources aside')).toContainText('Playback stalled');
  await expect(page.locator('.sources aside')).toContainText('6.1 s rebuffering');
  await expect.poll(() => traceHeight(page)).toBeLessThan(7);
  await all(page).filter({ hasText: 'Old observation' }).click();
  await expect(page.locator('.sources aside .fold').first()).not.toContainText(
    /Unmeasured|Played smoothly/
  );
  await expect.poll(() => traceHeight(page)).toBe(0);
});

test('new indexer reports update pinned rows and retain local observations', async ({ page }) => {
  await page.addInitScript(
    (rows: Release[]) => {
      const fetch = window.fetch;
      window.fetch = async (...args) => {
        if (args[0] !== '/api/sources') return fetch(...args);
        return new Response(
          new ReadableStream({
            start(c) {
              const emit = (done: number, releases: Release[]) =>
                c.enqueue(
                  new TextEncoder().encode(JSON.stringify({ done, total: 2, releases }) + '\n')
                );
              emit(1, rows.slice(0, 2));
              window.addEventListener(
                'late',
                () => {
                  emit(2, [
                    { ...rows[0], seeds: 980 },
                    { ...rows[2], seeds: 20, sampleable: false }
                  ]);
                  c.close();
                },
                { once: true }
              );
            }
          })
        );
      };
    },
    rows.map((r, i) => ({ ...r, live: true, sampleable: i === 0 }))
  );
  await page.route('**/api/peers', (r) =>
    r.fulfill({ json: [{ id: 'ru', sample: { at: Date.now(), peers: 5, seeds: 3 } }] })
  );
  await load(page);
  await btn(page, 'Swarm').click();
  await expect(all(page).locator('.count')).toHaveText(['92', '10']);
  await expect(page.locator('.sources aside')).toContainText('3 full seeds');
  await current(page).click();
  await page.evaluate(() => window.dispatchEvent(new Event('late')));
  await expect(all(page).locator('.count')).toHaveText(['980', '10', '20']);
  await expect(page.locator('.sources aside')).toContainText('3 full seeds');
  await expect(current(page)).toContainText('Signal RU');
});

test('tests share one tray and detail sections stay folded while comparing releases', async ({
  page
}) => {
  await page.addInitScript(() => localStorage.setItem('takt.livePeers', 'off'));
  await load(
    page,
    rows.slice(0, 2).map((r) => ({ ...r, live: true, sampleable: true }))
  );
  const panel = page.locator('.sources aside');
  const stream = panel.getByRole('button', { name: /^Stream/i });
  const tracks = panel.getByRole('button', { name: /^Tracks/i });
  const swarm = panel.getByRole('button', { name: /^Swarm/i });
  await expect(panel).not.toContainText(/Direct IP|overhead|24 MiB|16 MiB|TOP MATCH/);
  await expect(panel.locator('[title]')).toHaveCount(0);
  await expect(stream).toHaveAttribute('aria-expanded', 'false');
  await expect(swarm).toHaveAttribute('aria-expanded', 'false');
  await expect(tracks).toHaveAttribute('aria-expanded', 'true');
  await expect(panel.locator('.reports')).toBeHidden();
  await expect(panel.getByText('Audio', { exact: true })).toBeVisible();
  await tracks.click();
  await swarm.click();
  await expect(panel.locator('.reports')).toBeVisible();
  await expect(panel.getByText('Audio', { exact: true })).toBeHidden();
  await expect(panel.getByRole('group')).toHaveCount(0);
  await btn(page, 'Tests').click();
  await expect(panel.getByRole('group').getByRole('button')).toHaveText([
    'Peers',
    'Speed',
    'Header'
  ]);
  await page.keyboard.press('ArrowDown');
  await expect(current(page)).toContainText('Signal EN');
  await expect(swarm).toHaveAttribute('aria-expanded', 'true');
  await expect(tracks).toHaveAttribute('aria-expanded', 'false');
  await btn(page, 'Tests').click();
  await expect(panel.getByRole('group')).toHaveCount(0);
});
