import { test, expect, type Page } from '@playwright/test';
import nativeStocks from '../projector/stocks.json' with { type: 'json' };

test.use({ viewport: { width: 1440, height: 900 } });
const screen = (p: Page) => p.locator('#screen');
const first = {
  id: 'tt0000001',
  name: 'Signal',
  kind: 'movie',
  year: '2034',
  tagline: 'Frequency'
};
function watchErrors(page: Page) {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  return errors;
}
async function start(page: Page) {
  await page.goto('/');
  await page.locator('.choice, #screen[data-ready=true]').first().waitFor();
  const prompt = page.getByRole('button', { name: 'Ballistic', exact: true });
  if (await prompt.isVisible()) await prompt.click();
  await expect(screen(page)).toHaveAttribute('data-ready', 'true');
  await expect(screen(page)).toHaveAttribute('data-session', 'idle');
}
function nav(page: Page, name: string) {
  return page.getByRole('navigation').getByRole('button', { name, exact: true });
}
async function history(page: Page) {
  await page.route('**/api/history*', (route) =>
    route.fulfill({
      json: Array.from({ length: 16 }, (_, i) => ({
        key: 'key-' + i,
        title: {
          ...first,
          id: 'tt' + String(i + 1).padStart(7, '0'),
          name: i ? 'Film ' + i : first.name
        },
        file: { id: 1, path: 'file.mkv', length: 245000000 },
        audio: { lang: 'eng' },
        position: 65,
        duration: 3200,
        updated: Date.now() - i * 60000,
        finished: false
      }))
    })
  );
}
test('upgraded profiles choose once, keep preferences and switch detail during use', async ({
  page,
  baseURL
}) => {
  const errors = watchErrors(page);
  const read = async () => (await page.request.get('/api/preferences')).json();
  const initial = await read();
  const seed = async (prefs: object) => {
    const saved = await page.request.post('/api/preferences', {
      headers: { Origin: baseURL! },
      data: { id: '', prefs }
    });
    expect(saved.ok()).toBe(true);
  };
  try {
    await seed({
      ...initial,
      uiMode: '',
      uiScale: 80,
      curvature: 70,
      phosphor: 'amber',
      audio: 'eng'
    });
    await page.goto('/');
    await expect(page.getByRole('main', { name: 'Choose interface' })).toBeVisible();
    await page.keyboard.press('ArrowRight');
    await expect(page.getByRole('button', { name: 'Minimal' })).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(screen(page)).toHaveAttribute('data-ui-mode', 'minimal');
    expect(await read()).toMatchObject({
      uiMode: 'minimal',
      uiScale: 80,
      curvature: 70,
      phosphor: 'amber',
      audio: 'eng'
    });
    await page.reload();
    await expect(screen(page)).toHaveAttribute('data-ui-mode', 'minimal');
    await page.getByRole('button', { name: 'Settings', exact: true }).click();
    await page.keyboard.press('ArrowUp');
    await expect(page.locator('#project')).toHaveAccessibleName('UI MODE MINIMAL');
    await page.keyboard.press('Enter');
    await expect(screen(page)).toHaveAttribute('data-ui-mode', 'ballistic');
    await expect.poll(read).toMatchObject({ uiMode: 'ballistic' });
    await page.reload();
    await expect(screen(page)).toHaveAttribute('data-ui-mode', 'ballistic');
    expect(errors).toEqual([]);
  } finally {
    await seed(initial);
  }
});

test('choosing Classic on first launch still runs network setup exactly once', async ({
  page,
  baseURL
}) => {
  const initial = await (await page.request.get('/api/preferences')).json();
  const seed = (prefs: object) =>
    page.request.post('/api/preferences', {
      headers: { Origin: baseURL! },
      data: { id: '', prefs }
    });
  let setup = true;
  await page.route('**/api/portable*', (route) => {
    if (route.request().method() === 'POST') setup = false;
    return route.fulfill({ json: { portable: true, setup } });
  });
  try {
    await seed({ ...initial, uiMode: '' });
    await page.goto('/');
    await page.getByRole('button', { name: 'Classic', exact: true }).click();
    await page.getByRole('button', { name: 'DIRECT ONLY' }).click();
    await expect(page.locator('.console')).toBeVisible();
    await page.reload();
    await expect(page.locator('.console')).toBeVisible();
    await page.getByRole('button', { name: 'Projector', exact: true }).click();
    await expect(screen(page)).toHaveAttribute('data-ui-mode', 'ballistic');
  } finally {
    await seed(initial);
  }
});

