import { hasLocal, isPreview, seedCount, streamFit, streamRank, trackerSeeds } from './streamFit';
export { seedCount } from './streamFit';
import { language, type Prefs, type Release } from './types';

export const sortNames = {
  rank: 'Best match',
  stream: 'Stream',
  quality: 'Resolution',
  size: 'Size',
  seeds: 'Swarm',
  audio: 'Audio',
  subs: 'Subtitles',
  name: 'Release',
  encode: 'Codec'
};
export type SortKey = keyof typeof sortNames;
export type Order = { key: SortKey; desc: boolean };
export const initialOrder: Order = { key: 'rank', desc: true };
export const filterGroups = {
  audio: ['kind', 'audioLang', 'studio', 'variant'],
  quality: ['quality', 'encode', 'range'],
  size: [],
  subs: ['subLang', 'subType', 'subFormat'],
  seeds: ['activity'],
  source: ['format', 'tracker', 'confidence']
} as const;
export type Group = keyof typeof filterGroups;
export type Facet = (typeof filterGroups)[Group][number];
export const groupNames: Record<Group, string> = {
  audio: 'Audio',
  quality: 'Video',
  size: 'Size',
  subs: 'Subtitles',
  seeds: 'Swarm',
  source: 'Source'
};
export const facetNames: Record<Facet, string> = {
  kind: 'Audio type',
  audioLang: 'Audio language',
  studio: 'Studio',
  variant: 'Voice-over',
  quality: 'Resolution',
  encode: 'Codec',
  range: 'Dynamic range',
  subLang: 'Subtitle language',
  subType: 'Subtitle type',
  subFormat: 'Subtitle format',
  activity: 'Availability',
  format: 'Source format',
  tracker: 'Indexer',
  confidence: 'Track evidence'
};
export type Limit = 'minGiB' | 'maxGiB' | 'minSeeds' | 'maxSeeds';
export type Filters = Partial<Record<Facet, string[]> & Record<Limit, number>>;
export const unknown = 'Unknown';
export const groups = Object.keys(filterGroups) as Group[];
export const facets = Object.keys(facetNames) as Facet[];
export const sortKeys = Object.keys(sortNames) as SortKey[];
const singleton = (v?: string) => (v ? [v] : []);
export const unique = (list: (string | undefined)[]) => [
  ...new Set(list.filter((v): v is string => !!v))
];

