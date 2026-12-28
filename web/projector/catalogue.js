// Stable identities keep history entries for two episodes of one work distinct.
const identities = new Map();
const pages = ['movie', 'series', 'anime'].map((kind) => ({ kind, page: 0 }));
function refreshGlass() {
  lastWindow = '';
  wordKey = '';
  rack.rev++;
  adjust.rev++;
  popular.rev++;
  if (ready) {
    setButtons();
    wake();
  }
}
function historyDate(item) {
  if (!item?.updated) return '';
  const d = new Date(item.updated);
  return [d.getFullYear(), z2(d.getMonth() + 1), z2(d.getDate())].join('-');
}
function filmSlot(title, history, query) {
  const key = history
    ? 'history:' + history.key
    : query
      ? 'direct:' + query
      : title.kind + ':' + (title.id || title.name);
  let id = identities.get(key);
  if (!id) {
    id = films.length;
    identities.set(key, id);
    films.push({ title, query, chapters: [], season: title.season ?? 1 });
    episodes[id] = 0;
  }
  const f = films[id];
  f.history = history;
  f.title = { ...f.title, ...title };
  const t = f.title;
  const seconds = Math.floor(history?.duration || runtimeSeconds(t.runtime));
  const audio = history?.audio;
  const format = [audio?.lang, audio?.codec].filter(Boolean).join(' ').toUpperCase();
  const bytes = history?.file?.length;
  f.name = (t.name || query || 'TAKT').toUpperCase();
  f.size = bytes ? (bytes / 1073741824).toFixed(1) + ' GiB' : '';
  f.audio = format;
  f.position = Math.floor(history?.position || 0);
  f.duration = seconds;
  genres[id] = t.genres?.[0]?.toUpperCase();
  return id;
}
function filmAspect(id) {
  return option.picture === 1 && films[id].aspect ? films[id].aspect : 16 / 9;
}
function runtimeSeconds(value) {
  const h = Number(value?.match(/(\d+)\s*h/i)?.[1]) || 0;
  const m = Number(value?.match(/(\d+)\s*m/i)?.[1]) || 0;
  return h * 3600 + m * 60;
}
function filmInfo(id) {
  if (!id) {
    const p = pages[reelIndex()];
    return p.busy ? '•••' : p.error ? 'CATALOGUE   /   OFFLINE' : '00';
  }
  const t = films[id].title;
  return (
    [t.year, genres[id], t.runtime?.toUpperCase()].filter(Boolean).join('   /   ') ||
    t.kind.toUpperCase()
  );
}
function requestTitle(id) {
  const f = films[id],
    ep = f.chapters[episodes[id] - 1];
  if (f.query) return { id: '', name: '', kind: '' };
  return ep
    ? {
        ...f.title,
        season: ep.season,
        episode: ep.number,
        episodeName: ep.name,
        count: f.chapters.length
      }
    : f.title;
}
async function loadHistory(reset = false) {
  const list = await get('history');
  const ids = (list || []).map((v) => filmSlot(v.title, v));
  sequences[2] = ids;
  const seen = new Set();
  sequences[0] = ids.filter((id) => {
    const f = films[id],
      key = f.title.kind === 'local' || !f.title.id ? f.history.key : f.title.id;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
  if (reset && !rack.on && arrangement !== 1) {
    journeys[0] = journeys[2] = target = pos = vel = 0;
    showId = active();
  }
  refreshGlass();
}
function saveMarks() {
  try {
    sessionStorage.setItem(
      'takt.picks',
      JSON.stringify(popular.saved.map((id) => requestTitle(id)))
    );
  } catch {}
}
function readMarks() {
  try {
    for (const t of JSON.parse(sessionStorage.getItem('takt.picks') || '[]')) {
      if (!t?.id || !t.name) continue;
      popular.saved.push(filmSlot(t));
    }
  } catch {}
}
function loadPopular() {
  for (let i = 0; i < 3; i++) if (!pages[i].page) fetchPage(i);
}
// Only an advance by the viewer can extend a reel. A backwards wrap
// stays on the last loaded frame, even when the projector keeps ticking.
function advanceCatalogue(next) {
  if (!inPopular() || adjust.on) return;
  const i = reelIndex(),
    n = reels[i].length,
    from = Math.round(target),
    to = Math.round(next);
  if (!n || from < 0 || to <= from) return;
  const remaining = n - mod(to, n);
  if (remaining <= cut(Math.floor(n / 2), 1, 4)) fetchPage(i);
}
async function fetchPage(i) {
  const p = pages[i],
    list = reels[i],
    lang = option.language;
  if (p.busy || p.end) return;
  p.busy = true;
  p.error = '';
  try {
    const rows = await get('catalog', { kind: p.kind, page: String(p.page + 1) });
    if (lang !== option.language) return;
    const start = list.length;
    for (const t of rows || []) {
      const id = filmSlot(t);
      if (!list.includes(id)) list.push(id);
    }
    p.end = start === list.length;
    p.page++;
  } catch (e) {
    p.error = e.message;
  } finally {
    p.busy = false;
    refreshGlass();
    if (lang !== option.language && arrangement === 1) fetchPage(i);
  }
}
let detailTimer,
  detailKey = '';
function followFilm() {
  const id = active(),
    f = films[id];
  const key = id + '/' + option.language;
  if (key === detailKey) return;
  clearTimeout(detailTimer);
  detailKey = key;
  if (!id || !f.title.id || f.title.kind === 'local' || f.query) return;
  if (f.history && f.title.tagline) return;
  detailTimer = setTimeout(() => enrichFilm(id, f.season), 300);
}
const taglines = new Map();
async function fetchTagline(f, id, lang) {
  const kind = f.title.kind;
  const key = [kind, id, lang].join('/');
  if (!taglines.has(key))
    taglines.set(
      key,
      get('tagline', { kind, id })
        .then((data) => data.tagline)
        .catch(() => '')
    );
  const line = await taglines.get(key);
  if (!line || lang !== option.language) return;
  for (const other of films) if (other?.title?.id === f.title.id) other.title.tagline = line;
  if (!finder.hidden && films[searchID] === f) drawPreview();
  refreshGlass();
}
async function enrichFilm(id, season, fromEnd = false) {
  const f = films[id],
    t = f.title,
    lang = option.language;
  if (f.busy || f.loaded === lang + '/' + season) return;
  f.busy = true;
  try {
    const d = await get('detail', { id: t.id, kind: t.kind, season: String(season) });
    if (option.language !== lang || !d.title?.name) return;
    const updated = { ...t, ...d.title };
    filmSlot(updated, f.history);
    if (!updated.tagline && d.tmdb) void fetchTagline(f, d.tmdb, lang);
    f.seasons = (d.seasons || []).sort((a, b) => (a || 9999) - (b || 9999));
    const selected = f.seasons.includes(season) ? season : (f.seasons[0] ?? season);
    f.season = selected;
    if (!f.history) {
      f.chapters = (d.episodes || [])
        .filter((ep) => ep.season === selected)
        .sort((a, b) => a.number - b.number);
      if (f.chapters.length) {
        episodes[id] = fromEnd
          ? f.chapters.length
          : Math.max(1, 1 + f.chapters.findIndex((ep) => ep.number === t.episode));
      } else if (selected !== season) {
        setTimeout(() => enrichFilm(id, selected), 0);
      }
    }
    f.loaded = lang + '/' + season;
    refreshGlass();
  } catch {
    /* The list record is usable when detail lookup is unavailable. */
  } finally {
    f.busy = false;
    if (!finder.hidden && searchID === id) drawPreview();
  }
}
function shiftSeason(id, dir) {
  const f = films[id],
    season = f.seasons[f.seasons.indexOf(f.season) + dir];
  if (season != null) enrichFilm(id, season, dir < 0);
}
function resumeFilm() {
  const id = slotAt(target),
    v = films[id].history;
  if (!v) {
    if (id) enterPlane();
    else showFinder();
    return;
  }
  const next = !!(v.finished && v.files?.length);
  openSession({ history: v.key, next, restart: v.finished && !next });
}

// A search or saved pick may refer to a series outside the loaded chart.
function focusTitle(id, lane) {
  if (!reels[lane].includes(id)) reels[lane].push(id);
  if (slot !== 1) visit(1);
  if (reelIndex() !== lane) shiftReel(lane - reelIndex());
  const index = reels[lane].indexOf(id);
  if (arrangement === 1) windTo(index);
  else selectNewAt = index;
  refreshGlass();
}