test('real settings save, reload, service route and amber return contact', async ({ page }) => {
  const errors = watchErrors(page);
  await start(page);
  const initial = await (await page.request.get('/api/preferences')).json();
  try {
    await page.getByRole('button', { name: 'Settings', exact: true }).click();
    await expect(screen(page)).toHaveAttribute('data-panel', 'PLAYBACK');
    const changed = page.waitForResponse(
      (r) => r.url().endsWith('/api/preferences') && r.request().method() === 'POST'
    );
    await page.mouse.click(815, 394);
    expect((await changed).ok()).toBe(true);
    await page.reload();
    await page.getByRole('button', { name: 'Settings', exact: true }).click();
    await expect(page.locator('#project')).toHaveAccessibleName('PHOSPHOR VELVET');
    await nav(page, 'SOURCES').click();
    await expect(screen(page)).toHaveAttribute('data-panel', 'SOURCES');
    await nav(page, 'SERVICES').click();
    await page.mouse.click(1160, 556);
    await expect(screen(page)).toHaveAttribute('data-panel', 'NETWORK');
    await page.getByRole('button', { name: 'Return', exact: true }).click();
    await expect(screen(page)).toHaveAttribute('data-layer', 'GATE');
    expect(errors).toEqual([]);
  } finally {
    await page.evaluate(
      async (prefs) =>
        fetch('/api/preferences', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ id: '', prefs })
        }).then((r) => r.ok),
      initial
    );
  }
});
test('history beyond nine frames, resume and cancel a failed session on the actual backend', async ({
  page
}) => {
  const errors = watchErrors(page);
  await history(page);
  await start(page);
  await nav(page, 'HISTORY').click();
  for (let i = 0; i < 12; i++) await page.keyboard.press('ArrowRight');
  await expect(page.locator('#resume')).toHaveAccessibleName('Resume FILM 12');
  const opening = page.waitForRequest('**/api/open');
  await page.locator('#resume').click();
  expect((await opening).postDataJSON().history).toBe('key-12');
  await expect(page.locator('#message')).toContainText('Saved source not found');
  await page.keyboard.press('/');
  await page.locator('#query').fill('magnet:?xt=urn:btih:' + '1'.repeat(40));
  await page.locator('#results button').click();
  await expect(screen(page)).toHaveAttribute('data-session', 'failed');
  await page.getByRole('button', { name: 'Cancel' }).click();
  await expect(screen(page)).toHaveAttribute('data-session', 'idle');
  expect(errors).toEqual([]);
});
test('Popular changes reels, marks a frame, selects an actual episode and hands it to Sources', async ({
  page
}) => {
  const errors = watchErrors(page);
  await page.route('**/api/catalog*', (route) => {
    const params = new URL(route.request().url()).searchParams;
    const kind = params.get('kind') || 'movie';
    return route.fulfill({
      json: Array.from({ length: 14 }, (_, n) => ({
        ...first,
        id: kind + n,
        kind: kind === 'movie' ? 'movie' : 'series',
        name: kind + ' ' + n
      }))
    });
  });
  await page.route('**/api/detail*', (route) => {
    const id = new URL(route.request().url()).searchParams.get('id');
    return route.fulfill({
      json: {
        title: { id, kind: 'series', name: 'series 0' },
        seasons: [1],
        episodes: [
          { number: 1, season: 1, name: 'A' },
          { number: 3, season: 1, name: 'B' }
        ]
      }
    });
  });
  await page.route('**/api/sources', (route) =>
    route.fulfill({ body: '{"releases":[],"done":1,"total":1}\n' })
  );
  await start(page);
  await nav(page, 'POPULAR').click();
  await expect(page).toHaveTitle(/MOVIE 0$/);
  await page.mouse.click(720, 762);
  await expect
    .poll(() =>
      page.evaluate(() => JSON.parse(sessionStorage.getItem('takt.picks') || '[]').length)
    )
    .toBe(1);
  const details = page.waitForResponse('**/api/detail*id=series0*');
  await page.mouse.click(720, 826);
  await expect(screen(page)).toHaveAttribute('data-reel', 'SERIES');
  await details;
  await expect(screen(page)).toHaveAttribute('data-episode', 'S01E01');
  await page.keyboard.press('PageDown');
  const request = page.waitForRequest('**/api/sources');
  await page.locator('#project').click();
  expect((await request).postDataJSON().title).toMatchObject({
    episode: 3,
    season: 1,
    episodeName: 'B'
  });
  await page.locator('nav button').first().click();
  await page.mouse.click(720, 826);
  await expect(screen(page)).toHaveAttribute('data-reel', 'ANIME');
  expect(errors).toEqual([]);
});
test('seed order, ceiling, multi-check drag, empty filters and playable tracks', async ({
  page
}) => {
  const errors = watchErrors(page);
  const rows = Array.from({ length: 330 }, (_, i) => ({
    id: String(i),
    name: 'Signal ' + i,
    quality: '1080p',
    encode: 'HEVC',
    size: 2e9,
    live: true,
    sampleable: true,
    seeds: i,
    languages: ['eng'],
    trackers: ['local']
  }));
  const checked: string[] = [];
  let releaseChecks!: () => void;
  const barrier = new Promise<void>((resolve) => (releaseChecks = resolve));
  await history(page);
  await page.route('**/api/sources', (route) =>
    route.fulfill({ body: JSON.stringify({ done: 1, total: 1, releases: rows }) + '\n' })
  );
  await page.route('**/api/peers', async (route) => {
    const req = route.request().postDataJSON();
    if (req.speed) {
      checked.push(req.ids[0]);
      await barrier;
    }
    return route.fulfill({
      json: req.ids.map((id: string) => ({
        id,
        sample: {
          at: Date.now(),
          trackerSeeds: +id + 1,
          seeds: 1,
          peers: 1,
          ...(req.speed ? { rate: 3e6, millis: 1000 } : {})
        }
      }))
    });
  });
  const session = {
    id: 'a',
    state: 'awaiting selection',
    revision: 30,
    title: first,
    selected: 1,
    files: [{ id: 1, path: 'Signal.mkv', length: 2e9 }],
    probe: {
      fileId: 1,
      tracks: [
        { id: 1, kind: 'audio', lang: 'eng', codec: 'aac', channels: 2 },
        { id: 2, kind: 'sub', lang: 'rus', codec: 'ass' }
      ]
    }
  };
  let rev = 30;
  await page.route('**/api/open', (route) =>
    route.fulfill({ json: { ...session, revision: ++rev } })
  );
  await page.route('**/api/action', (route) =>
    route.fulfill({
      json:
        route.request().postDataJSON().op === 'cancel'
          ? { revision: ++rev, state: 'idle' }
          : { ...session, revision: ++rev, state: 'playing', active: true }
    })
  );
  await start(page);
  await page.locator('#project').click();
  await expect(screen(page)).toHaveAttribute('data-sources', '330');
  await page.keyboard.press('ArrowUp');
  await expect(page.locator('#project')).toHaveAccessibleName('Select tracks for Signal 329');
  await page.mouse.move(742, 325);
  await page.mouse.down();
  await page.mouse.move(742, 507, { steps: 10 });
  await page.mouse.up();
  try {
    await expect.poll(() => [...checked].sort()).toEqual(['326', '327', '328', '329']);
  } finally {
    releaseChecks();
  }
  await expect(screen(page)).toHaveAttribute('data-checks', '0');
  await page.mouse.click(629, 198);
  await expect(screen(page)).toHaveAttribute('data-sources', '0');
  await page.mouse.click(584, 198);
  await expect(screen(page)).toHaveAttribute('data-sources', '330');
  await page.locator('#project').click();
  await expect(screen(page)).toHaveAttribute('data-layer', 'TRACKS');
  await expect(nav(page, 'AUDIO ENG')).toHaveAccessibleDescription('01 / 01, AAC, 2.0');
  await expect(nav(page, 'SUBTITLES OFF')).toHaveAccessibleDescription('00 / 01');
  await page.getByRole('button', { name: 'Return to sources' }).click();
  await expect(screen(page)).toHaveAttribute('data-layer', 'SOURCES');
  await expect(screen(page)).toHaveAttribute('data-session', 'idle');
  await expect(page.locator('#project')).toHaveAccessibleName('Select tracks for Signal 329');
  await page.locator('#project').click();
  await expect(screen(page)).toHaveAttribute('data-layer', 'TRACKS');
  await page.mouse.click(996, 467);
  await expect(nav(page, 'SUBTITLES RUS')).toHaveAccessibleDescription('01 / 01, ASS');
  await page.mouse.click(398, 740);
  const playing = page.waitForRequest('**/api/action');
  await page.locator('#project').click();
  expect((await playing).postDataJSON()).toMatchObject({
    op: 'play',
    file: 1,
    audio: { id: 1 },
    sub: { id: 2 },
    subOff: false,
    audioDelay: 0.16
  });
  expect(errors).toEqual([]);
});
test('Minimal counts real streams and distinguishes same-language tracks through wrap', async ({
  page
}) => {
  const errors = watchErrors(page);
  const initial = await (await page.request.get('/api/preferences')).json();
  await page.route('**/api/preferences*', (route) =>
    route.fulfill({
      json: {
        ...initial,
        uiMode: 'minimal',
        audio: '',
        sub: ''
      }
    })
  );
  await history(page);
  const releases = [
    { id: 'one', name: 'Signal', quality: '1080p', live: true, seeds: 3, size: 2e9 }
  ];
  await page.route('**/api/sources', (route) =>
    route.fulfill({ body: JSON.stringify({ done: 1, total: 1, releases }) + '\n' })
  );
  await page.route('**/api/peers', (route) => route.fulfill({ json: [] }));
  const session = {
    id: 'b',
    revision: 50,
    state: 'awaiting selection',
    title: first,
    selected: 1,
    files: [{ id: 1, path: 'Signal.mkv', length: 2e9 }],
    probe: {
      fileId: 1,
      tracks: [
        { id: 1, kind: 'audio', lang: 'eng', name: 'Stereo', codec: 'aac', channels: 2 },
        { id: 4, kind: 'audio', lang: 'eng', name: 'Commentary', codec: 'aac', channels: 2 },
        { id: 2, kind: 'sub', lang: 'eng', name: 'Full', codec: 'ass' },
        { id: 8, kind: 'sub', lang: 'eng', name: 'Signs', forced: true, codec: 'ass' },
        { id: 13, kind: 'sub', lang: 'eng', name: 'SDH', codec: 'ass' }
      ]
    }
  };
  await page.route('**/api/open', (route) => route.fulfill({ json: session }));
  await page.route('**/api/action', (route) =>
    route.fulfill({ json: { revision: 51, state: 'playing', active: true } })
  );
  await start(page);
  await expect(screen(page)).toHaveAttribute('data-ui-mode', 'minimal');
  await page.locator('#project').click();
  await expect(screen(page)).toHaveAttribute('data-sources', '1');
  await page.locator('#project').click();
  const off = nav(page, 'SUBTITLES OFF'),
    sub = nav(page, 'SUBTITLES ENG');
  await expect(off).toHaveAccessibleDescription('00 / 03');
  await page.keyboard.press('ArrowDown');
  await expect(nav(page, 'AUDIO ENG')).toHaveAccessibleDescription('02 / 02, Commentary, AAC, 2.0');
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowUp');
  await expect(off).toHaveAccessibleDescription('00 / 03');
  for (const reading of [
    '01 / 03, Full, ASS',
    '02 / 03, FORCED · Signs, ASS',
    '03 / 03, SDH, ASS'
  ]) {
    await page.keyboard.press('ArrowDown');
    await expect(sub).toHaveAccessibleDescription(reading);
  }
  await page.keyboard.press('ArrowDown');
  await expect(off).toHaveAccessibleDescription('00 / 03');
  await page.mouse.click(996, 467);
  await page.mouse.click(996, 467);
  const playing = page.waitForRequest('**/api/action');
  await page.locator('#project').click();
  expect((await playing).postDataJSON()).toMatchObject({
    op: 'play',
    audio: { id: 4 },
    sub: { id: 8, forced: true },
    subOff: false
  });
  expect(errors).toEqual([]);
});
test('the 2D renderer handles the empty profile and a title lookup', async ({ page }) => {
  const errors = watchErrors(page);
  await page.addInitScript(() => {
    const context = HTMLCanvasElement.prototype.getContext;
    Object.defineProperty(HTMLCanvasElement.prototype, 'getContext', {
      value: function (type: string, ...args: unknown[]) {
        return type === 'webgl2' ? null : Reflect.apply(context, this, [type, ...args]);
      }
    });
  });
  await start(page);
  await expect(screen(page)).toHaveAttribute('data-engine', 'proof');
  await page.locator('#project').click();
  await expect(page.locator('#query')).toBeFocused();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('Enter');
  await expect(screen(page)).toHaveAttribute('data-ui-mode', 'minimal');
  await page.keyboard.press('Enter');
  await expect(screen(page)).toHaveAttribute('data-ui-mode', 'ballistic');
  await page.getByRole('button', { name: 'Return', exact: true }).click();
  await expect(screen(page)).toHaveAttribute('data-layer', 'GATE');
  expect(errors).toEqual([]);
});