// Keep the initial search score in sync when a release page or a file
// inspection replaces a title's track hints. Reapplying is idempotent.
export function trackPreferences(row: Release, prefs: Prefs): Release {
  const audio = language(prefs.audio);
  const sub = language(prefs.sub);
  const reasons = [...row.reasons];
  let score = row.score;
  const set = (key: string, value: number, found: boolean) => {
    const index = reasons.indexOf(key);
    if (found && index < 0) {
      score += value;
      reasons.unshift(key);
    } else if (!found && index >= 0) {
      score -= value;
      reasons.splice(index, 1);
    }
  };
  if (prefs.audio) set('Preferred language listed', 1000, values(row, 'audioLang').includes(audio));
  if (prefs.sub && prefs.sub !== 'off')
    set('Preferred subtitles', 160, values(row, 'subLang').includes(sub));
  if (reasons.length > 1 && reasons.includes('Limited release metadata'))
    reasons.splice(reasons.indexOf('Limited release metadata'), 1);
  if (!reasons.length) reasons.push('Limited release metadata');
  return { ...row, score, reasons };
}
function languageOrder(langs: string[]) {
  // Avoid hiding a Russian track behind "+13" on international discs.
  if (langs.length > 2 && langs.includes('RUS'))
    return ['RUS', ...langs.filter((v) => v !== 'RUS')];
  return langs;
}
export function audioSummary(r: Release) {
  const values = languageOrder(unique(r.audio?.map((a) => a.lang) || r.languages || []));
  if (!values.length) return r.multi ? 'MULTI' : r.audio?.[0]?.kind || '—';
  return values.length > 2 ? values[0] + ' +' + (values.length - 1) : values.join(' ');
}
export function subSummary(r: Release) {
  if (r.noSubs) return 'None';
  const values = languageOrder(unique(r.subs?.map((a) => a.lang) || []));
  if (!values.length) return r.subs?.[0]?.format || (r.subs?.length ? 'Yes' : '—');
  return values.length > 2 ? values[0] + ' +' + (values.length - 1) : values.join(' ');
}
function multi(r: Release) {
  return r.multi || (r.audio?.length || 0) > 1;
}
export function values(r: Release, key: Facet): string[] {
  switch (key) {
    case 'kind':
      return unique([...(r.audio || []).map((a) => a.kind), multi(r) ? 'Multi-audio' : undefined]);
    case 'audioLang':
      return unique(r.audio?.map((a) => a.lang) || r.languages || []);
    case 'studio':
      return unique(r.audio?.map((a) => a.studio) || []);
    case 'variant':
      return unique(r.audio?.map((a) => a.variant) || []);
    case 'quality':
    case 'encode':
    case 'format':
      return singleton(r[key]);
    case 'range':
      return r.range || [];
    case 'subLang':
      if (r.noSubs || (r.inspected && !r.subs?.length)) return ['None'];
      return unique(r.subs?.map((s) => s.lang) || []);
    case 'subType':
      return unique(r.subs?.flatMap((s) => s.types || []) || []);
    case 'subFormat':
      return unique(r.subs?.map((s) => s.format) || []);
    case 'tracker':
      return r.trackers;
    case 'confidence':
      return [
        r.inspected
          ? 'Inspected'
          : r.headerBytes
            ? 'File header'
            : r.from === 'Torrent files'
              ? 'Torrent files'
              : r.from
                ? 'Release page'
                : 'Listed'
      ];
    case 'activity': {
      const n = seedCount(r);
      const state = [n == null ? unknown : n === 0 ? 'Zero reported' : 'Seeded'];
      if (isPreview(r) && n != null && !hasLocal(r) && !r.evidence?.live?.peers)
        state.push('Reported only');
      if (hasLocal(r) || r.evidence?.live) state.push(streamFit(r).label);
      if (r.evidence?.playback) state.push('Played here');
      const live = r.evidence?.live;
      if (live?.peers || r.evidence?.peers) state.push('Peers seen');
      if (live?.millis) state.push('Speed tested');
      if (trackerSeeds(r) != null) state.push('Tracker checked');
      return unique(state);
    }
  }
}

export function facetOptions(rows: Release[], key: Facet, selected: string[]) {
  const set = new Set(selected);
  for (const row of rows) {
    for (const v of values(row, key)) set.add(v);
  }
  set.delete(unknown);
  const items = [...set].sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
  if (key === 'quality') items.reverse();
  if (!['tracker', 'confidence'].includes(key)) items.push(unknown);
  return items;
}

function match(selected: string[] | undefined, v?: string) {
  return !selected?.length || selected.includes(v || unknown);
}
function anyMatch(selected: string[] | undefined, items: string[]) {
  return (
    !selected?.length ||
    (items.length ? items.some((v) => selected.includes(v)) : selected.includes(unknown))
  );
}
function between(n: number | null, min?: number, max?: number) {
  if (min == null && max == null) return true;
  return n != null && (min == null || n >= min) && (max == null || n <= max);
}
export function matchesRelease(r: Release, f: Filters, terms: string[], edition: string) {
  if (edition && r.edition !== edition) return false;
  if (
    !between(r.size > 0 ? r.size / 2 ** 30 : null, f.minGiB, f.maxGiB) ||
    !between(seedCount(r), f.minSeeds, f.maxSeeds)
  )
    return false;
  if (
    !match(f.quality, r.quality) ||
    !match(f.encode, r.encode) ||
    !match(f.format, r.format) ||
    !anyMatch(f.range, r.range || []) ||
    !anyMatch(f.tracker, r.trackers)
  )
    return false;
  if (f.activity && !anyMatch(f.activity, values(r, 'activity'))) return false;
  if (f.confidence && !anyMatch(f.confidence, values(r, 'confidence'))) return false;
  // Different filters on the same kind of track must match the SAME track.
  if (f.audioLang || f.kind || f.studio || f.variant) {
    const audio = r.audio?.length
      ? r.audio
      : r.languages?.length
        ? r.languages.map((lang) => ({ lang, kind: '', studio: '', variant: '' }))
        : [{}];
    if (
      !audio.some(
        (a) =>
          (match(f.kind, a.kind) || (multi(r) && f.kind?.includes('Multi-audio'))) &&
          match(f.audioLang, a.lang) &&
          match(f.studio, a.studio) &&
          match(f.variant, a.variant)
      )
    )
      return false;
  }
  if (f.subLang || f.subType || f.subFormat) {
    const absent = r.noSubs || (r.inspected && !r.subs?.length);
    if (absent && (f.subType || f.subFormat)) return false;
    if (
      !(
        r.subs?.length ? r.subs : [{ lang: absent ? 'None' : undefined, format: '', types: [] }]
      ).some(
        (s) =>
          match(f.subLang, s.lang) &&
          match(f.subFormat, s.format) &&
          anyMatch(f.subType, s.types || [])
      )
    )
      return false;
  }
  if (!terms.length) return true;
  const text = [r.name, r.edition, ...facets.flatMap((k) => values(r, k))].join(' ').toLowerCase();
  return terms.every((q) => text.includes(q));
}

