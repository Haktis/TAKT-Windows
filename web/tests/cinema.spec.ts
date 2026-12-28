import { test, expect, type Page } from '@playwright/test';
import type { Title, Session, FileRow, Release } from '../src/lib/types';

const film: Title = {
  id: 'tt1234567',
  name: 'Signal',
  kind: 'movie',
  year: '2060',
  runtime: '114 min'
};
const series: Title = {
  id: 'tt1234568',
  name: 'Сигнал',
  original: 'Signal',
  originalLang: 'ja',
  kind: 'series',
  year: '2061'
};
const films = [film, series, { ...film, name: 'Echo', id: 'tt1234569' }];
const releases: Release[] = Array.from({ length: 36 }, (_, i) => ({
  id: 'release-' + i,
  name:
    'Signal ' +
    String(i).padStart(2, '0') +
    ' ' +
    (i === 2 ? 'Studio' : '') +
    (i === 5 ? ' Extended' : ''),
  edition: i === 5 ? 'Extended' : undefined,
  trackers: ['Video', 'Anime'],
  size: 5500000000,
  seeds: i * 2,
  format: 'Blu-ray',
  quality: '2160p',
  encode: 'HEVC',
  reasons: ['Season pack'],
  score: 300 - i
}));
const files: FileRow[] = [1, 2, 4, 4].map((n, i) => ({
  id: i + 1,
  path: 'Signal.S01E0' + n + '.mkv',
  season: 1,
  episode: n,
  length: 3600000000
}));
const inspector: Session = {
  id: 'test',
  revision: 10,
  state: 'awaiting selection',
  message: 'Choose a file',
  title: { ...series, count: 4 },
  position: 0,
  duration: 0,
  active: false,
  finished: false,
  selected: 1,
  peers: 7,
  engineSeeds: 4,
  files,
  checked: {
    1: {
      fileId: 1,
      width: 1920,
      height: 1080,
      pictureWidth: 1920,
      pictureHeight: 804,
      aspect: 16 / 9,
      video: 'hevc',
      duration: 1411,
      fps: 23.976,
      tracks: [
        { id: 1, kind: 'audio', lang: 'jpn', codec: 'aac', channels: 2 },
        { id: 2, kind: 'audio', lang: 'rus', name: 'Studio', codec: 'ac3', channels: 6 },
        {
          id: 1,
          kind: 'sub',
          lang: 'rus',
          origin: 'embedded',
          codec: 'ass',
          cue: 'Decoded · 00:01'
        }
      ]
    }
  }
};
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
async function mockCatalogue(page: Page) {
  await page.route('**/api/catalog?*', (route) => route.fulfill({ json: films }));
  await page.route('**/api/detail?*', (route) => {
    const id = new URL(route.request().url()).searchParams.get('id');
    return route.fulfill({
      json: {
        title: films.find((v) => v.id === id),
        seasons: [1, 2],
        episodes: [
          { season: 1, number: 1, name: 'First' },
          { season: 1, number: 2, name: 'Second' },
          { season: 2, number: 1, name: 'Return' }
        ]
      }
    });
  });
  await page.route('**/api/sources', (route) =>
    route.fulfill({
      contentType: 'application/x-ndjson',
      body: [
        { total: 3, done: 0, failed: 0 },
        { total: 3, done: 3, failed: 1, unavailable: ['Slow tracker'], releases }
      ]
        .map((v) => JSON.stringify(v) + '\n')
        .join('')
    })
  );
}
test.beforeEach(async ({ page }) => {
  page.on('pageerror', (err) => {
    throw err;
  });
  await mockCatalogue(page);
  await page.goto('/?advanced');
  await expect(page.getByText('23.976 Hz')).toBeVisible();
});

test('first keystroke, Cyrillic, episode selection and isolated series preferences', async ({
  page
}) => {
  await page.setViewportSize({ width: 2752, height: 1152 });
  await page.keyboard.type('Signal');
  await expect(page.getByLabel('Search', { exact: true })).toHaveValue('Signal');
  await expect(page.locator('.columns.lib.selected')).toContainText('Signal');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect(page.locator('h1:visible')).toHaveText('Сигнал');
  await page.getByRole('combobox', { name: 'Episode' }).selectOption({ index: 1 });
  await button(page, 'Series preferences').click();
  await page.getByLabel('Dub / studio').fill('Studio');
  await button(page, 'Save').click();
  await button(page, 'Series preferences').click();
  await expect(page.getByLabel('Dub / studio')).toHaveValue('Studio');
  await page.keyboard.press('Escape');
  await expect(button(page, 'Series preferences')).toBeVisible();
  await button(page, 'Sources').click();
  await expect(page.locator('.source-header h2')).toContainText('S01E02');
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(page.locator('.columns.lib.selected')).toContainText('Сигнал');
  await button(page, 'Settings').click();
  await expect(page.getByLabel('Dub / studio')).toHaveValue('');
});