test('keyboard search waits for the catalogue and keeps the selected episode and query on return', async ({
  page
}) => {
  const errors = watchErrors(page);
  const title = { ...first, kind: 'series', name: 'Signal Noise' };
  await page.route('**/api/catalog*', (route) => route.fulfill({ json: [title, first] }));
  await page.route('**/api/detail*', (route) =>
    route.fulfill({
      json: {
        title,
        seasons: [1],
        episodes: [
          { season: 1, number: 1, name: 'First' },
          { season: 1, number: 3, name: 'Third' }
        ]
      }
    })
  );
  await page.route('**/api/sources', (route) =>
    route.fulfill({ body: '{"releases":[],"done":1,"total":1}\n' })
  );
  await start(page);
  await page.keyboard.type('signal');
  await page.keyboard.press('Enter');
  await expect(page.locator('#query')).toHaveValue('signal');
  await expect(page.getByRole('button', { name: 'Episode E01' })).toBeVisible();
  await page.getByRole('button', { name: 'Episode E01' }).click();
  await expect(page.getByRole('button', { name: 'Episode E03' })).toBeVisible();
  const search = page.waitForRequest('**/api/sources');
  await page.locator('#searchActions').getByText('SOURCES').click();
  expect((await search).postDataJSON().title).toMatchObject({
    name: 'Signal Noise',
    season: 1,
    episode: 3,
    episodeName: 'Third'
  });
  await page.locator('nav button').first().click();
  await expect(page.locator('#query')).toHaveValue('signal');
  await expect(page.getByRole('button', { name: 'Episode E03' })).toBeVisible();
  await page.locator('#releaseMode').click();
  await page.locator('#query').fill('Сигнал S01');
  const raw = page.waitForRequest('**/api/sources');
  await page.keyboard.press('Enter');
  expect((await raw).postDataJSON().query).toBe('Сигнал S01');
  expect(errors).toEqual([]);
});

