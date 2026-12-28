import { post } from './api';
import {
  toError,
  type Evidence,
  type Availability,
  type Release,
  type Listing,
  type PeerSample,
  type AudioHint,
  type SubHint
} from './types';

export type PeerResult = { id: string; sample?: PeerSample; fileHints?: Listing };
export type CheckMode = 'speed' | 'resolve' | 'header' | 'deep';

const ttl = { live: 180000, speed: 300000, engine: 120000, tracker: 300000, playback: 15 * 60000 };

export function expiresAt(e?: Evidence | null) {
  if (!e) return Infinity;
  return Math.min(
    (e.live?.at || Infinity) + ttl.live,
    (e.live?.testedAt || Infinity) + ttl.speed,
    (e.seen || Infinity) + ttl.engine,
    (e.scraped || Infinity) + ttl.tracker,
    (e.playback?.at || Infinity) + ttl.playback
  );
}

// Search batches, viewport polls and peer checks can finish out of order.
// Each observation has its own clock. A fresh public probe must never evict
// playback or extend the lifetime of an old TorrServer peer count.
export function mergeEvidence(
  prior?: Evidence | null,
  next?: Evidence | null,
  now = Date.now()
): Evidence | null {
  if (!prior && !next) return null;
  const live = (prior?.live?.at || 0) > (next?.live?.at || 0) ? prior?.live : next?.live;
  const playback =
    (prior?.playback?.at || 0) > (next?.playback?.at || 0) ? prior?.playback : next?.playback;
  const engine = (prior?.seen || 0) > (next?.seen || 0) ? prior : next;
  const tracker = (prior?.scraped || 0) > (next?.scraped || 0) ? prior : next;
  const fileHints = prior?.fileHints?.headerBytes
    ? prior.fileHints
    : next?.fileHints || prior?.fileHints;
  const out: Evidence = {};
  if (fileHints) out.fileHints = fileHints;
  if (live?.at && now - live.at < ttl.live) {
    const { testedAt, rate, bytes, millis, senders, representative, ...discovery } = live;
    out.live = millis ? discovery : live;
  }
  const testTime = (p?: PeerSample) => (p?.millis ? p.testedAt || p.at : 0);
  const test = testTime(prior?.live) > testTime(next?.live) ? prior?.live : next?.live;
  if (test?.millis && now - testTime(test) < ttl.speed) {
    const { rate, bytes, millis, senders, representative } = test;
    out.live = {
      ...(out.live || { at: 0, peers: 0, seeds: 0, videoSize: test.videoSize }),
      testedAt: testTime(test),
      representative,
      rate,
      bytes,
      millis,
      senders
    };
  }
  if (playback && now - playback.at < ttl.playback) out.playback = playback;
  if (engine && (engine.seen ? now - engine.seen < ttl.engine : engine.peers || engine.metadata)) {
    out.seen = engine.seen;
    out.peers = engine.peers;
    out.engineSeeds = engine.engineSeeds;
    out.metadata = engine.metadata;
  }
  if (tracker && (tracker.scraped ? now - tracker.scraped < ttl.tracker : tracker.seeds != null)) {
    out.scraped = tracker.scraped;
    out.seeds = tracker.seeds;
    out.leechers = tracker.leechers;
    out.result = tracker.result;
  }
  return Object.keys(out).length ? out : null;
}

type Screen = {
  rows: Release[];
  selected?: string;
  visible: string[];
  candidates: Release[];
  audioFilter: boolean;
  peerFilter: boolean;
  scanning: boolean;
};
type Host = {
  screen: () => Screen;
  details: (id: string, info: Listing) => void;
  swarms: (data: Availability[]) => void;
  peers: (data: PeerResult[]) => void;
  progress: (pages: string[], swarm: string[]) => void;
  failed: (message: string) => void;
};

function labeled(tracks?: { lang?: string }[]) {
  return !!tracks?.some((t) => t.lang);
}

// A more detailed source can supply a codec or a role without naming any
// languages. Never lose an existing language to an empty field or "MULTI".
function audioTracks(row: Release, incoming?: AudioHint[]) {
  if (!incoming?.length || (!labeled(incoming) && (labeled(row.audio) || row.languages?.length)))
    return row.audio;
  return incoming.map((track) => {
    if (!track.lang || incoming.filter((t) => t.lang === track.lang).length !== 1) return track;
    const matches = row.audio?.filter((t) => t.lang === track.lang && !t.inferred);
    if (matches?.length !== 1) return track;
    const prior = matches[0];
    if (prior.kind && track.kind && prior.kind !== track.kind) return track;
    return {
      ...track,
      kind: track.kind || prior.kind,
      studio: track.studio || prior.studio,
      variant: track.variant || prior.variant
    };
  });
}
function appendSub(subs: SubHint[], track: SubHint) {
  if (
    !subs.some(
      (s) =>
        s.lang === track.lang &&
        s.format === track.format &&
        (s.types || []).join() === (track.types || []).join()
    )
  )
    subs.push(track);
}