test('poster reel, shortlist, draw and tab persistence', async ({ page }) => {
  await button(page, 'Popular').click();
  await expect(page.locator('.cover')).toHaveCount(3);
  await page.keyboard.press('Space');
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('Space');
  await button(page, 'Picks 2').click();
  await expect(page.locator('.cover')).toHaveCount(2);
  await button(page, 'Draw a title').click();
  await expect(page.locator('.hero h1')).toHaveText(/Signal|Сигнал/);
  await page.reload();
  await button(page, 'Popular').click();
  await button(page, 'Picks 2').click();
  await expect(page.locator('.cover')).toHaveCount(2);
});

test('release sorting, explicit cuts, failures and compact controls', async ({ page }) => {
  await page.setViewportSize({ width: 865, height: 655 });
  await button(page, 'Search titles').click();
  await button(page, 'Releases').click();
  await page.getByLabel('Search', { exact: true }).fill('Signal');
  await page.keyboard.press('Enter');
  await expect(button(page, 'Inspect')).toBeInViewport();
  await page.getByText('1 unavailable', { exact: false }).click();
  await expect(page.getByText('Slow tracker')).toBeVisible();
  await page.getByLabel('Cut', { exact: true }).selectOption('Extended');
  await expect(page.locator('button.release')).toHaveCount(1);
  await page.getByLabel('Cut', { exact: true }).selectOption('');
  await button(page, 'Swarm').click();
  await expect(page.locator('.release.selected')).toContainText('Signal 35');
  await page.getByLabel('Filter results').fill('Studio');
  await expect(page.locator('.release.selected')).toContainText('Signal 02');
  await page.getByLabel('Filter results').fill('');
  await page.keyboard.press('PageDown');
  await expect(page.locator('.release.selected')).toBeInViewport();
  await expect(page.locator('.release.selected')).toContainText('Signal 25');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test('magnet bypasses catalogue and failed engine offers recovery', async ({ page }) => {
  let searches = 0;
  page.on('request', (req) => {
    if (req.url().includes('/api/catalog')) searches++;
  });
  await page.evaluate(() => {
    const clipboardData = new DataTransfer();
    clipboardData.setData('text/plain', 'magnet:?xt=urn:btih:' + '1'.repeat(40));
    document.dispatchEvent(
      new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData })
    );
  });
  await expect(button(page, 'Retry')).toBeVisible();
  await expect(page.getByText(/TorrServer is offline/)).toBeVisible();
  await button(page, 'Cancel').click();
  await expect(page.getByText('23.976 Hz')).toBeVisible();
  expect(searches).toBe(0);
});

test('playlist evidence, audio, subtitles and picture selections survive measurement', async ({
  page
}) => {
  let action: Record<string, unknown> = {};
  await page.route('**/api/upload', (r) => r.fulfill({ json: inspector }));
  await page.route('**/api/action', (r) => {
    action = r.request().postDataJSON();
    return r.fulfill({ json: { ...inspector, revision: 11 } });
  });
  await page.locator('header input[type=file]').setInputFiles({
    name: 'Signal.torrent',
    mimeType: 'application/x-bittorrent',
    buffer: Buffer.from('fixture')
  });
  await expect(page.getByText(/Missing 3/)).toContainText('1 duplicate');
  await expect(page.locator('.inspector .toolbar').first()).toContainText(
    'TorrServer · 7 peers · 4 full seeds · 4 files'
  );
  await expect(page.getByText('Original language')).toBeVisible();
  await expect(page.getByText('Decoded · 00:01')).toBeVisible();
  await expect(page.getByText(/ULTRAWIDE/)).toBeVisible();
  await page.getByText('Trim bars on playback', { exact: false }).click();
  await page.getByRole('button', { name: /Studio · Other language/ }).click();
  await page.getByText('ASS · embedded').click();
  await button(page, 'Check cues').click();
  await expect.poll(() => action.op).toBe('cues');
  await button(page, 'Play').click();
  await expect.poll(() => action.op).toBe('play');
  expect(action).toMatchObject({
    id: 'test',
    file: 1,
    trim: true,
    audio: { id: 2 },
    sub: { id: 1 }
  });
});