test('old design opens the pre-cinema library and can return', async ({ page }) => {
  const errors = watchErrors(page);
  await start(page);
  await page.locator('#toolsMore').click();
  await expect(page).toHaveURL(/\?classic$/);
  await expect(page.locator('.console')).toBeVisible();
  await expect
    .poll(async () => (await (await page.request.get('/api/preferences')).json()).design)
    .toBe('classic');
  await page.goto('/');
  await expect(page.locator('.console')).toBeVisible();
  await page.locator('.console header').getByText('[SEARCH]', { exact: true }).click();
  await expect(page.locator('input[aria-label="Search"]')).toBeVisible();
  await page.getByRole('button', { name: 'Projector', exact: true }).click();
  await expect(screen(page)).toHaveAttribute('data-ready', 'true');
  expect((await (await page.request.get('/api/preferences')).json()).design).toBe('projector');
  expect(errors).toEqual([]);
});

test('scale and curvature survive both interfaces and keep the return contact aligned', async ({
  page
}) => {
  const errors = watchErrors(page);
  const read = async () => (await page.request.get('/api/preferences')).json();
  const initial = await read();
  try {
    await page.setViewportSize({ width: 1280, height: 720 });
    await start(page);
    const settings = page.getByRole('button', { name: 'Settings', exact: true });
    const before = await nav(page, 'HOME').boundingBox();
    await settings.click();
    const step = async (direction: string, n: number) => {
      for (let i = 0; i < n; i++) await page.keyboard.press('Arrow' + direction);
    };
    await step('Down', 3);
    await step('Left', 5);
    await expect(page.locator('#project')).toHaveAccessibleName('DPI SCALE 75%');
    await step('Down', 4);
    await step('Left', 8);
    await expect(page.locator('#project')).toHaveAccessibleName('CURVATURE 60%');
    await expect.poll(read).toMatchObject({ uiScale: 75, curvature: 60, scale: initial.scale });
    await page.reload();
    await expect(screen(page)).toHaveAttribute('data-dpi', '75');
    await expect(screen(page)).toHaveAttribute('data-curvature', '60');
    const after = await nav(page, 'HOME').boundingBox();
    expect(after!.width).toBeLessThan(before!.width * 0.84);
    await nav(page, 'HISTORY').click();
    await settings.click();
    await page.getByRole('button', { name: 'Return', exact: true }).click();
    await page.locator('#toolsMore').click();
    await page.getByText('[SETTINGS]', { exact: true }).click();
    await page.getByLabel('DPI scale').selectOption({ label: '85%' });
    await page.getByText('[SAVE]', { exact: true }).click();
    await expect.poll(read).toMatchObject({ uiScale: 85, curvature: 60, design: 'classic' });
    await page.getByRole('button', { name: 'Projector', exact: true }).click();
    await expect(screen(page)).toHaveAttribute('data-dpi', '85');
    expect(errors).toEqual([]);
  } finally {
    await page.request.post('/api/preferences', {
      headers: { Origin: new URL(page.url()).origin },
      data: { id: '', prefs: initial }
    });
  }
});