export function groupValue(group: Group, filters: Filters) {
  const labels = filterGroups[group].flatMap((k) => filters[k] || []);
  if (group === 'size' || group === 'seeds') {
    const [min, max] =
      group === 'size' ? [filters.minGiB, filters.maxGiB] : [filters.minSeeds, filters.maxSeeds];
    if (min != null || max != null)
      labels.unshift(
        (min == null ? '≤ ' + max : max == null ? min + '+' : min + '–' + max) +
          (group === 'size' ? ' GiB' : '')
      );
  }
  return labels.join(' · ');
}

type SortValue = number | string | undefined;
function sortValue(row: Release, key: SortKey, prefs: Prefs): SortValue {
  switch (key) {
    case 'quality':
      return parseInt(row.quality) || undefined;
    case 'seeds':
      return seedCount(row) ?? undefined;
    case 'size':
      return row.size || undefined;
    case 'rank':
      return row.score;
    case 'stream':
      return streamRank(row);
    case 'name':
    case 'encode':
      return row[key] || undefined;
    case 'audio': {
      if (!row.audio?.length && !row.multi) return;
      const tracks = row.audio || [];
      const lang = language(prefs.audio);
      const studio = prefs.dub?.trim().toLowerCase();
      return (
        (studio && tracks.some((a) => a.studio?.toLowerCase().includes(studio)) ? 1000 : 0) +
        (tracks.some((a) => a.lang === lang) ? 100 : 0) +
        (tracks.some((a) => a.kind === 'Original') ? 10 : 0) +
        (tracks.some((a) => a.kind === 'Dub') ? 5 : 0) +
        Math.min(4, tracks.length)
      );
    }
    case 'subs': {
      if (!row.subs?.length) return;
      const lang = language(prefs.sub);
      return (row.subs.some((s) => s.lang === lang) ? 100 : 0) + Math.min(99, row.subs.length);
    }
  }
}

export function compareReleases(orders: Order[], prefs: Prefs) {
  return (a: Release, b: Release) => {
    for (const { key, desc } of orders) {
      const x = sortValue(a, key, prefs),
        y = sortValue(b, key, prefs);
      if (x == null && y == null) continue;
      if (x == null || y == null) return x == null ? 1 : -1;
      const d =
        typeof x === 'number' && typeof y === 'number'
          ? x - y
          : String(x).localeCompare(String(y), undefined, { numeric: true });
      if (d) return desc ? -d : d;
    }
    return b.score - a.score || a.name.localeCompare(b.name) || a.id.localeCompare(b.id);
  };
}

export function loadPreset() {
  const filters: Filters = {};
  let orders = [initialOrder];
  try {
    const saved = JSON.parse(localStorage.getItem('takt.sources.v1') || 'null');
    for (const key of facets) {
      const vs = saved?.filters?.[key];
      if (Array.isArray(vs) && vs.length && vs.every((v) => typeof v === 'string'))
        filters[key] = vs;
    }
    for (const k of ['minGiB', 'maxGiB', 'minSeeds', 'maxSeeds'] as const) {
      const v = saved?.filters?.[k];
      if (typeof v === 'number' && Number.isFinite(v) && v >= 0) filters[k] = v;
    }
    if (
      Array.isArray(saved?.orders) &&
      saved.orders.length &&
      saved.orders.every((o: Order) => o && sortKeys.includes(o.key) && typeof o.desc === 'boolean')
    )
      orders = saved.orders.slice(0, 2);
  } catch {}
  return { filters, orders };
}