export function withListing(r: Release, v?: Listing): Release {
  if (!v || r.inspected) return r;
  const audio = audioTracks(r, v.audio);
  const subs = v.subs?.length && (labeled(v.subs) || !labeled(r.subs)) ? v.subs : r.subs;
  return {
    ...r,
    sampleable: r.sampleable || v.sampleable,
    from: v.from || r.from,
    duration: v.duration || r.duration,
    encode: r.encode || v.codec || '',
    languages: labeled(audio) ? undefined : r.languages,
    audio,
    subs: v.noSubs ? undefined : subs,
    noSubs: v.noSubs || (r.noSubs && !subs?.length),
    multi: v.multi || r.multi
  };
}

// A file list may name sidecars or add missing languages. Only a
// complete header can replace the listing's embedded stream list.
export function withFileHints(r: Release): Release {
  const file = r.evidence?.fileHints;
  if (!file || r.inspected) return r;
  if (!file.headerBytes) {
    const audio = labeled(r.audio) || r.languages?.length ? r.audio : audioTracks(r, file.audio);
    const subs = [...(r.subs || [])];
    for (const track of file.subs || []) {
      if ((!r.noSubs && !labeled(r.subs)) || track.types?.includes('External'))
        appendSub(subs, track);
    }
    const changed = audio !== r.audio || subs.length !== (r.subs?.length || 0);
    return {
      ...r,
      audio,
      subs,
      noSubs: r.noSubs && !subs.length,
      multi: r.multi || file.multi,
      from: r.from || (changed ? file.from : undefined)
    };
  }
  const updated = withListing(r, file);
  // Burned-in captions cannot show up as streams. External subtitles
  // can be listed separately even if the embedded stream list is empty.
  const subs = [...(updated.subs || [])];
  for (const track of r.subs || []) {
    if (track.types?.some((t) => t === 'Hardcoded' || t === 'External')) appendSub(subs, track);
  }
  return {
    ...updated,
    headerBytes: file.headerBytes,
    subs,
    noSubs: file.noSubs && !subs.length,
    multi: file.multi || (updated.audio?.length || 0) > 1,
    dimensions: file.dimensions || r.dimensions,
    quality: file.measuredQuality || r.quality,
    encode: file.codec || r.encode
  };
}