test('history gets a missing tagline, Popular fades in the synopsis, picks work on a long reel', async ({
  page
}) => {
  const errors = watchErrors(page);
  const lines = {
    ...first,
    tagline: undefined,
    overview: 'The radar operator discovers a signal.'
  };
  await page.route('**/api/history*', (route) =>
    route.fulfill({ json: [{ key: 'one', title: lines, updated: Date.now() }] })
  );
  await page.route('**/api/detail*', (route) => {
    const id = new URL(route.request().url()).searchParams.get('id')!;
    return route.fulfill({
      json: { title: { ...lines, id, name: 'Signal ' + (Number(id.slice(2)) - 1) }, tmdb: '100' }
    });
  });
  await page.route('**/api/tagline*', (route) =>
    route.fulfill({ json: { tagline: 'An echo returns.' } })
  );
  await page.route('**/api/catalog*', (route) =>
    route.fulfill({
      json: Array.from({ length: 180 }, (_, i) => ({
        ...lines,
        id: 'tt' + String(i + 1).padStart(7, '0'),
        name: 'Signal ' + i
      }))
    })
  );
  await start(page);
  await expect(screen(page)).toHaveAttribute('data-tagline', 'An echo returns.');
  await nav(page, 'POPULAR').click();
  await expect(page).toHaveTitle(/SIGNAL 0$/);
  await page.mouse.move(720, 312);
  await expect(page.locator('#synopsis')).toHaveClass(/visible/);
  await expect(page.locator('#synopsis')).toContainText('radar operator');
  await page.mouse.click(720, 762);
  await expect(page.locator('#synopsis')).not.toHaveClass(/visible/);
  await page.keyboard.press('ArrowRight');
  await expect(page).toHaveTitle(/SIGNAL 1$/);
  await page.mouse.down();
  await page.waitForTimeout(680);
  await page.mouse.up();
  await expect(page).toHaveTitle(/SIGNAL 0$/);
  expect(errors).toEqual([]);
});

