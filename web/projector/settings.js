// The same piece of ribbed glass moves from the top right of the projector
// to the bottom left of the calibration bench. No fourth navigation label.
const panels = ['PLAYBACK', 'SOURCES', 'SERVICES'];
const graduations = (lo, hi) =>
  Array.from({ length: 1 + (hi - lo) / 5 }, (_, i) => lo + i * 5 + '%');
const setDefs = {
  colour: ['PHOSPHOR'],
  uiScale: ['DPI SCALE', ...graduations(60, 110)],
  curvature: ['CURVATURE', ...graduations(25, 135)],
  uiMode: ['UI MODE', 'BALLISTIC', 'MINIMAL'],
  picture: ['PICTURE', 'FIT', 'TRIM', 'FILL'],
  compressor: ['COMPRESSOR', 'OFF', 'GENTLE', 'NIGHT'],
  language: ['TMDB', 'ENG', 'RUS'],
  autoplay: ['PLAY NEXT', 'OFF', 'ON'],
  motion: ['MOTION', 'FULL', 'REDUCED'],
  audio: ['AUDIO', ...prefLists[0]],
  sub: ['SUBTITLES', ...prefLists[1]],
  studio: ['DUB / STUDIO', 'ANY', 'ORIGINAL', 'DUB', 'VOICE-OVER', 'COMMENTARY'],
  group: ['RELEASE GROUP', 'ANY'],
  resolution: ['RESOLUTION', 'AUTO', '2160p', '1080p', '720p'],
  wide: ['ULTRAWIDE', 'OFF', 'ON'],
  packs: ['SEASON PACKS', 'OFF', 'ON'],
  video: ['PLAYER', 'MPV'],
  probe: ['INSPECTION', 'FFPROBE'],
  engine: ['ENGINE', 'TORRSERVER'],
  catalogue: ['CATALOGUE', '—'],
  captions: ['SUBTITLES', '—'],
  routes: ['NETWORK', 'ROUTES'],
  endpoint: ['PROXY', 'SET'],
  indexer: ['INDEXER', '—'],
  search: ['SEARCH', 'AUTO', 'DIRECT', 'PROXY', 'OFF'],
  download: ['DOWNLOAD', 'SAME', 'AUTO', 'DIRECT', 'PROXY'],
  posters: ['CATALOGUE', '—'],
  subroute: ['SUBTITLES', '—'],
  stream: ['PLAYBACK', '—']
};
const settingsBanks = [
  [
    ['colour', 'picture', 'compressor', 'uiScale'],
    ['language', 'autoplay', 'motion', 'curvature', 'uiMode']
  ],
  [
    ['audio', 'sub', 'studio'],
    ['resolution', 'wide', 'packs', 'group']
  ],
  [
    ['video', 'probe', 'engine'],
    ['catalogue', 'captions', 'routes']
  ],
  [
    ['indexer', 'search', 'download'],
    ['posters', 'subroute', 'stream']
  ]
];

const option = Object.fromEntries(Object.keys(setDefs).map((k) => [k, 0]));
Object.assign(option, { autoplay: 1, wide: 1, packs: 1, uiScale: 8, curvature: 15 });
const displaySetting = (k) => k === 'uiScale' || k === 'curvature';
const percentValue = (k) => parseInt(setDefs[k][1 + option[k]], 10);
const adjust = {
  on: false,
  travel: 0,
  panel: 0,
  tab: 0,
  tabV: 0,
  section: 0,
  direction: 1,
  wait: 4,
  age: 4,
  press: 4,
  dir: 1,
  keys: ['colour', 'audio', 'video', 'indexer'],
  over: '',
  hold: null,
  grip: 0,
  focus: 0,
  v: 0,
  rotation: 0,
  rev: 0,
  edit: null,
  custom: {},
  sweep: 5,
  bank: null,
  score: null,
  door: 0
};
const panelKeys = () => settingsBanks[adjust.section].flat();
const selectedKey = () => adjust.keys[adjust.section];
const service = (k) => settingsBanks[2].flat().includes(k) || settingsBanks[3][1].includes(k);
const binary = (k) => ['autoplay', 'motion', 'wide', 'packs'].includes(k);
const readValue = (k) =>
  k === 'audio'
    ? prefs[0]
    : k === 'sub'
      ? prefs[1]
      : k === 'motion' && !userMotion && systemMotion.matches
        ? 1
        : option[k];