// A single, cancellable queue per Sources view. The highlighted row gets
// priority, followed by visible rows. Filtering must not starve the very
// rows whose language or peer evidence is still missing.
export function createDiscovery(host: Host) {
  let timer = 0,
    stopped = true;
  const completed = new Set<string>();
  const tried = new Map<string, number>();
  const pages = new Map<string, { id: string; ctrl: AbortController }>();
  const refreshed = new Map<string, number>();
  let swarm: AbortController | undefined;
  let focus: string | undefined,
    dwellUntil = 0;
  let scan: AbortController | undefined;
  let sampling: string[] = [];
  let pending: Promise<void> | undefined;
  let blocked = false,
    trackerBlocked = false;
  function report() {
    host.progress(
      [...pages.values()].map((v) => v.id),
      sampling
    );
  }
  function schedule(delay = 240) {
    if (timer || stopped) return;
    timer = window.setTimeout(next, delay);
  }
  async function detail(r: Release, key: string) {
    const provider = r.detail!;
    const ctrl = new AbortController();
    pages.set(provider, { id: r.id, ctrl });
    try {
      const data = await post<Listing>('release-info', { id: r.id }, ctrl.signal);
      if (!ctrl.signal.aborted) host.details(r.id, data);
    } catch {
      /* Missing details leave the original hints intact. */
    } finally {
      if (pages.get(provider)?.ctrl === ctrl) {
        pages.delete(provider);
        if (!ctrl.signal.aborted) completed.add(key);
        report();
        schedule();
      }
    }
  }
  async function refresh(ids: string[]) {
    const ctrl = new AbortController();
    swarm = ctrl;
    try {
      const updates = await post<Availability[]>('swarms', { ids }, ctrl.signal);
      if (ctrl.signal.aborted) return;
      for (const id of ids) refreshed.set(id, Date.now());
      for (const update of updates) if (update.evidence?.scraped) refreshed.delete(update.id);
      if (updates.length) host.swarms(updates);
    } catch (e) {
      if (!ctrl.signal.aborted) {
        trackerBlocked = true;
        host.failed(toError(e));
      }
    } finally {
      if (swarm === ctrl) {
        swarm = undefined;
        schedule();
      }
    }
  }
  async function discover(ids: string[]) {
    const ctrl = new AbortController();
    scan = ctrl;
    sampling = ids;
    try {
      const data = await post<PeerResult[] | null>('peers', { ids }, ctrl.signal);
      if (ctrl.signal.aborted) return;
      for (const id of ids) tried.set(id, Date.now());
      if (data?.length) host.peers(data);
    } catch (e) {
      if (!ctrl.signal.aborted) {
        blocked = true;
        host.failed(toError(e));
      }
    } finally {
      if (scan === ctrl) {
        scan = undefined;
        sampling = [];
        report();
        schedule();
      }
    }
  }
  function next() {
    timer = 0;
    if (stopped) return;
    const { rows, selected, visible, candidates, audioFilter, peerFilter, scanning } =
      host.screen();
    const viewport = new Set(visible);
    if (selected) viewport.add(selected);
    const ordered = rows
      .filter((r) => r.id === selected)
      .concat(rows.filter((r) => r.id !== selected && viewport.has(r.id)));
    // Keep broad searches bounded. New highlights and scrolled-in rows
    // are always eligible, even after the initial sample is complete.
    const extra = rows.filter((r) => !viewport.has(r.id));
    const details = ordered.concat(extra.slice(0, audioFilter || peerFilter ? 48 : 12));
    // Prefetch a few signed-in topics per viewport. Finishing a request
    // does not expand the account window.
    const accountWindow = details
      .filter(
        (r) =>
          r.detail === 'rutracker-web' &&
          r.id !== selected &&
          !r.inspected &&
          (audioFilter || viewport.has(r.id))
      )
      .slice(0, audioFilter ? 10 : 5);
    for (const r of details) {
      if (pages.size >= 4) break;
      if (r.inspected || !r.detail || pages.has(r.detail)) continue;
      const key = r.id + ':' + r.detail;
      if (completed.has(key)) continue;
      if (r.detail === 'rutracker-web' && r.id !== selected && !accountWindow.includes(r)) continue;
      if (
        !audioFilter &&
        !viewport.has(r.id) &&
        r.audio?.some((a) => a.lang) &&
        (r.noSubs || r.subs?.some((s) => s.lang))
      )
        continue;
      void detail(r, key);
    }
    if (scanning) {
      const now = Date.now();
      if (!swarm && !trackerBlocked) {
        const ids = ordered
          .concat(extra)
          .filter(
            (r) =>
              r.scrapable && !r.evidence?.scraped && now - (refreshed.get(r.id) || 0) >= ttl.tracker
          )
          .slice(0, 60)
          .map((r) => r.id);
        if (ids.length) void refresh(ids);
      }
      if (!scan && now < dwellUntil) schedule(dwellUntil - now);
      else if (!scan && !blocked && selected) {
        // Slice before excluding previously checked rows. Otherwise each
        // completed batch would pull three more releases into discovery.
        const ids = candidates
          .filter(
            (r) =>
              r.live &&
              r.sampleable &&
              !r.evidence?.playback &&
              !r.evidence?.peers &&
              !r.evidence?.live &&
              now - (tried.get(r.id) || 0) >= ttl.live
          )
          .map((r) => r.id);
        if (ids.length) pending = discover(ids);
      }
    }
    report();
  }
  function pausePeers() {
    swarm?.abort();
    swarm = undefined;
    scan?.abort();
    scan = undefined;
    sampling = [];
    blocked = false;
    trackerBlocked = false;
    report();
  }
  function pause() {
    stopped = true;
    clearTimeout(timer);
    timer = 0;
    for (const v of pages.values()) v.ctrl.abort();
    pages.clear();
    pausePeers();
  }
  return {
    async settled(id: string) {
      if (sampling.includes(id)) await pending;
    },
    wake() {
      const { selected } = host.screen();
      if (stopped || selected !== focus) {
        focus = selected;
        dwellUntil = Date.now() + 400;
      }
      stopped = false;
      schedule();
    },
    reset() {
      pause();
      completed.clear();
      tried.clear();
      refreshed.clear();
    },
    pause,
    pausePeers
  };
}
