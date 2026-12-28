export type Title = {
  id: string;
  kind: string;
  name: string;
  original?: string;
  originalLang?: string;
  searchName?: string;
  year?: string;
  poster?: string;
  backdrop?: string;
  tagline?: string;
  overview?: string;
  runtime?: string;
  genres?: string[];
  season?: number;
  episode?: number;
  episodeName?: string;
  count?: number;
};
export type Episode = { season: number; number: number; name: string };
export type Detail = { title: Title; seasons?: number[]; episodes?: Episode[] };
export type FileRow = {
  id: number;
  path: string;
  length: number;
  episode?: number;
  season?: number;
  extra?: boolean;
};
export type Track = {
  cue?: string;
  id: number;
  kind: string;
  lang?: string;
  name?: string;
  channels?: number;
  codec?: string;
  origin?: string;
  default?: boolean;
  forced?: boolean;
  attachment?: string;
};
export type Media = {
  cuesChecked?: boolean;
  measured?: boolean;
  pictureWidth?: number;
  pictureHeight?: number;
  fileId: number;
  width?: number;
  height?: number;
  aspect?: number;
  fps?: number;
  duration?: number;
  video?: string;
  tracks?: Track[];
  warning?: string;
};
export type Item = {
  key: string;
  title: Title;
  release: string;
  file: FileRow;
  files?: FileRow[];
  position: number;
  duration: number;
  finished: boolean;
  updated: number;
  audio?: Track;
  sub?: Track;
  subOff: boolean;
  controls: { scale: string; compressor: string; volume: number };
};
export type Session = {
  subProvider?: string;
  checking?: number;
  checked?: Record<number, Media>;
  id: string;
  state: string;
  revision: number;
  message: string;
  title: Title;
  release?: string;
  files?: FileRow[];
  probe?: Media;
  history?: string;
  position: number;
  duration: number;
  active: boolean;
  finished: boolean;
  peers?: number;
  engineSeeds?: number;
  buffer?: number;
  sources?: boolean;
  selected?: number;
};
export type SourceSearch = { title: Title; query?: string; cut?: string; auto?: boolean };
export type AudioHint = {
  inferred?: boolean;
  lang?: string;
  kind?: string;
  variant?: string;
  studio?: string;
};
export type SubHint = {
  lang?: string;
  format?: string;
  types?: string[];
};
export type TrackHints = {
  dimensions?: string;
  measuredQuality?: string;
  audio?: AudioHint[];
  subs?: SubHint[];
  multi?: boolean;
  inspected?: boolean;
};
export type PeerSample = {
  representative?: string;
  at: number;
  peers: number;
  seeds: number;
  peakSeeds?: number;
  candidates?: number;
  windowMs?: number;
  trackerSeeds?: number;
  testedAt?: number;
  metadata?: boolean;
  videoSize?: number;
  bytes?: number;
  senders?: number;
  millis?: number;
  rate?: number;
};
export type Listing = TrackHints & {
  headerBytes?: number;
  from?: string;
  duration?: number;
  noSubs?: boolean;
  codec?: string;
  sampleable?: boolean;
};
export type Evidence = {
  fileHints?: Listing;
  live?: PeerSample;
  peers?: number;
  engineSeeds?: number;
  playback?: {
    at: number;
    playedMs: number;
    waitMs: number;
    videoSize: number;
    duration?: number;
    startup?: { bytes: number; millis: number };
  };
  seen?: number;
  metadata?: boolean;
  scraped?: number;
  leechers?: number;
  seeds?: number;
  result?: 'unsupported' | 'unavailable' | 'count';
};
export type Availability = TrackHints & {
  id: string;
  evidence: Evidence | null;
};
export type Release = Listing & {
  live?: boolean;
  detail?: string;
  episode?: boolean;
  range?: string[];
  checkable?: boolean;
  scrapable?: boolean;
  reports?: { via?: string; tracker: string; seeds: number | null; peers?: number }[];
  evidence?: Evidence | null;
  id: string;
  edition?: string;
  caution?: string;
  name: string;
  trackers: string[];
  size: number;
  seeds: number | null;
  quality: string;
  encode: string;
  format: string;
  languages?: string[];
  reasons: string[];
  score: number;
};
export type Batch = {
  unavailable?: string[];
  done: number;
  total: number;
  failed: number;
  releases?: Release[];
  error?: string;
  tracker?: string;
};
export type Prefs = {
  design?: 'classic' | 'projector';
  uiScale?: number;
  uiMode?: '' | 'ballistic' | 'minimal';
  curvature?: number;
  phosphor?: string;
  audio: string;
  dub: string;
  sub: string;
  group: string;
  resolution: string;
  wide: boolean;
  packs: boolean;
  autoplay: boolean;
  language: string;
  compressor: string;
  scale: string;
  reduced: boolean;
};
export type RouteTest = { route: string; ms: number; issue?: string; at: number };
export type Indexer = {
  id: string;
  name: string;
  language: string;
  direct: boolean;
  proxy: boolean;
  automatic: boolean;
  route: string;
  download: string;
  last?: string;
  test?: RouteTest;
};
export type Network = {
  ruWeb?: 'connected' | 'disconnected';
  proxyJackett?: string;
  proxyOnline: boolean;
  engine: string;
  catalogue: string;
  subtitles: string;
  directIssue?: string;
  proxyIssue?: string;
};
export type Status = {
  network?: Network;
  catalog: string;
  engine: boolean;
  cache: number;
  target: number;
  mpv: boolean;
  probe: boolean;
  indexers: Indexer[] | null;
  jackett: string;
  jackettIssue: string;
  subProvider: string;
};
export type SubMatch = {
  ticket: string;
  id: number;
  name: string;
  lang: string;
  fps: number;
  hearing: boolean;
};
export type Open = {
  magnet?: string;
  history?: string;
  release?: string;
  title?: Title;
  inspect?: boolean;
  next?: boolean;
  restart?: boolean;
};
export type Act = {
  audioDelay?: number;
  subDelay?: number;
  trim?: boolean;
  op: string;
  file?: number;
  audio?: Track;
  sub?: Track;
  subOff?: boolean;
};
export const none: Title = { id: '', kind: '', name: '' };
export function pad(n = 0) {
  return String(n).padStart(2, '0');
}
export function stamp(n = 0) {
  const t = Math.max(0, Math.floor(n));
  return [Math.floor(t / 3600), Math.floor(t / 60) % 60, t % 60].map(pad).join(':');
}
export function episodic(t: Title | FileRow) {
  return t.episode ? (t.season != null ? 'S' + pad(t.season) : '') + 'E' + pad(t.episode) : '';
}
export function size(bytes: number) {
  if (!bytes) return '—';
  if (bytes < 1073741824) return Math.round(bytes / 1048576) + ' MiB';
  return (bytes / 1073741824).toFixed(1) + ' GiB';
}
export function trackName(t?: Track) {
  return [t?.lang?.toUpperCase(), t?.name || t?.codec?.toUpperCase()].filter(Boolean).join(' · ');
}
export function filename(s: string) {
  return s.split('/').pop() || s;
}
export function joined(parts: (string | undefined)[]) {
  return parts.filter(Boolean).join('   /   ');
}
export function titleMeta(t: Title) {
  return joined([
    t.year,
    t.runtime,
    t.kind === 'series' ? 'Series' : '',
    t.genres?.slice(0, 3).join(' · ')
  ]);
}
export function toError(e: unknown) {
  return e instanceof Error ? e.message : 'Unexpected response';
}
export function escapeInput(e: KeyboardEvent) {
  return e.defaultPrevented || e.metaKey || e.altKey || e.ctrlKey || e.isComposing;
}
export function inForm(e: KeyboardEvent) {
  return (e.target as HTMLElement)?.matches?.('input,textarea,select,[contenteditable=true]');
}
export function nativeButton(e: KeyboardEvent) {
  return (e.key === 'Enter' || e.key === ' ') && (e.target as HTMLElement)?.closest?.('button,a');
}
export function reveal(node: HTMLElement | undefined | null) {
  node?.querySelector('[data-current=true]')?.scrollIntoView({ block: 'nearest' });
}

export function language(code?: string) {
  const aliases: Record<string, string> = {
    ja: 'jpn',
    jp: 'jpn',
    jap: 'jpn',
    ru: 'rus',
    en: 'eng',
    de: 'deu',
    ger: 'deu',
    fr: 'fra',
    fre: 'fra',
    ko: 'kor',
    es: 'spa',
    it: 'ita',
    uk: 'ukr',
    zh: 'zho',
    chi: 'zho',
    pt: 'por'
  };
  const key = (code || 'und').toLowerCase().split('-')[0];
  return (aliases[key] || key).toUpperCase();
}
export function subtitleCodec(t: Track) {
  return (
    (
      {
        subrip: 'SRT',
        hdmv_pgs_subtitle: 'PGS',
        dvd_subtitle: 'VobSub',
        webvtt: 'VTT',
        dvb_subtitle: 'DVB'
      } as Record<string, string>
    )[t.codec || ''] ||
    t.codec?.toUpperCase() ||
    '—'
  );
}
