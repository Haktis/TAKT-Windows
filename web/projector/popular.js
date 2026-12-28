// The order of the negatives never changes. Each reel remembers its own tooth.
const reelNames = ['MOVIES', 'SERIES', 'ANIME'];
const reels = [sequences[1], [], []],
  genres = [];
const reelFrames = new Int32Array(27);
const popular = {
  at: 0,
  turn: 0,
  velocity: 0,
  stops: [0, 0, 0],
  from: 2,
  age: 40,
  rotor: 1,
  saved: [],
  punch: 40,
  changed: -1,
  rev: 0,
  rows: [],
  hover: [0, 0, 0],
  heat: 0
};
const reelIndex = () => mod(popular.at, 3);
const reelOffset = (i) => mod(i - popular.turn + 1.5, 3) - 1.5;
const reelMid = 640,
  spacing = 186;
const reelHub = () => g.mid + g.r2;
const enlarged = () => Math.min(g.step * 1.21, 307);
const reelHeight = () => Math.min(166, (enlarged() - 12) * 0.554);
const markY = () => reelMid + reelHeight() * 0.5 + 41;
const inPopular = () => slot === 1 && arrangement === 1 && !deep && !rack.on;
function shiftReel(step) {
  if (slot !== 1 || rack.on || deep) return;
  const r = popular,
    old = reelIndex(),
    mounted = arrangement === 1;
  r.stops[old] = Math.round(mounted ? target : selectNewAt);
  r.from = mounted ? active() : slotAt(Math.round(pos));
  r.age = 0;
  r.rotor = sign(step);
  r.at += step;
  const next = reelIndex();
  sequences[1] = reels[next];
  selectNewAt = journeys[1] = r.stops[next];
  if (mounted) {
    target = pos = selectNewAt;
    vel = 0;
    direction = sign(step);
    showId = active();
    resolveTime = 0;
  }
  if (preferred.matches && mounted) advancePopular(0, { wind: 0 });
  r.rev++;
  setButtons();
  affect(0.98, 0, reelMid + step * spacing, -sign(step));
}
// The little cut stays in the print. A marked frame can be fetched on its
// own reel without overwriting the parked positions of the other two.
function markFilm() {
  const r = popular;
  const id = slotAt(Math.round(target)),
    k = r.saved.indexOf(id);
  if (!id) return;
  if (k < 0) r.saved.push(id);
  else r.saved.splice(k, 1);
  saveMarks();
  r.punch = 0;
  r.changed = id;
  r.rev++;
  setButtons();
  affect(0.68, 0, markY(), k < 0 ? 1 : -1);
}
function recall(draw) {
  const keep = popular.saved;
  if (!keep.length) {
    affect(0.24, 0, markY());
    return;
  }
  const i = keep.indexOf(slotAt(Math.round(target)));
  const next = i < 0 ? 0 : mod(i + 1, keep.length);
  const id = keep[draw ? Math.floor(Math.random() * keep.length) : next];
  const reel = reels.findIndex((l) => l.includes(id));
  if (reel < 0) {
    focusTitle(id, films[id].title.kind === 'series' ? 1 : 0);
    return;
  }
  const size = reels[reel].length,
    step = mod(reel - reelIndex() + 1, 3) - 1;
  if (step) shiftReel(step);
  const diff = reels[reel].indexOf(id) - Math.round(target);
  // No matter how long the reel, expose at most three neighbouring
  // frames on the trip. Jump the hidden part before winding into place.
  const offset = draw
    ? mod(diff - 3, size) + 3
    : mod(diff + Math.floor(size / 2), size) - Math.floor(size / 2);
  if (offset) windTo(Math.round(target) + offset);
  else if (!step) affect(0.4, 0, markY());
}
function windTo(index) {
  if (abs(index - pos) > 3) {
    const dir = sign(index - pos);
    popular.from = active();
    popular.age = 0;
    popular.rotor = dir;
    pos = index - dir * 2.35;
    vel = dir * 5;
  }
  choose(index);
}
function advancePopular(dt, f) {
  const r = popular;
  r.age += dt;
  r.punch += dt;
  const held = drag?.axis === 'vertical';
  const goal = held ? drag.pulled : r.at;
  const rate = held ? 48 : 14.5;
  for (let n = 0; n < dt; n += 1 / 235) {
    const h = Math.min(dt - n, 1 / 235);
    r.velocity += ((goal - r.turn) * rate * rate - 1.57 * rate * r.velocity) * h;
    r.turn += r.velocity * h;
  }
  if (preferred.matches || abs(r.turn - goal) + abs(r.velocity) < 0.0005) {
    r.turn = goal;
    r.velocity = 0;
  }
  if (arrangement !== 1) return;
  advanceEpisode(dt);
  r.charge =
    drag?.hit.id === 23 && r.saved.length && !preferred.matches
      ? smooth(0.07, 0.62, performance.now() / 1000 - drag.t)
      : 0;
  const fade = preferred.matches ? 1 : 1 - Math.exp(-dt * 17);
  for (let i = 0; i < 3; i++) r.hover[i] += (Number(over === 20 + i) - r.hover[i]) * fade;
  r.heat += (Number(over === 23) - r.heat) * fade;
  f.wind += cut(r.velocity * 0.035, -0.33, 0.33);
  f.develop = preferred.matches ? 1 : smooth(0, 0.35, r.age);
  r.rows = reels.map((frames, i) => {
    const d = reelOffset(i),
      focus = 1 - smooth(0, 1, abs(d));
    const radius = reelHub() - reelMid - spacing * d;
    const alpha = 1 - smooth(1.015, 1.485, abs(d));
    const step = 0.61 * g.step * (1 - focus) + enlarged() * focus;
    const height = 54 + (reelHeight() - 54) * focus;
    // A small angular slip is taken up as the next focal plane engages.
    const position = (reelIndex() === i ? pos : r.stops[i]) + sin(d * pi) * 0.31;
    return { i, frames, alpha, radius, focus, step, height, position, hot: r.hover[i] };
  });
  // A parked pointer can be over a different band after a turn.
  if (lastPoint && !drag && inPopular() && r.turn === r.at && over >= 20 && r.lastTurn !== r.at) {
    over = hitAt(lastPoint).id;
    screenEl.style.cursor = over === -1 ? 'default' : 'pointer';
    r.lastTurn = r.at;
  }
}
function reelUniforms(gl, u, f) {
  gl.uniform1i(u.popularOn, Number(arrangement === 1));
  if (arrangement !== 1) return;
  const r = popular;
  gl.uniform1i(u.lastFrame, artIndex(r.from));
  gl.uniform1f(u.perforate, r.charge);
  gl.uniform2f(u.change, f.develop, r.rotor);
  for (const row of r.rows) {
    gl.uniform4f(u.lanes[row.i], row.radius, row.step, row.height, row.position);
    gl.uniform3f(u.focus[row.i], row.focus, row.alpha, row.hot);
  }
}
function reelKey() {
  const r = popular;
  return [
    r.rev,
    over === 24,
    render.surfaces ? 0 : Math.round(r.charge * 22),
    Math.round(chapter.pos * 150),
    Math.round(r.turn * 2200),
    Math.min(35, Math.round(r.punch * 58)),
    Math.round(r.heat * 50),
    ...r.hover.map((x) => Math.round(x * 40))
  ].join();
}
function popularHit({ x, y }) {
  if (episodes[showId]) {
    const L = episodeLayout(showId);
    if (abs(x - L.x) < 70 * L.unit && abs(y - L.y) < 24) return { id: 24 };
  }
  if (abs(x) < Math.min(367 * g.scale, g.w * 0.44) && y > 260 && y < 411) return { id: -2 };
  if (abs(x) < 34 && abs(y - markY()) < 24) return { id: 23 };
  const v = reelHub() - y,
    rad = Math.hypot(x, v),
    a = Math.atan2(x, v);
  for (const row of popular.rows) {
    if (row.alpha < 0.24) continue;
    const { i, radius, position, step, height, frames } = row;
    const distance = radius - rad;
    if (abs(distance - height / 2 - (i === reelIndex() ? 41 : 9)) < 19) {
      const offset = (a * (radius - distance)) / step;
      const at = Math.round(position + (a * radius) / step);
      if (
        abs(offset - ((at - position) * (radius - distance)) / radius) * step < 22 &&
        popular.saved.includes(exposed(frames, at, position))
      )
        return { id: 25, index: at, reel: i };
    }
    if (abs(distance) > height / 2 + (i === reelIndex() ? 27 : 16)) continue;
    if (i !== reelIndex()) return { id: 20 + i };
    const at = (a * radius) / step;
    const index = Math.round(position + at);
    if (abs(at) < 4.25 && abs(index - position) < 4.5 && exposed(frames, index, position))
      return { id: 4 + mod(index, 9), index };
  }
  return { id: -1 };
}
function popularKey(e) {
  if (deep || rack.on || slot !== 1) return false;
  const key = e.key;
  if (key === 'ArrowUp' || key === 'ArrowDown') shiftReel(key === 'ArrowUp' ? -1 : 1);
  else if (!inPopular()) return false;
  else if (key === ' ' && !nav.includes(document.activeElement)) {
    if (!e.repeat) markFilm();
  } else if ((key === 'PageDown' || key === 'PageUp') && episodes[showId])
    turnEpisode(key === 'PageDown' ? 1 : -1);
  else if (e.code === 'KeyP' || e.code === 'KeyD') {
    if (!e.repeat) recall(e.code === 'KeyD');
  } else if (e.code === 'KeyI') {
    if (!e.repeat) zoom(true);
  } else return false;
  return true;
}
const synopsis = $('#synopsis');
function syncSynopsis() {
  const text =
    inPopular() &&
    !adjust.on &&
    over === -2 &&
    !drag &&
    finder.hidden &&
    films[showId]?.title.overview;
  if (text && synopsis.textContent !== text) synopsis.textContent = text;
  if (!!text !== synopsis.classList.contains('visible'))
    synopsis.classList.toggle('visible', !!text);
}
function popularTitle(f) {
  const series = episodes[showId];
  const size = Math.min(1.05, g.scale) * 0.91;
  const info = filmInfo(showId);
  pen.save();
  pen.translate(-f.wind * 38, 4 * f.breath + popular.rotor * 25 * (1 - f.develop));
  pen.rotate(f.wind * 0.021);
  const title = showId ? displayTitle(showId) : reelNames[reelIndex()];
  projectedTitle(title, 308, size);
  if (series) {
    episodeWheel();
    pen.restore();
    return;
  }
  const sc = Math.min(1.27 * g.scale, (0.82 * g.w) / letterWidth(info, 1, 0.62));
  stamp('notes' + showId + info, 0, 378, letterWidth(info, sc, 0.62) + 28, 43, () =>
    line(info, 0, 0, sc, 0.62, '#cdc4c0', 2.4, 0.98, 1.035)
  );
  pen.restore();
}
function punchMarks(row, cy) {
  const { step, radius, position, frames, focus, height } = row;
  const scale = cut(g.scale, 0.8, 1.12);
  for (let n = Math.round(position) - 4; n <= Math.round(position) + 4; n++) {
    const slot = mod(n, frames.length),
      id = exposed(frames, n, position),
      off = n - position,
      a = (off * step) / radius;
    if (!id) continue;
    const edge =
      (1 - smooth(3.49, 4.48, abs(off))) * (1 - smooth(0.36, 0.52, abs(radius * sin(a)) / g.w));
    if (edge < 0.005) continue;
    const saved = popular.saved.includes(id);
    const near = 1 - smooth(0.14, 0.81, abs(off));
    if ((!g.minimal || abs(off) < 0.5) && focus > 0.1 && abs(a) < 1) {
      // The rank leaves the scale and slips between two perforations as its
      // frame seats. The same number follows the frame back on the way out.
      const seat = 1 - smooth(68, 164, abs(off) * step);
      const distance = radius + height * 0.5 + 39 - 28.5 * seat;
      radLabel(
        z2(slot + 1),
        0,
        cy,
        distance,
        a,
        a,
        (13.4 - 2 * seat) * scale,
        seat > 0.52 ? palette.bone : palette.peach,
        (0.68 + 0.24 * seat) * edge * focus
      );
    }
    if (!saved && near * focus < 0.005) continue;
    const r = radius - height * 0.5 - 41 * focus - 9 * (1 - focus);
    const [x, y] = radialPoint(0, cy, r, a);
    pen.save();
    pen.translate(x, y);
    pen.rotate(a);
    const punch =
      popular.changed === id && !preferred.matches ? 1 - smooth(0.02, 0.48, popular.punch) : 0;
    const enlarge = scale * (0.48 + 0.52 * focus) * (1 + 0.22 * popular.heat * near + 0.27 * punch);
    pen.scale(enlarge, enlarge);
    pen.globalAlpha *= edge * (saved ? 1 : near * focus * (0.78 + 0.22 * popular.heat));
    stamp('punch' + saved, 0, 0, 68, 57, () => {
      const tint = saved ? palette.bone : palette.peach;
      pen.fillStyle = saved ? palette.bone : palette.dark;
      pen.shadowColor = saved ? palette.hot : palette.ember;
      pen.shadowBlur = (9 * ink.height) / g.h;
      pen.strokeStyle = tint;
      pen.lineWidth = 1.65;
      pen.beginPath();
      pen.moveTo(-6.3, -9);
      pen.lineTo(6.3, -9);
      pen.lineTo(6.3, 9);
      pen.lineTo(0, 4.4);
      pen.lineTo(-6.3, 9);
      pen.closePath();
      pen.fill();
      pen.stroke();
      if (saved) {
        pen.strokeStyle = palette.hot;
        pen.lineWidth = 1.5;
        for (const x of [-12, 12]) {
          pen.beginPath();
          pen.moveTo(x, -9);
          pen.lineTo(x, 5);
          pen.stroke();
        }
      }
    });
    pen.restore();
  }
}
function engravePopular(f) {
  const cy = reelHub() + 136 * f.shutter + 290 * f.door;
  const scale = cut(g.scale, 0.8, 1.12);
  for (const row of popular.rows) {
    if (row.alpha < 0.005) continue;
    const { i, radius, focus, height, hot } = row;
    const name = reelNames[i];
    pen.save();
    pen.globalAlpha *= row.alpha;
    const r = radius + (height * 0.5 + 39) * smooth(0.21, 0.82, focus);
    const level = 0.76 + 0.24 * Math.max(focus, hot);
    pen.save();
    pen.translate(0, cy - r);
    pen.globalAlpha *= level;
    const size = 1.42 * scale;
    const width = letterWidth(name, size, 1.34);
    const lit = focus > 0.46 || hot > 0.34;
    const grow = 0.94 + 0.15 * focus + 0.055 * hot;
    pen.scale(grow, grow);
    stamp('category' + name + lit, 0, 0, width + 80, 45, () => {
      curvedWord(
        name,
        reelHub() - reelMid,
        size,
        1.34,
        lit ? palette.bone : '#e99788',
        lit ? 6 : 2
      );
      if (g.minimal) return;
      for (const d of [-1, 1]) {
        const x = d * (width / 2 + 12);
        pen.fillStyle = lit ? palette.hot : '#a6594c';
        pen.fillRect(x, 0, 14 * d, 1.1);
        pen.fillRect(x, -2.5, 1.3 * d, 6);
      }
    });
    pen.restore();
    punchMarks(row, cy);
    if (!render.surfaces && popular.charge > 0 && i === reelIndex()) {
      const rr = radius - height / 2 - 10.5;
      for (let j = -6; j <= 6; j++) {
        const a = (j * row.step) / (13 * radius);
        pen.save();
        pen.translate(...radialPoint(0, cy, rr, a));
        pen.rotate(a);
        pen.globalAlpha *= smooth(0, 1.3, 7.3 * popular.charge - abs(j));
        stamp('charge', 0, 0, 28, 21, () => {
          pen.shadowBlur = (6 * ink.height) / g.h;
          pen.shadowColor = palette.hot;
          pen.fillStyle = palette.bone;
          pen.fillRect(-4, -2, 8, 4);
        });
        pen.restore();
      }
    }
    pen.restore();
  }
}