const choiceCount = (k) => setDefs[k].length - 1;
function settingPosition(k) {
  const n = choiceCount(k);
  if (n < 2 || adjust.custom[k] || adjust.edit?.key === k) return '';
  return choicePosition(readValue(k) + 1, n);
}
function settingName(k) {
  if (adjust.edit?.key === k) return adjust.edit.value + '▏';
  return adjust.custom[k] || setDefs[k][1 + readValue(k)];
}
// The native plate uses red, yellow and white for accent, hot and text.
// Desktop plates start at the actual base, so light inks can run darker.
const stocks = [];
const tints = [];
function addStock(id, name, accent, index, paper, base, desktop = null) {
  const a = rgb(accent),
    b = rgb(desktop?.Hot || index),
    p = rgb(paper),
    bias = desktop ? rgb(base) : [0, 0, 0];
  const matrix =
    id === 'original'
      ? [1, 0, 0, 0, 1, 0, 0, 0, 1]
      : a.flatMap((v, i) => [v - bias[i], b[i] - v, p[i] - b[i]]);
  stocks.push({ id, name, accent, index, paper, base, bias, desktop });
  tints.push(matrix);
  setDefs.colour.push(name);
}
for (const [id, stock] of Object.entries(nativeStocks))
  addStock(id, id.toUpperCase(), stock.accent, stock.index, stock.paper, stock.base);
