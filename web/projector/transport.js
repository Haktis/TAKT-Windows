// The optical axis moves from the top of the gate to the side of the reel.
// Coordinates are in the same 900-unit glass as the projection.
const RAD = Math.PI / 180;
// The trace, contacts, thumbwheels and subtitle glass draw from the same
// phosphor colours. Density and afterglow are relative to the chosen inks.
const palette = {
  dark: '#080809',
  shadow: '#754040',
  mid: '#ba978e',
  peach: '#e8b3a6',
  ember: '#ff243e',
  hot: '#ff4454',
  light: '#ff986e',
  bone: '#eef0f0'
};
const opacity = (color, v) =>
  color +
  Math.round(cut(v) * 255)
    .toString(16)
    .padStart(2, '0');
const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
function textMark(s, x, y, size, color = palette.bone, alpha = 1, align = 'center', bloom = 0) {
  if (alpha < 0.005) return;
  pen.save();
  pen.globalAlpha *= cut(alpha);
  pen.font = size + 'px "pt-mono",monospace';
  pen.textAlign = align;
  pen.textBaseline = 'alphabetic';
  pen.fillStyle = color;
  if (bloom) {
    pen.shadowColor = color;
    pen.shadowBlur = (bloom * ink.height) / g.h;
  }
  pen.fillText(String(s), x, y + size * 0.35);
  pen.restore();
}
function pointer(x, y, a, s, color) {
  pen.save();
  pen.translate(x, y);
  pen.rotate(a);
  pen.beginPath();
  pen.moveTo(0, 0);
  pen.lineTo(-s * 0.52, s);
  pen.lineTo(s * 0.52, s);
  pen.closePath();
  pen.fillStyle = color;
  pen.fill();
  pen.restore();
}
function radialPoint(cx, cy, r, angle) {
  return [cx + sin(angle) * r, cy - cos(angle) * r];
}
function radLabel(t, cx, cy, r, a, angle, size, color, alpha) {
  const [x, y] = radialPoint(cx, cy, r, a);
  if (abs(x) > g.w * 0.5 + 22 || y < -12 - g.pad || y > 913 + g.pad) return;
  pen.save();
  pen.translate(x, y);
  pen.rotate(angle);
  textMark(t, 0, 0, size, color, alpha);
  pen.restore();
}
function timeAtGate() {
  const item = films[active()];
  return arrangement === 1 ? 0 : item.position;
}
// At the top the graduations are fractions of a degree from the pulse.
// At the film gate each tooth is half a minute, with a bright notch at the last frame.
function engraveHome(f) {
  const top = g.r + 116;
  const sourceAngle = Math.asin(cut(f.crest / g.r, -0.92, 0.92));
  const size = 12.4 * cut(g.w / 1280, 0.86, 1.08);
  const cal = '#f38578';
  for (let n = -18; n <= 18; n++) {
    if (!n) continue;
    const theta = sourceAngle + n * 5 * RAD;
    if (abs(theta) > 1.24) continue;
    const s = (n < 0 ? '-' : '+') + z2(abs(n) * 5);
    const alpha = 0.48 - 0.25 * smooth(0.28, 0.99, abs(theta));
    radLabel(s, 0, top, g.r + 67, theta, theta, size, cal, alpha);
    const [x, y] = radialPoint(0, top, g.r + 46, theta);
    if (!(n % 3)) pointer(x, y, theta + pi, 6, '#a04943');
  }
  if (arrangement === 1) return;
  const cy = g.mid + g.r2 + f.shutter * 136;
  const zero = f.clock;
  const start = Math.max(0, Math.floor((zero - g.w * 0.055) / 10) * 10);
  const finish = films[active()].duration / 60;
  const track = g.r2 + g.fh / 2;
  for (let i = start; i <= Math.min(finish, zero + g.w * 0.055); i += 10) {
    const ang = ((i - zero) * 10) / g.r2;
    const [x, y] = radialPoint(0, cy, track + 55, ang);
    const alpha = (0.51 + 0.22 * Math.exp(-abs(x) / 150)) * (1 - smooth(0.34, 0.5, abs(x) / g.w));
    radLabel(String(i).padStart(3, '0'), 0, cy, track + 74, ang, ang, size, cal, alpha);
    if (!(i % 30)) pointer(x, y, ang + pi, 6, '#bc6257');
  }
  for (const stamp of [0, finish]) {
    const a = ((stamp - zero) * 10) / g.r2;
    stroke(
      (c) => {
        for (const delta of [-0.0016, 0.0016]) {
          c.moveTo(...radialPoint(0, cy, track + 31, a + delta));
          c.lineTo(...radialPoint(0, cy, track + 53, a + delta));
        }
      },
      '#aa5953',
      1
    );
  }
  pointer(0, cy - track - 28, pi, 7, palette.bone);
}
// Late metadata advances the lettering by one tooth without turning the film.
const reelForce = (distance, speed, rate = 15.9) => rate * rate * distance - 1.77 * rate * speed;
const taglineRoll = { id: -1, text: '', offset: 0, velocity: 0 };
function syncRunliner() {
  const id = active(),
    text = films[id].title.tagline || '00',
    r = taglineRoll;
  if (r.id !== id || arrangement === 1 || rack.on || adjust.on || deep || preferred.matches) {
    r.offset = r.velocity = 0;
  } else if (text !== r.text) {
    r.previous = r.text;
    r.offset = r.direction = direction;
    r.velocity = 0;
  } else if (abs(r.offset) + abs(r.velocity) < 0.00075) {
    r.offset = r.velocity = 0;
  }
  r.id = id;
  r.text = text;
}
// Both kinds of advance share the same curved baseline and edge exposure.
function runliner() {
  const radius = g.r2 - g.fh * 0.5 - 76;
  const scale = Math.min(1.12, g.w / 1320);
  const mid = g.mid + g.r2;
  for (let i = Math.floor(pos); i <= Math.ceil(pos); i++) {
    if (taglineRoll.offset && i === Math.round(pos)) {
      const shift = i - pos + taglineRoll.offset;
      printLine(taglineRoll.previous, shift - taglineRoll.direction);
      printLine(taglineRoll.text, shift);
    } else printLine(films[slotAt(i)].title.tagline || '00', i - pos);
  }
  function printLine(t, d) {
    const exposure = 1 - smooth(0.25, 0.87, abs(d));
    if (exposure < 0.001) return;
    const px = 16.5 * scale;
    const advance = Math.min(px * 0.676, (0.72 * g.w) / t.length);
    const arc = d * Math.max(2.6 * g.step, 0.79 * g.w);
    if (abs(arc) - t.length * advance * 0.5 > g.w * 0.5) return;
    pen.save();
    pen.globalAlpha *= exposure;
    pen.font = px + 'px "pt-mono",monospace';
    pen.textAlign = 'center';
    pen.fillStyle = '#be7b70';
    for (let k = 0; k < t.length; k++) {
      if (t[k] === ' ') continue;
      const a = (arc + (k - (t.length - 1) * 0.5) * advance) / radius;
      const x = radius * sin(a),
        y = mid - radius * cos(a);
      if (y > 914 || abs(a) > 0.95) continue;
      pen.save();
      pen.translate(x, y);
      pen.rotate(a);
      pen.globalAlpha *= 0.79 * (1 - smooth(857, 899, y));
      pen.fillText(t[k], 0, px * 0.35);
      pen.restore();
    }
    pen.restore();
  }
}
// Static artwork is typeset and illuminated once, including at the user's
// display scale. A bounded cache keeps a long list independent of library size.
const plates = new Map();
function stamp(id, x, y, w, h, paint, zoom = ink.height / g.h, mask, phase) {
  let pic = plates.get(id);
  if (!pic) {
    pic = document.createElement('canvas');
    pic.width = Math.ceil(w * zoom);
    pic.height = Math.ceil(h * zoom);
    const parent = pen;
    pen = pic.getContext('2d');
    pen.setTransform(pic.width / w, 0, 0, pic.height / h, pic.width * 0.5, pic.height * 0.5);
    try {
      paint();
    } finally {
      pen = parent;
    }
    if (plates.size >= 105) plates.delete(plates.keys().next().value);
    plates.set(id, pic);
  } else if (plates.size > 85) {
    plates.delete(id);
    plates.set(id, pic);
  }
  impression(pic, x - w * 0.5, y - h * 0.5, w, h, mask, null, phase);
}
const languages = [
  'ENG',
  'RUS',
  'FRA',
  'DEU',
  'JPN',
  'ITA',
  'SPA',
  'KOR',
  'POR',
  'ZHO',
  'FIN',
  'UKR',
  'NLD',
  'TUR',
  'SWE',
  'POL',
  'NOR',
  'CES',
  'HUN',
  'ARA'
];
const shortLang = [
  'EN',
  'RU',
  'FR',
  'DE',
  'JA',
  'IT',
  'ES',
  'KO',
  'PT',
  'ZH',
  'FI',
  'UK',
  'NL',
  'TR',
  'SV',
  'PL',
  'NO',
  'CS',
  'HU',
  'AR'
];
const prefs = [0, 0];
const prefLists = [
  ['ANY', ...languages],
  ['ANY', ...languages, 'OFF']
];
const preference = (i) => prefLists[i][prefs[i]];
function availableRows(bank, filters = prefs) {
  const [a, b] = filters.map((n, i) => prefLists[i][n]);
  return bank.records.filter(
    (r) =>
      (a === 'ANY' || r.audio.includes(a)) && (b === 'ANY' || b === 'OFF' || r.subs.includes(b))
  );
}
const seedOrder = (a, b) => (b.seeds ?? -1) - (a.seeds ?? -1) || a.order - b.order;
function sorted(bank) {
  bank.rows = availableRows(bank, bank.filters).sort(seedOrder);
  if (!bank.pinned || !bank.rows.includes(bank.pick)) {
    bank.pick = bank.rows[0];
    if (!bank.pinned && (option.resolution || bank.profile?.dub || bank.profile?.group)) {
      bank.pick = recommend(bank.rows, bank.profile).best;
    }
  }
  bank.dirty = false;
}
function drum() {
  return { pos: 0, vel: 0, force: 0, held: false };
}
const rack = {
  on: false,
  section: 0,
  items: null,
  id: 0,
  door: 0,
  level: 0,
  dial: 0,
  dialV: 0,
  hot: '',
  tracking: null,
  age: 10,
  rev: 0,
  drums: [drum(), drum(), drum()],
  pending: new Set(),
  index: 0,
  filterAge: 10,
  negative: null,
  trip: 0,
  reset: false,
  grip: 0,
  gripV: 0,
  rolls: [drum(), drum()],
  lit: -1,
  light: 0
};
const sections = ['SOURCES', 'AUDIO', 'SUBTITLES'];
function rowSelected() {
  return rack.items?.pick || emptyRelease;
}
function rowTotal(i = rack.section) {
  return i ? rowSelected().tracks[i].length : Math.max(1, rack.items.rows.length);
}
function selection(i = rack.section) {
  return i ? rowSelected().values[i] : rack.index;
}
function releaseStatus(r) {
  if (!r.ready || rack.pending.has(r)) return null;
  if (preferred.matches || !r.settledAt) return r.measured;
  // Let a real reading wind up the counter, then land exactly on it.
  const x = cut((time - r.settledAt) / 1.08);
  if (x >= 1) return r.measured;
  return (
    r.measured *
    (1 - Math.exp(-6.3 * x)) *
    (1 + (1 - x) * (0.15 * sin(34 * x) + 0.07 * sin(62 * x)))
  );
}
function recheck() {
  const bank = rack.items;
  // Freeze the ordering for a complete brush stroke, including all its checks.
  if (
    !rack.on ||
    rack.section ||
    !bank.dirty ||
    rack.pending.size ||
    rack.tracking ||
    bank.inspecting
  )
    return;
  sorted(bank);
  const index = Math.max(0, bank.rows.indexOf(bank.pick));
  rack.drums[0].pos += index - rack.index;
  rack.index = index;
  rack.rev++;
  updateSelection();
  bank.discovery?.wake();
}
function filterBy(axis, step) {
  if (!step) return;
  const seek = rack.tracking?.type === 'seek';
  rack.negative = !preferred.matches && !seek && rack.filterAge > 0.16 ? visibleRows() : null;
  prefs[axis] = mod(prefs[axis] + step, prefLists[axis].length);
  rack.rolls[axis].pos = cut(rack.rolls[axis].pos - step, -1.7, 1.7);
  rack.items.pinned = true;
  sorted(rack.items);
  rack.index = 0;
  rack.items.pick = rack.items.rows[0];
  rack.drums[0] = drum();
  rack.filterAge = seek ? 1 : 0;
  rack.rev++;
  setButtons();
  updateSelection();
  rack.items.discovery?.wake();
  affect(0.54, layerGeometry().centre, 200, sign(step));
}
function changeRow(i, n) {
  const size = rowTotal(i),
    d = rack.drums[i],
    prev = selection(i);
  if (!i || i === 2) {
    if (n < 0) {
      // A hard upper stop gives under the hand, then springs to zero.
      n = 0;
      d.force = Math.max(-1.04, d.force - 0.56);
      if (!preferred.matches) d.vel = Math.max(-15, d.vel - 10);
      rack.rev++;
      affect(0.4, 0, 394, 1);
    } else if (n >= size) {
      n = mod(n, size);
      d.pos -= size;
    }
  } else {
    if (size === 1) {
      d.vel = sign(n - prev) * 2.8;
      affect(0.2, 0, 457);
      return;
    }
    const step = n - prev;
    n = mod(n, size);
    d.pos += n - prev - step;
  }
  if (n === prev) return;
  if (i) {
    const r = rowSelected();
    r.values[i] = n;
    if (i === 2) r.choseOff = n === 0;
  } else {
    rack.index = n;
    rack.items.pick = rack.items.rows[n];
    rack.items.pinned = true;
    rack.items.discovery?.wake();
  }
  updateSelection();
  if (abs(d.pos - n) > 5) d.pos = n + 5 * sign(d.pos - n);
  rack.rev++;
  affect(0.48, 0, 455, sign(prev - n));
}
function ringChange(amount, i = rack.section) {
  if (!amount || !rack.on) return;
  changeRow(i, selection(i) + amount);
}
function enterPlane(section = 0, id = 0, inspection = false) {
  if (deep) return;
  if (section && !inspection && !rack.section) {
    openNext();
    return;
  }
  const first = !rack.on;
  if (!first && section === rack.section) return;
  if (document.activeElement instanceof HTMLButtonElement) document.activeElement.blur();
  drag = null;
  if (first) {
    if (arrangement !== slot) {
      arrangement = slot;
      pos = target = selectNewAt;
    }
    if (rack.door === 0) {
      rack.level = 0;
      rack.dial = 0;
      rack.dialV = 0;
    }
    target = pos = Math.round(target);
    vel = 0;
    id = id || active();
    if (!id) {
      showFinder();
      return;
    }
    rack.id = id;
    rack.on = true;
    rack.index = 0;
    rack.items = newBank(id);
    rack.drums[0] = drum();
    rack.drums[0].pos = -0.46;
    showId = active();
    resolveTime = 40;
    if (!inspection) void findSources(rack.items);
  }
  if (section && !rack.section) {
    for (const i of [1, 2]) {
      rack.drums[i] = drum();
      rack.drums[i].pos = rowSelected().values[i];
    }
  }
  rack.reset = false;
  rack.section = section;
  rack.age = 0;
  rack.tracking = null;
  rack.hot = '';
  rack.rev++;
  disarmWheels();
  if (first) {
    rack.grip = rack.gripV = rack.trip = rack.light = 0;
    rack.lit = -1;
  }
  affect(1, 0, 405, section ? 1 : -1);
  setButtons();
  wake();
}
function leavePlane(reset = false) {
  if (!rack.on) return;
  const bank = rack.items;
  if (bank.inspecting && isSessionOpen() && !session.active) cancelSession();
  bank.inspecting = false;
  if (rack.section && !reset && !bank.external) {
    bank.discovery?.wake();
    enterPlane(0);
    return;
  }
  bank.controller.abort();
  bank.discovery?.reset();
  bank.checks.length = 0;
  setFilters(profile);
  if (!bank.external) lastBank = bank;
  disarmWheels();
  rack.reset = reset;
  rack.on = false;
  rack.age = 0;
  rack.tracking = null;
  rack.section = 0;
  for (const r of rack.pending) {
    r.ready = false;
    r.fire = -10;
  }
  rack.pending.clear();
  delete screenEl.dataset.sources;
  delete screenEl.dataset.indexers;
  delete screenEl.dataset.checks;
  delete screenEl.dataset.seeds;
  if (document.activeElement instanceof HTMLButtonElement) document.activeElement.blur();
  affect(0.91, 0, 470, 1);
  setButtons();
  wordKey = '';
  if (bank.search && !reset) showFinder(true);
  wake();
}
function openNext() {
  if (!rack.on) enterPlane();
  else if (rack.section) playFile();
  else if (rack.items.pick && !rack.items.inspecting && !isSessionOpen() && !opening) {
    const bank = rack.items;
    bank.inspecting = true;
    bank.pinned = true;
    bank.discovery?.pause();
    openSession({ release: bank.pick.id, title: bank.title, inspect: true });
  }
}
function offsetSpec(tab = rack.section) {
  return tab === 2 ? { limit: 2000, step: 25 } : { limit: 500, step: 5 };
}
function setOffset(ms, i = rack.section) {
  const { limit, step } = offsetSpec(i),
    row = rowSelected();
  if (i === 2 && row.values[2] === 0) return;
  const next = cut(Math.round(ms / step) * step, -limit, limit);
  if (next === row.delay[i]) return;
  row.delay[i] = next;
  rack.rev++;
  affect(0.16, 0, 470);
}
function changeOffset(d, i = rack.section) {
  setOffset(rowSelected().delay[i] + d * offsetSpec(i).step, i);
}
const rowH = 60;
function layerGeometry(section = rack.section) {
  const w = Math.min(2020, g.w),
    compact = w < 976;
  const outer = Math.min(g.w * 0.5 - 81, 959),
    rad = Math.max(1020, 0.69 * w);
  const base = cut(w / 1300, 0.49, 1.14);
  const cx = (compact ? 0.295 : 0.261) * w,
    radius = Math.min(0.181 * w, 328);
  const start = -outer + Math.max(86, 87 * base);
  const end = cx - radius - (compact ? 20 : 52) * base;
  const width = end - start,
    centre = (end + start) * 0.5;
  const u = Math.min(base, width / (compact ? 405 : 577));
  const gripY = 142,
    side = section ? -1 : 1;
  const gripAt = (y) => side * (-outer + rad - Math.sqrt(rad * rad - (477 - y) ** 2));
  const gripX = gripAt(gripY),
    seat = side * Math.asin((477 - gripY) / rad) * rad;
  const audio = -0.259 * w,
    sub = 0.176 * w,
    wheel = Math.min(w * 0.181, 281);
  return {
    w,
    u,
    compact,
    cx,
    cy: 454,
    rad,
    radius,
    outer,
    start,
    end,
    width,
    centre,
    probe: end - 34 * u,
    gripX,
    gripY,
    gripAt,
    seat,
    side,
    audio,
    sub,
    wheel,
    section
  };
}
function latch(at = rack.drums[0].pos) {
  return Math.min(445, 325 - g.extra + Math.max(0, at) * 40);
}
function advanceMechanism(dt, f) {
  const reduced = preferred.matches;
  const wantClock = timeAtGate() / 60;
  if (!time || reduced || clockMinute < 0) clockMinute = wantClock;
  else clockMinute += (wantClock - clockMinute) * (1 - Math.exp(-dt * 12.2));
  if (abs(clockMinute - wantClock) < 0.01) clockMinute = wantClock;
  f.clock = clockMinute;
  rack.age += dt;
  rack.filterAge += dt;
  if (rack.filterAge >= 0.11) rack.negative = null;
  const oldDoor = rack.door;
  // A full reset winds through both axes, with a slight overlap at the join.
  const forward = rack.on ? 1 : -1;
  rack.level = cut(
    rack.level + (rack.section ? 1 : -1) * (reduced ? 1 : dt / (rack.reset ? 0.38 : 0.565))
  );
  if (reduced || rack.on || rack.level < 0.31)
    rack.door = cut(rack.door + forward * (reduced ? 1 : dt / (rack.reset ? 0.44 : 0.57)));
  const door = smooth(0, 1, rack.door),
    level = smooth(0, 1, rack.level);
  const transfer = sin(level * pi);
  const L = layerGeometry(level < 0.5 ? 0 : 1);
  f.lean = 0;
  f.pull = 0;
  f.seat = L.seat;
  f.door = door;
  f.level = level;
  f.transfer = transfer;
  f.extent = L;
  f.side = door * (-pi * 0.5 + level * pi);
  f.radius = g.r + (L.rad - g.r) * door;
  f.edge = -361 + (361 - L.outer) * door - 190 * transfer - 113 * sin(door * pi);
  f.open = smooth(0.3, 0.96, door) * (1 - smooth(0.09, 0.79, transfer));
  f.turnText = L.section ? 1 - level : -level;
  if (oldDoor > 0 && rack.door === 0) wordKey = '';
  if (!rack.items || (!rack.on && door === 0)) return;
  recheck();
  const r = rowSelected(),
    read = releaseStatus(r);
  const frac = (read === null ? r.minimum : read) / 160;
  const gripDown = rack.tracking?.id === 'reset';
  const holding =
    rack.on &&
    (gripDown || (!rack.tracking && (rack.hot === 'reset' || nav[0].matches(':focus-visible'))));
  const contact = rack.hot.startsWith('probe') ? Number(rack.hot.slice(5)) : -1;
  if (contact >= 0 && contact !== rack.lit) {
    rack.lit = contact;
    rack.light = 0;
  }
  const lit = Number(contact >= 0);
  if (reduced) {
    rack.grip = Number(holding);
    rack.gripV = 0;
    rack.light = lit;
    rack.trip = Number(gripDown);
  }

  for (let t = 0; t < dt; t += 1 / 235) {
    const h = Math.min(dt - t, 1 / 235);
    for (let i = 0; i < 3; i++) {
      const d = rack.drums[i],
        goal = selection(i);
      if (!d.held) d.force *= Math.exp(-h * 12.5);
      d.vel += ((goal + d.force - d.pos) * 266 - 26 * d.vel) * h;
      d.pos += d.vel * h;
      if (i === 2 && d.pos < -0.41) {
        d.pos = -0.41;
        d.vel = Math.max(d.vel, 0);
      }
    }
    rack.dialV += ((frac - rack.dial) * 178 - 21 * rack.dialV) * h;
    rack.dial += rack.dialV * h;
    for (const drum of rack.rolls) {
      if (!drum.held) drum.force = 0;
      drum.vel += ((drum.force - drum.pos) * 453 - 37 * drum.vel) * h;
      drum.pos += drum.vel * h;
      if (reduced || abs(drum.pos) + abs(drum.vel) < 0.0008) {
        drum.pos = 0;
        drum.vel = 0;
      }
    }
    rack.gripV += ((Number(holding) - rack.grip) * 296 - 30 * rack.gripV) * h;
    rack.grip += rack.gripV * h;
    rack.trip += (Number(gripDown) - rack.trip) * (1 - Math.exp(-h * 36));
    rack.light += (lit - rack.light) * (1 - Math.exp(-h * 23));
  }
  for (const [i, d] of rack.drums.entries()) {
    if (reduced || abs(d.pos - selection(i)) + abs(d.vel) + abs(d.force) < 0.001) {
      d.pos = selection(i);
      d.vel = 0;
      d.force = 0;
    }
  }
  if (reduced || abs(frac - rack.dial) + abs(rack.dialV) < 0.00015) {
    rack.dial = frac;
    rack.dialV = 0;
  }
  const source = rack.drums[0],
    spin = rack.section ? rack.drums[rack.section].vel : source.vel;
  f.wind += cut(spin / 11, -1, 1) * 0.177 * door;
  if (abs(Number(holding) - rack.grip) + abs(rack.gripV) < 0.001) {
    rack.grip = Number(holding);
    rack.gripV = 0;
  }
  if (abs(lit - rack.light) < 0.002) rack.light = lit;
  const crest = L.section ? 0 : 477 - latch();
  const grab = cut(rack.grip) * f.open;
  f.pull = cut(grab * 0.82 + rack.trip * 0.18);
  f.lean = reduced ? 0 : grab * Math.min(5.2, 0.004 * g.w);
  // Only the filament leaves the indexed row. The measuring scale and the
  // row number stay registered with the selection even at full deflection.
  const approach = L.side * (477 - L.gripY - 43 + 12 * rack.trip);
  f.crest = f.crest * (1 - door) + door * (crest + (reduced ? 0 : grab) * (approach - crest));
  f.cal = L.section ? 0 : (rack.index - source.pos) * rowH - crest;
  const sweeping = advanceSearchRing(dt, f);
  f.busy =
    !reduced &&
    (sweeping ||
      rack.age < 1.1 ||
      rack.filterAge < 0.42 ||
      rack.pending.size > 0 ||
      time < rack.settling ||
      rack.drums.some((d) => d.vel !== 0) ||
      rack.dialV !== 0 ||
      rack.trip > 0.002 ||
      rack.gripV !== 0 ||
      rack.light !== lit ||
      rack.rolls.some((r) => r.vel !== 0));
}
let clockMinute = 0;
