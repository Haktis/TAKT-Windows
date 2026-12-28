import { defineConfig } from '@playwright/test';

const baseURL = 'http://127.0.0.1:17471';
export default defineConfig({
  testDir: './tests',
  use: { baseURL, viewport: { width: 1600, height: 800 }, reducedMotion: 'reduce' },
  timeout: 15000,
  retries: 0,
  workers: 1,
  reporter: 'list',
  webServer: {
    command:
      process.platform === 'win32'
        ? 'cd .. && go test -run ^TestOfflineUI$ -timeout 15m'
        : 'bash tests/serve',
    env: { TAKT_WEB_FIXTURE: '1' },
    url: baseURL + '/api/session',
    gracefulShutdown:
      process.platform === 'win32' ? undefined : { signal: 'SIGTERM', timeout: 4500 }
  }
});