const builtins = stocks.length;
async function loadStocks() {
  const menu = await get('themes').catch(() => null);
  if (!menu) return;
  const previous = stocks[option.colour].id;
  stocks.length = tints.length = builtins;
  setDefs.colour.length = builtins + 1;
  for (const [key, t] of Object.entries(menu).sort(([a], [b]) => a.localeCompare(b))) {
    addStock(
      'desktop/' + key,
      'OS · ' + t.Name.toUpperCase(),
      t.Accent,
      t.Contact,
      t.Text,
      t.Base,
      t
    );
  }
  option.colour = Math.max(
    0,
    stocks.findIndex((t) => t.id === previous)
  );
  if (ready) {
    changeStock();
    refreshGlass();
  }
}
function changeStock() {
  const stock = stocks[option.colour];
  const m = tints[option.colour];
  if (paperStock !== (stock.desktop?.Scheme === 'light')) {
    paperStock = !paperStock;
    glassImages.clear();
    for (const key of plates.keys()) if (key.startsWith('crop')) plates.delete(key);
  }

  const matrix = [0, 3, 6]
    .flatMap((i, j) => [...m.slice(i, i + 3), 0, stock.bias[j]])
    .concat([0, 0, 0, 1, 0]);
  $('#mix').setAttribute('values', matrix.join(' '));
  const gpu = !!render?.surfaces;
  const filter = !gpu && option.colour ? 'url(#phosphor)' : '';
  canvas.style.filter = stock.desktop ? '' : filter;
  ink.style.filter = filter;
  ink.style.visibility = gpu && option.colour ? 'hidden' : '';
  for (const name of ['paper', 'accent', 'base', 'index'])
    screenEl.style.setProperty('--stock-' + name, stock[name]);
  for (const name of ['Panel', 'Hot', 'Dim'])
    screenEl.style.setProperty('--stock-' + name.toLowerCase(), stock.desktop?.[name] || '');
  screenEl.style.colorScheme = stock.desktop?.Scheme || 'dark';
  screenEl.dataset.stock = stock.id;
  wordKey = '';
}
function phosphorInk() {
  return stocks[option.colour].accent.toUpperCase();
}
function benchLayout(index = adjust.section) {
  const w = g.w,
    narrow = w < 880;
  const u = narrow ? cut(w / 680, 0.59, 0.77) : cut(w / 1160, 0.76, 1.08);
  const cy = narrow ? 263 : 393,
    x = Math.min(w * 0.365, 471);
  const r = Math.max(1070, g.baseRadius * 1.25, (w * w) / 1880 + 255);
  const spread = Math.min(0.265 * w, 290 * cut(u, 0.79, 1.12));
  const keys = settingsBanks[index];
  const wings = keys.flatMap((list, b) =>
    list.map((key, i) => {
      const pitch = narrow ? 168 / (list.length - 1) : Math.min(161, 360 / (list.length - 1));
      const y = narrow ? 479 + i * pitch : cy + (i - (list.length - 1) / 2) * pitch;
      const dx = narrow ? w * 0.232 : x - 24 * u * ((y - cy) / 170) ** 2;
      return {
        key,
        x: dx * (b ? 1 : -1),
        y,
        w: narrow ? w * 0.44 : Math.min(w * 0.241, 255 * u),
        h: Math.min(narrow ? 70 : 104, pitch - 3)
      };
    })
  );
  const tabs = panels.map((label, i) => {
    const a = Math.asin(((i - 1) * spread) / r);
    return { label, a, x: sin(a) * (r - 77), y: 790 - r + (r - 77) * cos(a) };
  });
  return { w, cy, r, u, narrow, wings, tabs, spread };
}
function ribPoint(inside = adjust.on) {
  const r = inside ? benchLayout().r : g.r;
  const x = Math.min(g.w * 0.415, r * 0.72);
  const sag = r - Math.sqrt(r * r - x * x);
  return { r, x: inside ? -x : x, y: inside ? 790 - sag : 116 + sag, arc: Math.asin(x / r) * r };
}
function nearRibs(p, inside = adjust.on) {
  const grip = ribPoint(inside);
  const { x, y, r } = grip,
    a = Math.asin(x / r) * (inside ? -1 : 1);
  const dx = p.x - x,
    dy = p.y - y;
  return abs(dx * cos(a) + dy * sin(a)) < 63 && abs(-dx * sin(a) + dy * cos(a)) < 32;
}
function toggleBench(open) {
  if (open === adjust.on || rack.on || deep) return;
  if (document.activeElement instanceof HTMLButtonElement) document.activeElement.blur();
  drag = null;
  over = -1;
  adjust.over = '';
  adjust.hold = null;
  adjust.on = open;
  adjust.rev++;
  adjust.wait = 2;
  adjust.age = 2;
  adjust.grip = 0;
  if (open) {
    void loadStocks();
    if (slot !== arrangement) {
      arrangement = slot;
      pos = target = selectNewAt;
    }
    pos = target = Math.round(target);
    vel = 0;
    showId = active();
    resolveTime = 40;
    adjust.bank = lastBank || { records: [] };
    refreshMatches();
    void readStatus();
    adjust.focus = readValue(selectedKey());
    adjust.v = 0;
    adjust.sweep = 5;
  } else adjust.edit = null;
  screenEl.style.cursor = 'default';
  wordKey = '';
  setButtons();
  const p = ribPoint(!open);
  affect(1.11, p.x, p.y, open ? -1 : 1);
}
function pickPanel(i) {
  if (adjust.section === i) {
    affect(0.32, 0, 700);
    return;
  }
  adjust.edit = null;
  adjust.priorSection = adjust.section;
  adjust.departing = selectedKey();
  adjust.former = adjust.focus;
  adjust.direction = sign(i - adjust.section);
  adjust.wait = 0;
  adjust.press = 2;
  adjust.panel = Math.min(2, i);
  adjust.section = i;
  adjust.rev++;
  adjust.age = 0;
  adjust.sweep = i >= 2 ? 0 : 5;
  adjust.focus = readValue(selectedKey());
  adjust.v = 0;
  adjust.rotation = 0;
  setButtons();
  wordKey = '';
  affect(0.91, 0, 715, adjust.direction);
}
function focusSetting(k) {
  if (k === selectedKey()) return;
  adjust.edit = null;
  adjust.age = 0;
  adjust.keys[adjust.section] = k;
  adjust.press = 2;
  adjust.focus = readValue(k);
  adjust.v = 0;
  adjust.rotation = 0;
  adjust.rev++;
  setButtons();
  affect(0.53, 0, 390);
}
function changeSetting(k, step) {
  if (!step) return;
  focusSetting(k);
  if (service(k)) {
    if (k === 'routes') pickPanel(3);
    else if (k === 'endpoint') openProxy();
    else {
      adjust.sweep = 0;
      adjust.rev++;
      affect(0.65, 0, 365);
      void readStatus();
    }
    return;
  }
  const n = choiceCount(k),
    i = displaySetting(k) ? cut(readValue(k) + step, 0, n - 1) : mod(readValue(k) + step, n);
  if (displaySetting(k) && i === readValue(k)) return;
  adjust.prior = settingName(k);
  adjust.dir = sign(step);
  delete adjust.custom[k];
  adjust.edit = null;
  if (k === 'audio' || k === 'sub') prefs[Number(k === 'sub')] = i;
  else option[k] = i;
  if (displaySetting(k) || k === 'uiMode') resize();
  if (k === 'colour') changeStock();
  if (k === 'indexer') routeOptions();
  else if (k === 'search' || k === 'download') saveRoute();
  else saveSetting(k);
  if (k === 'motion') userMotion = true;
  if (adjust.section === 1) refreshMatches();
  if (adjust.section === 3) adjust.sweep = 0;
  adjust.rotation += sign(step) * 0.16;
  adjust.press = 0;
  adjust.rev++;
  setButtons();
  affect(0.67, 0, 370, sign(step));
}
function refreshMatches() {
  if (!adjust.bank) return;
  adjust.score = recommend(availableRows(adjust.bank).sort(seedOrder));
}
function advanceBench(dt, f) {
  const b = adjust,
    reduced = preferred.matches;
  b.travel = cut(b.travel + (b.on ? 1 : -1) * (reduced ? 1 : dt / 0.68));
  if ((b.travel === 0 && rack.door > 0) || rack.on) return;
  const stage = smooth(0, 1, b.travel);
  const hovering = b.on ? b.over === 'back' : over === 30;
  b.grip += (Number(hovering && !reduced) - b.grip) * (reduced ? 1 : 1 - Math.exp(-dt * 22));
  if (abs(Number(hovering) - b.grip) < 0.001) b.grip = Number(hovering);
  const grip = ribPoint(stage > 0.5);
  f.seat = grip.arc;
  f.pull = b.grip;
  f.open = (0.66 + 0.34 * b.grip) * (1 - sin(stage * pi) ** 2);
  if (!stage) {
    f.crest += (grip.x - f.crest) * b.grip * 0.96;
    f.lean = -b.grip * 4;
    b.door = 0;
    return;
  }
  b.door = stage;
  b.age += dt;
  b.wait += dt;
  b.press += dt;
  b.sweep += dt;
  const value = readValue(selectedKey());
  for (let n = 0; n < dt; n += 1 / 235) {
    const h = Math.min(1 / 235, dt - n);
    b.v += ((value - b.focus) * 290 - 27 * b.v) * h;
    b.focus += b.v * h;
    b.tabV += ((b.panel - b.tab) * 216 - 23 * b.tabV) * h;
    b.tab += b.tabV * h;
    b.rotation *= Math.exp(-h * 10);
  }
  if (reduced || abs(b.v) + abs(b.focus - value) < 0.0006) {
    b.focus = value;
    b.v = 0;
  }
  if (reduced || abs(b.tabV) + abs(b.tab - b.panel) < 0.0006) {
    b.tab = b.panel;
    b.tabV = 0;
  }
  if (reduced) {
    b.wait = b.age = b.press = b.sweep = 5;
    b.rotation = 0;
  }
  // Close the blades over the departing plate, then bring the new bank
  // through the opposite tangent. Input always addresses the destination.
  const leaving = b.wait < 0.115;
  const section = leaving ? b.priorSection : b.section;
  const key = leaving ? b.departing : selectedKey();
  const L = benchLayout(section);
  const swing = sin(pi * stage);
  f.door = stage;
  f.side = stage * pi;
  f.radius = g.r + (L.r - g.r) * stage;
  f.edge = -361 + 48 * stage - 150 * swing;
  f.crest += (L.spread * (1 - b.tab) - f.crest) * stage;
  f.crest += (abs(grip.x) - f.crest) * b.grip * 0.97;
  f.lean = b.grip * 4 * (stage * 2 - 1);
  const iris = smooth(0.49, 0.99, stage);
  const roll = smooth(0, 0.113, b.wait) * (1 - smooth(0.118, 0.436, b.wait));
  const blink =
    (leaving ? 0 : 1 - smooth(0.012, 0.29, b.age)) * 0.63 +
    0.26 * smooth(0, 0.051, b.press) * (1 - smooth(0.051, 0.28, b.press));
  const yaw = roll * b.direction * 0.5 + (1 - iris) * 1.24;
  const size = L.u * (1 + 0.024 * f.breath + 0.41 * (1 - iris) - 0.062 * roll);
  const centre = L.cy + 52 * (1 - iris) + 2.4 * f.breath;
  f.bench = {
    L,
    iris,
    roll,
    blink,
    yaw,
    size,
    centre,
    section,
    key,
    leaving,
    rotation: b.rotation + f.wind * 0.19 + yaw + 0.043 * b.focus
  };
  f.cal = b.focus * 24;
}