test('the ultrawide projector fills the viewport including the return contact', async ({
  page
}) => {
  await page.setViewportSize({ width: 2752, height: 1152 });
  await start(page);
  for (const selector of ['#screen', '#glass', '#ink']) {
    expect(await page.locator(selector).boundingBox()).toEqual({
      x: 0,
      y: 0,
      width: 2752,
      height: 1152
    });
  }
  await page.locator('#return').click();
  await expect(screen(page)).toHaveAttribute('data-panel', 'PLAYBACK');
  await page.locator('#return').click();
  await expect(screen(page)).toHaveAttribute('data-layer', 'GATE');
});

test('backing around Popular stays on loaded films and only a forward pass extends a reel', async ({
  page
}) => {
  const pages: string[] = [];
  await page.route('**/api/catalog*', (route) => {
    const params = new URL(route.request().url()).searchParams;
    const kind = params.get('kind'),
      n = Number(params.get('page'));
    pages.push(kind + '/' + n);
    return route.fulfill({
      json: Array.from({ length: 10 }, (_, i) => ({
        id: kind + '-' + n + '-' + i,
        kind,
        name: kind + ' ' + n + ' ' + i
      }))
    });
  });
  await page.route('**/api/detail*', (route) => route.fulfill({ json: {} }));
  await start(page);
  await nav(page, 'POPULAR').click();
  await expect(page).toHaveTitle(/MOVIE 1 0$/);
  for (let n = 0; n < 3; n++) {
    await page.keyboard.press('ArrowLeft');
    await expect(page).toHaveTitle(/MOVIE 1 9$/);
    await page.keyboard.press('ArrowRight');
    await expect(page).toHaveTitle(/MOVIE 1 0$/);
  }
  expect(pages.slice().sort()).toEqual(['anime/1', 'movie/1', 'series/1']);
  for (let n = 0; n < 7; n++) await page.keyboard.press('ArrowRight');
  await expect(page).toHaveTitle(/MOVIE 1 7$/);
  await expect.poll(() => pages.slice(3)).toEqual(['movie/2']);
});