// A series gets one small thumbwheel in the film data. Keep its episode on
// return, and keep measurements for different episodes independent.
const episodes = [0];
const chapter = { id: -1, pos: 1, vel: 0 };
function episodeLayout(id) {
  const info = filmInfo(id);
  const unit = Math.min(g.scale, (0.84 * g.w) / (letterWidth(info, 1.27, 0.62) + 159));
  const width = letterWidth(info, 1.27 * unit, 0.62);
  return { x: width / 2 + 13 * unit, y: 378, width, unit, info };
}
function turnEpisode(step) {
  const id = slotAt(Math.round(target));
  if (!episodes[id]) return;
  const last = films[id].chapters.length,
    old = episodes[id];
  if (old + step > last || old + step < 1) shiftSeason(id, sign(step));
  episodes[id] = cut(old + step, 1, last);
  const { x, y } = episodeLayout(id);
  if (old === episodes[id]) chapter.vel += step * 3.1;
  popular.rev++;
  setButtons();
  affect(0.45, x, y, sign(step));
}
function advanceEpisode(dt) {
  const id = showId;
  if (!episodes[id]) return;
  const goal = episodes[id];
  if (id !== chapter.id || preferred.matches) {
    chapter.id = id;
    chapter.vel = 0;
    chapter.pos = goal;
    return;
  }
  for (let n = 0; n < dt; n += 1 / 235) {
    const h = Math.min(dt - n, 1 / 235);
    chapter.vel += ((goal - chapter.pos) * 437 - 32 * chapter.vel) * h;
    chapter.pos += chapter.vel * h;
  }
  if (abs(chapter.pos - goal) + abs(chapter.vel) < 0.001) {
    chapter.pos = goal;
    chapter.vel = 0;
  }
}
function episodeWheel() {
  const { x, y, width, unit, info } = episodeLayout(showId);
  stamp('notes' + showId + info, -79.5 * unit, y, width + 28, 44, () =>
    line(info, 0, 0, 1.27 * unit, 0.62, '#cdc4c0', 2.4, 0.98, 1.035)
  );
  const total = films[showId].chapters.length;
  pen.save();
  pen.translate(x, y);
  pen.scale(unit, unit);
  const hot = over === 24;
  for (let i = 0; !g.minimal && i < 8; i++) {
    const u = (i + mod(chapter.pos * 5, 1)) * 0.125;
    const h = 7.6 - 2 * u + 0.6 * cos(i * pi);
    pen.fillStyle = opacity(palette.hot, (hot ? 1 : 0.8) * (1 - 0.8 * u));
    for (const dir of [-1, 1]) pen.fillRect(dir * (39 + 24 * sin(1.3 * u)) - 0.63, -h, 1.26, h * 2);
  }
  for (let n = Math.floor(chapter.pos); n <= Math.ceil(chapter.pos); n++) {
    if (n < 1 || n > total) continue;
    const d = n - chapter.pos;
    const a = 1 - smooth(0.06, 0.9, abs(d));
    const ep = films[showId].chapters[n - 1];
    textMark(
      episodic({ season: ep.season, episode: ep.number }),
      0,
      d * 21,
      17.1,
      hot ? palette.bone : palette.peach,
      a
    );
  }
  pen.restore();
}
// The axis locks on the first deliberate move. An upward throw lifts the
// next strip by the same amount, with the title changing at half travel.
function dragReels(d, p) {
  const dx = p.x - d.x,
    dy = p.y - d.y;
  if (d.hit.id === 24) {
    if (Math.hypot(dx, dy) > 5 || d.axis) {
      d.axis = 'episode';
      const n = Math.round((abs(dx) > abs(dy) ? -dx : -dy) / 42);
      if (n !== d.moved) {
        turnEpisode(n - d.moved);
        d.moved = n;
      }
    }
    return true;
  }
  if (d.active || (d.hit.id <= 3 && d.hit.id >= 0) || d.hit.id === 23) return false;
  if (!d.axis && abs(dy) > 7 && abs(dy) > abs(dx)) {
    d.axis = 'vertical';
    d.origin = popular.at;
    affect(0.58, p.x, p.y);
  }
  if (!d.axis) return false;
  d.pulled = d.origin - dy / spacing;
  const delta = Math.round(d.pulled) - popular.at;
  if (delta) shiftReel(delta);
  wake();
  return true;
}