// Language choices are filters. The other preferences position the pointer
// on a suitable release without displacing the seed-sorted results.
function recommend(rows, profile) {
  const wanted = Number.parseInt(settingName('resolution')) || 0;
  const studio = profile?.dub?.toUpperCase() || settingName('studio'),
    group = profile?.group?.toUpperCase() || settingName('group');
  const role = (r) => studio === 'ANY' || r.roles.includes(studio);
  const matches = (r) => group === 'ANY' || r.group.includes(group);
  const rank = (r) =>
    Number(!wanted || r.res === wanted) * 32 +
    Number(role(r)) * 16 +
    Number(matches(r)) * 8 +
    Math.min(5, r.seeds / 320) *
      (1 + 0.07 * Number(option.wide && r.wide) + 0.11 * Number(option.packs && r.pack));
  const best = rows.reduce((top, r) => (!top || rank(r) > rank(top) ? r : top), null);
  const matching = rows.filter((r) => role(r) && matches(r) && (!wanted || wanted === r.res));
  return { best, rows: matching, count: matching.length };
}
function activateValue(k, dir = 1) {
  if (k === 'routes') {
    pickPanel(3);
    return;
  }
  changeSetting(k, dir);
}
function configHit(pt) {
  if (nearRibs(pt, true)) return 'back';
  const L = benchLayout();
  for (let i = 0; i < 3; i++) {
    const t = L.tabs[i];
    if (
      abs(pt.x - t.x) < Math.min(102 * Math.max(0.78, L.u), L.spread * 0.47) &&
      abs(pt.y - t.y) < 31
    )
      return 'tab' + i;
  }
  for (const a of L.wings) if (abs(pt.x - a.x) < a.w / 2 && abs(pt.y - a.y) < a.h / 2) return a.key;
  if (Math.hypot(pt.x, pt.y - L.cy) < 249 * L.u) return 'dial';
  return '';
}
function benchPointer(e, pt) {
  const b = adjust,
    L = benchLayout(),
    hit = configHit(pt);
  if (hit !== b.over) {
    b.over = hit;
    b.rev++;
    if (hit && !b.hold) affect(0.12, pt.x, pt.y);
    wake();
  }
  const d = b.hold;
  screenEl.style.cursor = d?.moved ? 'grabbing' : hit ? 'pointer' : 'default';
  if (!d) return;
  const x = pt.x - d.x,
    y = pt.y - d.y;
  if (Math.hypot(x, y) < 5 && !d.moved) return;
  if (!d.key || service(d.key)) return;
  d.moved = true;
  let turns;
  if (d.angle !== undefined) {
    const phi = Math.atan2(pt.x, L.cy - pt.y);
    d.offset += mod(phi - d.angle + pi, 2 * pi) - pi;
    d.angle = phi;
    turns = (d.offset * (choiceCount(d.key) - 1)) / (pi * 1.35);
  } else {
    d.horizontal ??= abs(x) > abs(y);
    turns = (d.horizontal ? x : -y) / ((d.hit === 'dial' ? 49 : 37) * L.u);
  }
  const n = Math.round(turns);
  if (n !== d.last) changeSetting(d.key, n - d.last);
  d.last = n;
}
function benchDown(e, pt) {
  const hit = configHit(pt),
    L = benchLayout();
  if (!hit) return;
  const k = hit === 'dial' ? selectedKey() : setDefs[hit] ? hit : null;
  const active = k === selectedKey();
  if (k) focusSetting(k);
  const d = (adjust.hold = { hit, ...pt, last: 0, offset: 0, key: k, active });
  if (hit === 'dial' && Math.hypot(pt.x, pt.y - L.cy) > 140 * L.u)
    d.angle = Math.atan2(pt.x, L.cy - pt.y);
  screenEl.setPointerCapture(e.pointerId);
  affect(0.27, pt.x, pt.y);
}
function benchUp(e, p) {
  const d = adjust.hold;
  adjust.hold = null;
  if (!d || e.type === 'pointercancel') return;
  const h = d.hit,
    L = benchLayout();
  if (d.moved) {
    benchPointer(e, p);
    return;
  }
  if (h === 'back') {
    toggleBench(false);
    return;
  }
  if (h.startsWith('tab')) {
    pickPanel(Number(h[3]));
    return;
  }
  if (!d.key) return;
  if ((d.key === 'group' || d.key === 'studio') && h !== 'dial' && d.active) {
    adjust.edit = { key: d.key, value: adjust.custom[d.key] || '' };
    adjust.rev++;
    affect(0.32, 0, 390);
    return;
  }
  const w = L.wings.find((w) => w.key === d.key);
  if (h === 'dial') {
    if (d.angle !== undefined && !service(d.key)) {
      const n = choiceCount(d.key) - 1;
      const next = Math.round(cut(0.5 + d.angle / (pi * 1.35)) * n);
      changeSetting(d.key, next - readValue(d.key));
    } else if (d.key === 'indexer') void testRoute();
    else activateValue(d.key, p.x < 0 ? -1 : 1);
  } else if (h === 'routes' || service(h) || binary(h) || h === 'uiMode') activateValue(h);
  else if (d.active || abs(p.x - w.x) > 53 * L.u) activateValue(h, p.x < w.x ? -1 : 1);
  benchPointer(e, p);
}
function benchWheel(pt, step) {
  const h = configHit(pt);
  if (h.startsWith('tab') || (!h && pt.y > 670)) {
    pickPanel(mod(adjust.panel + step, 3));
    return;
  }
  if (setDefs[h] && !service(h)) changeSetting(h, step);
  else if (service(selectedKey()) || (!h && abs(pt.x) > benchLayout().u * 252)) stepFocus(step);
  else changeSetting(selectedKey(), step);
}
function stepFocus(d) {
  const keys = panelKeys();
  focusSetting(keys[mod(keys.indexOf(selectedKey()) + d, keys.length)]);
}
function benchKey(e) {
  const k = e.key,
    b = adjust,
    id = selectedKey();
  if (b.section === 3 && k === 'Enter' && id === 'indexer') {
    void testRoute();
    return;
  }
  if (b.edit) {
    if (k === 'Escape') b.edit = null;
    else if (k === 'Enter') {
      b.custom[id] = b.edit.value.trim().toUpperCase();
      option[id] = 0;
      b.edit = null;
      saveSetting(id);
      refreshMatches();
      setButtons();
    } else if (k === 'Backspace') b.edit.value = b.edit.value.slice(0, -1);
    else if (k.length === 1 && b.edit.value.length < 28) b.edit.value += k;
    b.rev++;
    affect(0.22, 0, 390);
    return;
  }
  if (
    (id === 'studio' || id === 'group') &&
    (k === 'F2' || (k.length === 1 && k !== ' ' && !['1', '2', '3', ','].includes(k)))
  ) {
    b.edit = { key: id, value: k === 'F2' ? '' : k };
    b.rev++;
    affect(0.31, 0, 387);
    return;
  }
  if (k === 'Escape' || k === 'Backspace' || e.code === 'KeyR' || e.code === 'Comma') {
    if (b.section === 3 && k === 'Escape') pickPanel(2);
    else toggleBench(false);
  } else if (['1', '2', '3'].includes(k)) pickPanel(Number(k) - 1);
  else if (k === 'PageDown' || k === 'PageUp' || k === 'Tab') {
    pickPanel(mod(b.panel + (k === 'PageUp' || e.shiftKey ? -1 : 1), 3));
  } else if (k === 'ArrowUp' || k === 'ArrowDown') stepFocus(k === 'ArrowUp' ? -1 : 1);
  else if (k === 'ArrowLeft' || k === 'ArrowRight') changeSetting(id, k === 'ArrowLeft' ? -1 : 1);
  else if (k === 'Enter' || k === ' ') {
    if (!e.repeat) activateValue(id);
  }
}
function setupButtons() {
  const L = benchLayout();
  nav.forEach((v, i) => {
    const t = L.tabs[i];
    v.setAttribute('aria-label', panels[i]);
    v.setAttribute('aria-pressed', String(i === adjust.panel));
    Object.assign(v.style, {
      left: 50 + (100 * t.x) / L.w + '%',
      top: screenY(t.y),
      width: ((170 * L.u) / L.w) * 100 + '%',
      height: screenHeight(54),
      transform: 'translate(-50%,-50%) rotate(' + -t.a + 'rad)'
    });
  });
  const k = selectedKey(),
    name = setDefs[k][0];
  project.setAttribute('aria-label', name + ' ' + settingName(k));
  project.setAttribute('aria-description', settingPosition(k));
  Object.assign(project.style, {
    left: '50%',
    top: screenY(L.cy),
    width: ((405 * L.u) / L.w) * 100 + '%',
    height: screenHeight(405 * L.u)
  });
  screenEl.dataset.layer = 'SETTINGS';
  screenEl.dataset.panel = adjust.section === 3 ? 'NETWORK' : panels[adjust.panel];
  document.title = 'TAKT / SETTINGS / ' + screenEl.dataset.panel + ' / ' + name;
}