test('unlinked subtitle lookup uses a selected record and a server-issued ticket', async ({
  page
}) => {
  const local = { ...inspector, subProvider: 'stremio', title: { id: '', name: '', kind: '' } };
  await page.route('**/api/upload', (r) => r.fulfill({ json: local }));
  let title = '',
    download = {};
  await page.route('**/api/subtitles', (r) => {
    title = r.request().postDataJSON().title.id;
    return r.fulfill({
      json: [{ ticket: 'match-id', fps: 23.976, name: 'Signal.ru.srt', lang: 'rus' }]
    });
  });
  await page.route('**/api/download-sub', (r) => {
    download = r.request().postDataJSON();
    return r.fulfill({
      json: {
        id: 0,
        kind: 'sub',
        codec: 'srt',
        lang: 'rus',
        origin: 'import',
        name: 'Signal.ru.srt',
        cue: 'Timed text',
        attachment: '123.srt'
      }
    });
  });
  await page.locator('header input[type=file]').setInputFiles({
    name: 'Signal.torrent',
    mimeType: 'application/x-bittorrent',
    buffer: Buffer.from('fixture')
  });
  await button(page, 'Find subtitles').click();
  await page.getByLabel('Subtitle search').fill(film.id);
  await button(page, 'Find').click();
  await button(page, 'Signal 2060 · movie').click();
  await page.locator('.online').filter({ hasText: 'Signal.ru.srt' }).click();
  await expect(
    page.locator('.track-pane .track').filter({ hasText: 'Signal.ru.srt' })
  ).toContainText('[x]');
  expect(title).toBe(film.id);
  expect(download).toEqual({ ticket: 'match-id' });
});

test('picker accepts immediate typing and restores the scrolled release on return', async ({
  page
}) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await button(page, 'Search titles').click();
  await page.keyboard.type('Signal');
  await expect(page.getByLabel('Search', { exact: true })).toHaveValue('Signal');
  await button(page, 'Releases').click();
  await page.keyboard.press('Enter');
  await expect(page.locator('button.release')).toHaveCount(releases.length);
  await page.keyboard.press('PageDown');
  await page.keyboard.press('PageDown');
  const current = page.locator('.release.selected');
  await expect(current).toContainText('Signal 20');
  await expect(current).toBeInViewport();
  await page.route('**/api/open', (r) => r.fulfill({ json: inspector }));
  await page.route('**/api/action', (r) =>
    r.fulfill({ json: { ...inspector, revision: 12, state: 'idle' } })
  );
  await page.keyboard.press('Enter');
  await expect(button(page, 'Cancel')).toBeVisible();
  await button(page, 'Cancel').click();
  await expect(current).toContainText('Signal 20');
  await expect(current).toBeInViewport();
});

test('settings distinguish a public tracker from a configured account on recheck', async ({
  page
}) => {
  const sources = [{ id: 'rutracker-ru', name: 'RuTracker.RU', language: 'ru' }];
  await page.route('**/api/status*', async (route) => {
    const response = await route.fetch();
    const status = await response.json();
    await route.fulfill({ json: { ...status, indexers: sources, jackettIssue: '' } });
  });
  await button(page, 'Settings').click();
  const help = page.locator('.accounts');
  await expect(help).toContainText('RuTracker.org');
  await expect(help).toContainText('RuTracker.RU is a separate site.');
  await expect(page.getByRole('link', { name: 'Open Jackett' })).toHaveAttribute(
    'href',
    'http://127.0.0.1:1'
  );
  await expect(help.getByRole('link')).toHaveCount(0);
  sources.push({ id: 'rutracker', name: 'RuTracker.org', language: 'ru' });
  await button(page, 'Check').click();
  await expect(page.getByText('2 configured')).toBeVisible();
  await expect(help).toContainText('Add indexer');
  await expect(help).not.toContainText('RuTracker.org');
});

test('Sources renders from the first frame and never injects a site shortcut', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.route('**/api/sources', (r) =>
    r.fulfill({
      contentType: 'application/x-ndjson',
      body: JSON.stringify({ done: 1, total: 1, failed: 1 }) + '\n'
    })
  );
  await page.keyboard.type('Signal');
  await expect(page.locator('.columns.lib.selected')).toContainText('Signal');
  await page.keyboard.press('Enter');
  await button(page, 'Sources').click();
  const panel = page.locator('.sources');
  await expect(panel).toBeVisible();
  expect(await panel.evaluate((node) => getComputedStyle(node).animationName)).toBe('none');
  await expect(panel.getByRole('link')).toHaveCount(0);
  await button(page, 'Back').click();
  await expect(panel).toHaveCount(0);
});

