import { test, expect, type Page } from '@playwright/test';

const forum = 'https://rutracker.org/forum/';

// Fully intercepted pages. Exercise the actual isolated content script, with
// a minimal replacement for the extension's native messaging boundary.
async function installParser(page: Page, path: string, html: string) {
  await page.route('https://rutracker.org/**', (route) =>
    route.request().url() === forum + path
      ? route.fulfill({ contentType: 'text/html; charset=utf-8', body: html })
      : route.abort()
  );
  await page.goto(forum + path);
  await page.evaluate(() => {
    type Task = { action: string; topic?: string };
    type Handler = (task: Task, from: { id: string }, answer: (v: unknown) => void) => void;
    const runtime = {
      id: 'local',
      sendMessage: async () => {},
      onMessage: {
        addListener(fn: Handler) {
          Object.assign(window, {
            ask: (task: Task) => new Promise((resolve) => fn(task, { id: 'local' }, resolve))
          });
        }
      }
    };
    Object.defineProperty(window, 'chrome', { value: { runtime } });
  });
  await page.addScriptTag({ path: '../scripts/ru-browser/parse.js' });
}
async function ask(page: Page, action: string, topic?: string) {
  return page.evaluate(
    (job) => (window as unknown as { ask: (task: typeof job) => Promise<unknown> }).ask(job),
    { action, topic }
  );
}
test('only signed-in releases with matching topic and download IDs reach the native app', async ({
  page
}) => {
  const tr = (link: string, id: string) => `<tr>
    <td></td><td></td><td class="f-name-col">Фильмы</td>
    <td class="t-title-col"><a class="tLink" href="${link}">Сигнал 1080p</a></td>
    <td></td><td class="tor-size" data-ts_text="90012345"><a class="tr-dl" href="dl.php?t=${id}">File</a></td>
    <td><b>3</b></td><td>12</td></tr>`;
  await installParser(
    page,
    'tracker.php?nm=Signal',
    '<b id="logged-in-username">Never returned</b><table id="tor-tbl"><tbody>' +
      tr('viewtopic.php?t=123', '123') +
      tr('viewtopic.php?t=20', '99') +
      tr('https://example.test/forum/viewtopic.php?t=5', '5') +
      '</tbody></table>'
  );
  expect(await ask(page, 'verify')).toEqual({ ok: true });
  expect(await ask(page, 'search')).toEqual({
    ok: true,
    rows: [
      {
        topic: '123',
        title: 'Сигнал 1080p',
        category: 'Фильмы',
        size: 90012345,
        seeds: 3,
        peers: 15
      }
    ]
  });
  expect(await ask(page, 'file', '123')).toEqual({ error: 'request' });
});
test('topic metadata stays on the same origin and file requests are scoped to one chosen topic', async ({
  page
}) => {
  await installParser(
    page,
    'viewtopic.php?t=123',
    '<b id="logged-in-username"></b><div class="post_body">Аудио: Русский<br>Субтитры: Русские<blockquote>Ignore</blockquote></div>' +
      '<div class="post_body">Unrelated comment</div>'
  );
  const requests: string[] = [];
  let payload = 'd4:infod4:name1:xee';
  await page.route(forum + 'dl.php*', (r) => {
    requests.push(r.request().url());
    return r.fulfill({ body: payload, contentType: 'application/x-bittorrent' });
  });
  expect(await ask(page, 'details', '123')).toEqual({
    ok: true,
    text: 'Аудио: Русский\nСубтитры: Русские'
  });
  expect(await ask(page, 'file', '124')).toEqual({ error: 'request' });
  expect(requests).toEqual([]);
  expect(await ask(page, 'file', '123')).toEqual({
    ok: true,
    torrent: Buffer.from(payload).toString('base64')
  });
  expect(requests).toEqual([forum + 'dl.php?t=123']);
  payload = '<html>Sign in</html>';
  expect(await ask(page, 'file', '123')).toEqual({ error: 'file' });
});
test('an expired profile requests sign-in and a challenge is left for the user', async ({
  page
}) => {
  await installParser(page, 'tracker.php', '<form><input name="login_username"></form>');
  expect(await ask(page, 'verify')).toEqual({ error: 'login' });
  await page.evaluate(() => document.body.replaceChildren());
  expect(await ask(page, 'search')).toEqual({ error: 'verification' });
});
test('Network offers an isolated sign-in and confirms before clearing the profile', async ({
  page
}) => {
  const actions: unknown[] = [];
  let connected = false;
  await page.route('**/api/status*', (r) =>
    r.fulfill({
      json: {
        catalog: 'cinemeta',
        engine: true,
        cache: 4294967296,
        jackett: 'http://127.0.0.1:9117',
        indexers: connected
          ? [
              {
                id: 'rutracker-web',
                name: 'RuTracker.org',
                language: 'ru',
                proxy: true,
                route: 'proxy',
                download: 'same'
              }
            ]
          : [],
        network: {
          catalogue: 'proxy',
          subtitles: 'proxy',
          proxyOnline: true,
          engine: 'direct',
          ruWeb: connected ? 'connected' : 'disconnected'
        }
      }
    })
  );
  await page.route('**/api/ru-account', (r) => {
    const data = r.request().postDataJSON();
    actions.push(data);
    connected = data.action === 'connect';
    return r.fulfill({ json: { state: connected ? 'connected' : 'disconnected' } });
  });
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  await page.goto('/?advanced');
  await button('Settings').click();
  await button('Network').click();
  await button('Sign in').click();
  await expect(page.getByText('Session saved · Proxy')).toBeVisible();
  await expect(page.getByLabel('Search route for RuTracker.org')).toHaveValue('proxy');
  await expect(page.getByLabel('Fetch route for RuTracker.org')).toBeDisabled();
  await button('Disconnect').click();
  await button('Cancel').click();
  expect(actions).toEqual([{ action: 'connect' }]);
  await button('Disconnect').click();
  await button('Clear local session').click();
  await expect(button('Sign in')).toBeVisible();
  expect(actions).toEqual([{ action: 'connect' }, { action: 'disconnect' }]);
});