test('desktop inks keep the selected paper and the source sweep follows indexer completions', async ({
  page
}) => {
  await history(page);
  const initial = await (await page.request.get('/api/preferences')).json();
  await page.route('**/api/preferences*', (route) =>
    route.fulfill({ json: { ...initial, uiMode: 'minimal', phosphor: 'desktop/fixture' } })
  );
  const stock = {
    Name: 'Fixture',
    Scheme: 'light',
    Base: '#efe4df',
    Panel: '#dec1b4',
    Accent: '#8a1454',
    Text: '#28051b',
    Dim: '#6d4c51',
    Hot: '#600423',
    Contact: '#7e4c04'
  };
  await page.route('**/api/themes*', (route) => route.fulfill({ json: { fixture: stock } }));
  await page.route('**/api/sources', (route) =>
    route.fulfill({ body: '{"done":0,"total":8}\n{"done":6,"total":8,"failed":1}\n' })
  );
  await start(page);
  const palette = await screen(page).evaluate((el) =>
    ['base', 'panel', 'accent', 'paper', 'dim', 'hot', 'index'].map((v) =>
      getComputedStyle(el).getPropertyValue('--stock-' + v)
    )
  );
  expect(palette).toEqual([
    stock.Base,
    stock.Panel,
    stock.Accent,
    stock.Text,
    stock.Dim,
    stock.Hot,
    stock.Contact
  ]);
  await page.locator('#project').click();
  await expect(screen(page)).toHaveAttribute('data-indexers', '6/8');
  await page.locator('nav button').first().click();
  await expect(screen(page)).not.toHaveAttribute('data-indexers');
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  const project = page.locator('#project');
  const total = Object.keys(nativeStocks).length + 1;
  await expect(project).toHaveAccessibleDescription(total + ' / ' + total);
  await page.keyboard.press('ArrowRight');
  await expect(project).toHaveAccessibleName('PHOSPHOR ORIGINAL');
  await expect(project).toHaveAccessibleDescription('01 / ' + total);
  await page.keyboard.press('Escape');
  await expect(project).not.toHaveAttribute('aria-description');
});

test('portable setup validates a proxy and reopens from Network without exposing credentials', async ({
  page
}) => {
  let setup = true,
    last = '';
  await page.route('**/api/portable*', (route) => {
    if (route.request().method() === 'POST') {
      last = route.request().postDataJSON().proxy;
      if (last === 'bad') return route.fulfill({ status: 400, json: { error: 'Bad address' } });
      setup = false;
    }
    return route.fulfill({
      json: { portable: true, setup, address: setup ? '' : 'socks5://proxy.test:1080' }
    });
  });
  await start(page);
  const field = page.getByLabel('HTTP / SOCKS5');
  await field.fill('bad');
  await field.press('Enter');
  await expect(page.getByText('Bad address')).toBeVisible();
  await field.fill('socks5://proxy.test:1080');
  await field.press('Enter');
  await expect.poll(() => last).toEqual('socks5://proxy.test:1080');
  await expect(field).toBeHidden();
  await expect(screen(page)).toHaveAttribute('data-ready', 'true');
  await page.locator('#return').click();
  await nav(page, 'SERVICES').click();
  for (const key of ['ArrowUp', 'Enter', 'ArrowDown', 'ArrowDown', 'ArrowDown', 'Enter'])
    await page.keyboard.press(key);
  await expect(field).toBeVisible();
  await expect(field).toHaveAttribute('placeholder', 'socks5://proxy.test:1080');
  await page.getByText('DIRECT ONLY', { exact: true }).click();
  await expect.poll(() => last).toEqual('');
});
