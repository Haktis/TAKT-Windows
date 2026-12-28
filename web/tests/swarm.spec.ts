import { test, expect } from '@playwright/test';
import { streamFit, streamRank, seedCount, isPreview } from '../src/lib/streamFit';
import { matchesRelease } from '../src/lib/sourceTools';
import { mergeEvidence, createDiscovery } from '../src/lib/sourceScan';
import type { Release } from '../src/lib/types';

const release = (i: number): Release => ({
  id: String(i),
  name: 'Signal',
  quality: '2160p',
  encode: 'HEVC',
  format: 'BluRay',
  trackers: [],
  seeds: 484,
  size: 7.4 * 2 ** 30,
  reasons: [],
  score: 500 - i,
  live: true,
  sampleable: true,
  scrapable: true
});

test('swarm counts and filters stay independent of connections, silence and partial copies', () => {
  const row = release(0);
  row.reports = [
    { tracker: 'A', seeds: 214 },
    { tracker: 'B', seeds: 100 }
  ];
  const at = Date.now();
  for (const peers of [0, 5, 21]) {
    row.evidence = {
      seen: at,
      peers,
      engineSeeds: Math.min(4, peers),
      live: { at, peers, seeds: Math.min(5, peers) }
    };
    expect(seedCount(row)).toBe(484);
    expect(isPreview(row)).toBe(true);
    expect(matchesRelease(row, { minSeeds: 400 }, [], '')).toBe(true);
  }
  row.evidence = { scraped: at, seeds: 0 };
  expect(seedCount(row)).toBe(484);
  row.evidence = { scraped: at, seeds: 397 };
  expect(seedCount(row)).toBe(397);
  expect(isPreview(row)).toBe(false);
  expect(streamFit(row).power).toBe(0);
  row.seeds = null;
  row.reports = [];
  row.evidence = { scraped: at, seeds: 0 };
  expect(seedCount(row)).toBe(0);
  row.evidence = { live: { at, peers: 3, seeds: 0 } };
  expect(seedCount(row)).toBeNull();
  expect(streamFit(row).label).toBe('Partial peers only');
});

test('independent clocks preserve measured speed and drop expired connections', () => {
  const at = Date.now(),
    row = release(0);
  const estimate = streamRank(row)!;
  const live = { at, peers: 2, seeds: 1, rate: 20000000, bytes: 20000000, millis: 1000 };
  row.evidence = mergeEvidence({ live }, { scraped: at, seeds: 7 }, at + 181000);
  expect(row.evidence?.live?.peers).toBe(0);
  expect(streamFit(row).label).toBe('Keeping up');
  expect(streamRank(row)).toBeGreaterThan(estimate);
  row.evidence = mergeEvidence(
    row.evidence,
    { live: { at: at + 250000, peers: 2, seeds: 1 } },
    at + 301000
  );
  expect(row.evidence?.live?.rate).toBeUndefined();
  expect(streamFit(row).label).toBe('Reachable');
  expect(seedCount(row)).toBe(484);
});

test('500 releases use nine serialized refreshes, with visible rows first and bounded discovery', async () => {
  const rows = Array.from({ length: 500 }, (_, i) => release(i));
  const batches: string[][] = [],
    probes: string[][] = [];
  let index = 0;
  const oldFetch = globalThis.fetch;
  const oldWindow = globalThis.window;
  Object.defineProperty(globalThis, 'window', { value: globalThis, configurable: true });
  let pending = 0,
    peak = 0;
  globalThis.fetch = async (url, options) => {
    const { ids } = JSON.parse(String(options?.body));
    if (url === '/api/peers') {
      probes.push(ids);
      return Response.json([]);
    }
    if (url !== '/api/swarms') throw Error('unexpected lookup');
    batches.push(ids);
    peak = Math.max(peak, ++pending);
    await new Promise((resolve) => setTimeout(resolve, 10));
    pending--;
    return Response.json(
      ids.map((id: string) => ({ id, evidence: { seeds: 50, scraped: Date.now() } }))
    );
  };
  const errors: string[] = [];
  const d = createDiscovery({
    screen: () => ({
      rows,
      selected: rows[index].id,
      visible: ['411', '412'],
      candidates: [rows[index], ...rows.slice(0, 3).filter((r) => r.id !== rows[index].id)],
      audioFilter: false,
      peerFilter: false,
      scanning: true
    }),
    details: () => {},
    peers: () => {},
    progress: () => {},
    failed: (msg) => errors.push(msg),
    swarms: (data) => {
      for (const r of data) rows[Number(r.id)].evidence = r.evidence;
    }
  });
  try {
    d.wake();
    for (let i = 1; i <= 6; i++) {
      await new Promise((resolve) => setTimeout(resolve, 80));
      index = i;
      d.wake();
    }
    expect(probes).toHaveLength(0);
    await expect.poll(() => rows.filter((r) => r.evidence).length, { timeout: 6000 }).toBe(500);
    expect(errors).toEqual([]);
    expect(peak).toBe(1);
    expect(batches).toHaveLength(9);
    expect(batches[0].slice(1, 3)).toEqual(['411', '412']);
    expect(new Set(batches.flat()).size).toBe(500);
    expect(probes).toEqual([['6', '0', '1', '2']]);
  } finally {
    d.pause();
    globalThis.fetch = oldFetch;
    Object.defineProperty(globalThis, 'window', { value: oldWindow, configurable: true });
  }
});