test('the history hero opens Sources on the first frame without a clipped or blank workspace', async ({
  page
}) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.route('**/api/history*', (r) =>
    r.fulfill({
      json: [
        {
          key: 'film',
          release: 'Signal',
          title: film,
          file: { id: 1, path: 'Signal.mkv', length: 1e9 },
          duration: 6000,
          position: 30
        }
      ]
    })
  );
  await page.route('**/api/sources', async (r) => {
    await new Promise((resolve) => setTimeout(resolve, 450));
    return r.fulfill({
      contentType: 'application/x-ndjson',
      body: JSON.stringify({ done: 1, total: 1, failed: 0, releases }) + '\n'
    });
  });
  await page.reload();
  await expect(page.locator('.hero')).toBeVisible();
  const frames = await button(page, 'Sources').evaluate(async (el) => {
    (el as HTMLElement).click();
    const seen = [];
    for (let i = 0; i < 16; i++) {
      await new Promise((resolve) => requestAnimationFrame(resolve));
      const node = document.querySelector<HTMLElement>('.sources');
      seen.push(
        !!node &&
          getComputedStyle(node).clipPath === 'none' &&
          node.getBoundingClientRect().height > 150 &&
          node.querySelector<HTMLElement>('.header-row')!.getBoundingClientRect().height > 10
      );
    }
    return seen;
  });
  expect(frames.every(Boolean)).toBe(true);
  await expect(page.locator('.sources .release.selected')).toBeVisible();
});

test('Home groups episodes, resumes the highlighted file and keeps every file in History', async ({
  page
}) => {
  const episode = (n: number) => ({
    key: 'show-' + n,
    title: { ...series, season: 1, episode: n, episodeName: 'Episode ' + n },
    file: { id: n, path: 'Signal.S01E0' + n + '.mkv', length: 1e9 },
    duration: 1800,
    position: 30 * n,
    finished: false
  });
  const recent = [episode(2), episode(1), { ...episode(3), key: 'feature', title: film }];
  await page.route('**/api/history*', (r) => r.fulfill({ json: recent }));
  let opened;
  await page.route('**/api/open', (r) => {
    opened = r.request().postDataJSON();
    return r.fulfill({ json: inspector });
  });
  await page.route('**/api/action', (r) =>
    r.fulfill({ json: { ...inspector, revision: 11, state: 'idle' } })
  );
  await page.reload();
  await expect(page.locator('.tile')).toHaveCount(2);
  await expect(page.locator('.episode')).toContainText('S01E02');
  await page.keyboard.press('ArrowRight');
  await expect(page.locator('.hero h1')).toHaveText('Signal');
  await page.keyboard.press('Enter');
  await expect(button(page, 'Cancel')).toBeVisible();
  expect(opened).toEqual({ history: 'feature', next: false });
  await button(page, 'Cancel').click();
  await expect(page.locator('.hero h1')).toHaveText('Signal');
  await button(page, 'Full history').click();
  await expect(page.locator('.columns.lib')).toHaveCount(3);
  await page.getByLabel('Filter history').fill('s01e01');
  await expect(page.locator('.columns.lib')).toHaveCount(1);
  await expect(page.locator('aside')).toContainText('Signal.S01E01.mkv');
});

test('the slash shortcut opens a clean search and the empty shortlist stays local', async ({
  page
}) => {
  const requests: string[] = [];
  page.on('request', (req) => {
    if (req.url().includes('/api/catalog')) requests.push(req.url());
  });
  await page.keyboard.press('/');
  await expect(page.getByLabel('Search', { exact: true })).toHaveValue('');
  await expect(page.getByLabel('Search', { exact: true })).toBeFocused();
  await button(page, 'Picks').click();
  await expect(page.getByText('No picks yet')).toBeVisible();
  expect(requests).toEqual([]);
  await button(page, 'Browse movies').click();
  await expect(page.locator('.cover')).toHaveCount(films.length);
  await page.keyboard.press('Space');
  await button(page, 'Picks 1').click();
  await expect(page.locator('.cover')).toHaveCount(1);
  await button(page, 'Popular').click();
  await expect(page.locator('.cover')).toHaveCount(3);
});

test('the active cover stays reachable at desktop and phone sizes with long names', async ({
  page
}) => {
  await page.route('**/api/history*', (r) =>
    r.fulfill({
      json: Array.from({ length: 14 }, (_, i) => ({
        key: 'film' + i,
        title: {
          ...film,
          id: 'film' + i,
          name: 'Длинное название фильма о путешествии к центру Земли ' + i
        },
        file: { id: i, path: 'Film.mkv', length: 1e9 },
        duration: 7200,
        position: 1245
      }))
    })
  );
  await page.reload();
  await expect(page.locator('.tile')).toHaveCount(14);
  for (const [width, height] of [
    [2752, 1050],
    [1280, 720],
    [900, 665],
    [390, 844]
  ]) {
    await page.setViewportSize({ width, height });
    await button(page, 'Home').click();
    for (let i = 0; i < 13; i++) await page.keyboard.press('ArrowRight');
    await expect(page.locator('.tile.current')).toBeInViewport();
    await expect(page.locator('.hero h1')).toContainText('13');
    await expect(button(page, 'Resume')).toBeInViewport();
    expect(await page.locator('.home').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  }
});
