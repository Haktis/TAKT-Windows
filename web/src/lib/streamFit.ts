import type { Release } from './types';

export function reportedSeeds(row: Release) {
  // Several indexers may describe the same hash. They see overlapping
  // swarms, so never add their reports together.
  let count = row.seeds;
  for (const report of row.reports || []) {
    if (report.seeds != null && (count == null || report.seeds > count)) count = report.seeds;
  }
  return count;
}

// Both sources report population. Neither is a local connection count.
// One empty tracker cannot rule out peers known to another indexer.
export function trackerSeeds(row: Release) {
  const e = row.evidence;
  const scraped = e?.seeds,
    announced = e?.live?.trackerSeeds;
  if (scraped == null) return announced;
  if (announced == null) return scraped;
  return Math.max(scraped, announced);
}

export function isPreview(row: Release) {
  const n = trackerSeeds(row);
  return n == null || (n === 0 && !!reportedSeeds(row));
}

export function hasLocal(row: Release) {
  return !!(row.evidence?.playback || row.evidence?.peers);
}

export function counted(count: number, label: string) {
  return count + ' ' + label + (count === 1 ? '' : 's');
}

export function seedCount(row: Release) {
  return isPreview(row) ? reportedSeeds(row) : (trackerSeeds(row) ?? null);
}

export function requirement(row: Release) {
  const played = row.evidence?.playback;
  const video = played?.videoSize || row.evidence?.live?.videoSize;
  const bytes = video || row.size;
  if (!bytes || bytes < 0 || (row.episode && !video)) return;
  const runtime = played?.duration || row.duration;
  const duration = runtime || (row.episode ? 45 : 120) * 60;
  const average = (bytes * 8) / duration / 1e6;
  return { bytes, average, target: average * 1.25, duration, assumed: !runtime };
}

export function mbps(n: number) {
  return n.toFixed(n < 10 ? 1 : 0) + ' Mb/s';
}

export function streamFit(row: Release) {
  const { playback, live, peers: local = 0 } = row.evidence || {};
  if (playback) {
    const { playedMs, waitMs } = playback;
    // A short clip can fit in the startup buffer. Give a longer clean
    // viewing window more weight without inventing a network speed.
    const stalled = waitMs >= 1000 && waitMs / (playedMs + waitMs) >= 0.05;
    const smooth = playedMs >= 10000 && waitMs < 1000;
    const confidence = Math.min(1, playedMs / 60000);
    return {
      power: stalled ? 0.15 : smooth ? 0.82 + 0.18 * confidence : 0.5,
      label: stalled ? 'Playback stalled' : smooth ? 'Played smoothly' : 'Played here',
      weak: stalled,
      rank: stalled ? 0.1 : smooth ? 1.3 + confidence * 0.5 : 0.7
    };
  }
  const need = requirement(row);
  const n = live?.seeds;
  const peers = live?.peers || 0;
  if (live?.millis && need && (live.bytes || !local)) {
    // Measured payload overrides the connection heuristic. A single
    // fast sender can beat a large swarm of stalled peers.
    const ratio = ((live.rate || 0) * 8) / 1e6 / need.target;
    return {
      power: Math.min(1, Math.pow(ratio / 1.15, 1.55)),
      label: ratio >= 1 ? 'Keeping up' : ratio >= 0.8 ? 'Little margin' : 'Too slow',
      weak: ratio < 0.8,
      rank:
        ratio >= 1 ? 1 + Math.min(0.3, (ratio - 1) / 3) : ratio < 0.8 ? ratio * 0.12 : ratio * 0.65
    };
  }
  if (local) {
    // A streaming engine may only connect to a handful of fast peers.
    // This is a useful connection signal, not a test of their capacity.
    const power = 0.24 + 0.24 * Math.min(1, local / 12);
    return { power, label: 'Connected locally', weak: false, rank: power };
  }
  if (!peers) {
    return {
      power: 0,
      label: live ? 'Probe inconclusive' : 'Unchecked',
      weak: false,
      rank: undefined
    };
  }
  // Estimate only. Use complete seeds as the primary signal and give
  // partial peers limited credit. Do not invent a transfer speed.
  // A seed seen briefly is weaker evidence than several seeds available
  // at once. This estimate only drives the local trace and stream order.
  const peak = live?.peakSeeds ?? n ?? 0;
  const available =
    peak + Math.max(0, (n || 0) - peak) * 0.35 + Math.max(0, peers - (n || 0)) * 0.15;
  const difficulty = 3 + (need ? need.target / 5 : 6);
  const ratio = available / (available + difficulty);
  const strength = ratio * ratio * (3 - 2 * ratio);
  return {
    power: strength < 0.065 ? 0 : strength,
    label: n ? 'Reachable' : 'Partial peers only',
    weak: false,
    rank: 0.22 + strength * 0.6
  };
}

// A modest tie-breaker for untested releases. Never light a trace or
// claim a transfer rate from population alone.
export function streamRank(row: Release) {
  const measured = streamFit(row).rank;
  if (measured != null) return measured;
  const n = seedCount(row);
  if (n == null) return;
  const cost = requirement(row)?.target ?? 30;
  return (0.2 * n) / (n + 5 + cost);
}

export function playbackSummary(r: Release) {
  const p = r.evidence?.playback;
  if (!p) return '';
  const played =
    p.playedMs < 60000
      ? Math.floor(p.playedMs / 1000) + ' s'
      : (p.playedMs / 60000).toFixed(1) + ' min';
  return (
    played +
    ' played · ' +
    (p.waitMs ? (p.waitMs / 1000).toFixed(1) + ' s rebuffering' : '0 stalls')
  );
}

export function engineSummary(r: Release) {
  const e = r.evidence;
  if (!e?.peers) return '';
  return (
    counted(e.peers, 'peer') +
    ' in TorrServer' +
    (e.engineSeeds ? ' · ' + counted(e.engineSeeds, 'full seed') : '')
  );
}
