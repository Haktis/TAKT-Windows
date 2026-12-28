function ramp(y, h, stops) {
  const g = pen.createLinearGradient(0, y, 0, y + h);
  for (const [k, v] of stops) g.addColorStop(k, v);
  return g;
}
// The top release is one pitch closer to the column names. Light falls off
// before the names and the file details. Picking uses the same visibility.
function rowExposure(y) {
  return smooth(283, 325, y + g.extra) * (1 - smooth(663, 735, y - g.extra));
}
function rowMap() {
  if (!rack.items?.rows.length) return [];
  const drum = rack.drums[0],
    y = latch(),
    result = [];
  const scroll = drum.pos;
  const n = rowTotal(0);
  // Walk only the rows physically exposed at the slit, even on a long throw.
  const first = Math.max(0, Math.floor(scroll + (283 - g.extra - y) / rowH));
  const limit = Math.ceil(scroll + (735 + g.extra - y) / rowH);
  const end = n <= Math.floor((450 + 2 * g.extra) / rowH) ? Math.min(n, limit) : limit;
  for (let i = first; i < end && result.length < n; i++) {
    const py = y + (i - scroll) * rowH;
    const alpha = rowExposure(py);
    if (alpha > 0.025) result.push({ row: i % n, delta: i - scroll, y: py, alpha });
  }
  return result;
}
function releaseFile() {
  if (rack.section) return selectedFileLabel();
  return rowSelected().source?.name || '';
}
// A release name is often an entire technical spec. Keep its type at
// reading size, breaking on group separators before splitting a code.
function printFile(x, y, width, u) {
  const size = cut(16.8 * u, 15.2, 18);
  const name = releaseFile();
  const columns = Math.max(16, Math.floor(width / (size * 0.62)));
  let rest = name,
    lines = [];
  while (rest.length > columns) {
    const prefix = rest.slice(0, columns);
    const boundary = Math.max(
      prefix.lastIndexOf(' '),
      prefix.lastIndexOf(']') + 1,
      prefix.lastIndexOf('.') + 1
    );
    const n = boundary > columns * 0.62 ? boundary : columns;
    lines.push(rest.slice(0, n).trim());
    rest = rest.slice(n).trimStart();
  }
  if (rest) lines.push(rest);
  const hot = rack.hot === 'file';
  const first =
    lines.length <= 3
      ? 0
      : Math.round(
          (lines.length - 3) * (hot && lastPoint ? cut(0.5 + (lastPoint.x - x) / width) : 0)
        );
  const shown = lines.slice(first, first + 3);
  if (first) shown[0] = '…' + shown[0];
  if (first + 3 < lines.length) shown[2] += '…';
  for (const [i, line] of shown.entries())
    textMark(
      line,
      x,
      y + (i - (shown.length - 1) / 2) * (size + 3.3),
      size,
      hot ? '#ffdec6' : '#edb0a1'
    );
}
function filterX(i, L) {
  return L.centre + (i ? 1 : -1) * Math.min(L.width * 0.248, L.u * 158);
}
const filterY = () => 201 - g.extra,
  railHalf = 66,
  railDrop = 22;
function languagePosition(axis, offset, focus, u) {
  const n = prefLists[axis].length,
    last = n - 1;
  const along = mod(prefs[axis] + offset, n);
  pen.save();
  pen.translate(0, railDrop);
  const height = Math.max(0.82, g.h / (ink.height * u));
  pen.fillStyle = opacity(palette.hot, focus ? 0.7 : 0.45);
  pen.fillRect(-railHalf, -height / 2, 2 * railHalf, height);
  function glint(u, a) {
    if (a <= 0.005) return;
    const x = (u * 2 - 1) * railHalf;
    pen.save();
    pen.globalAlpha *= a;
    stamp(
      'filter-light',
      x,
      0,
      22,
      18,
      () => {
        const halo = pen.createRadialGradient(0, 0, 0, 0, 0, 9);
        halo.addColorStop(0, palette.light);
        halo.addColorStop(0.32, opacity(palette.hot, 0.68));
        halo.addColorStop(1, opacity(palette.ember, 0));
        pen.fillStyle = halo;
        pen.fillRect(-10, -9, 20, 18);
        pen.fillStyle = palette.bone;
        pen.beginPath();
        pen.arc(0, 0, 2.1, 0, 2 * pi);
        pen.fill();
      },
      2
    );
    pen.restore();
  }
  // Fade through the seam instead of sweeping back across every language.
  if (along <= last) glint(along / last, 1);
  else {
    glint(1, n - along);
    glint(0, along - last);
  }
  pen.restore();
}
function filterStrip(L) {
  for (let i = 0; i < 2; i++) {
    const over = rack.hot === 'pref' + i || rack.tracking?.id === 'pref' + i;
    const active = prefs[i] !== 0,
      d = rack.rolls[i],
      list = prefLists[i];
    const focus = over || nav[i + 1].matches(':focus-visible');
    const heat = cut(abs(d.vel) / 5),
      p = d.pos;
    const tint = focus ? palette.bone : active ? palette.peach : palette.mid;
    pen.save();
    pen.translate(filterX(i, L), filterY());
    pen.scale(L.u, L.u);
    const wheel = () => {
      textMark(i ? 'S U B' : 'A U D I O', 0, -26, 14.4, tint, 0.93);
      // Project the reeded edge of a thumbwheel onto the tangent plane.
      // The gaps for the three-letter names travel with the ridges.
      const pitch = (2 * pi) / 5,
        r = 87;
      for (let j = Math.floor(p) - 1; j <= Math.ceil(p) + 1; j++) {
        const phase = (j - p) * pitch;
        for (let k = 6; !g.minimal && k <= 16; k++) {
          const angle = phase + (k * pitch) / 22;
          if (abs(angle) >= 1.52) continue;
          const facing = cos(angle),
            u = r * sin(angle),
            flash = Math.exp(-((u + 21 * sign(d.vel)) ** 2) / 485);
          const length = (8.75 + 0.64 * cos(k * pi) + 2 * flash * heat) * (0.68 + 0.32 * facing);
          const width = 0.63 + 0.7 * facing;
          pen.fillStyle = opacity(
            palette.hot,
            cut(facing ** 1.8 * (0.91 + 0.22 * Number(focus) + 0.09 * heat))
          );
          pen.fillRect(u - width / 2, -length, width, 2 * length);
          if (heat > 0.03) {
            pen.fillStyle = opacity(palette.bone, flash * heat * 0.72);
            pen.fillRect(u - width / 2, -length, width, 2 * length);
          }
        }
        if (abs(phase) > 0.94) continue;
        pen.save();
        pen.translate(r * sin(phase), 0);
        pen.scale(cos(phase), 1);
        const distance = abs(phase);
        textMark(
          list[mod(prefs[i] + j, list.length)],
          0,
          0,
          21.8,
          focus || active ? palette.bone : palette.peach,
          1 - smooth(0.2, 0.94, distance)
        );
        pen.restore();
      }
    };
    if (p === 0 && d.vel === 0 && render.surfaces) {
      stamp(
        'filter' + i + preference(i) + focus,
        0,
        -8,
        190,
        84,
        () => {
          pen.translate(0, 8);
          wheel();
        },
        Math.max(1.55, (ink.height / g.h) * L.u)
      );
    } else wheel();
    languagePosition(i, p, focus, L.u);
    pen.restore();
  }
}
// A tiny image of the lamp filament, seen through the gap in the gate.
// The afterglow has no outline. A press pinches the light into a reading.
function filament() {
  const { bone, peach, light, hot } = palette;
  function halo(w, h, stops) {
    pen.save();
    pen.scale(w, h);
    const color = pen.createRadialGradient(0, 0, 0, 0, 0, 1);
    for (const [t, col, a] of stops) color.addColorStop(t, opacity(col, a));
    pen.fillStyle = color;
    pen.fillRect(-1, -1, 2, 2);
    pen.restore();
  }
  halo(42, 25, [
    [0, light, 0.77],
    [0.29, light, 0.46],
    [0.58, hot, 0.13],
    [1, hot, 0]
  ]);
  halo(32, 10, [
    [0, bone, 0.98],
    [0.29, peach, 0.82],
    [0.64, light, 0.21],
    [1, light, 0]
  ]);
  halo(10, 9, [
    [0, bone, 1],
    [0.36, bone, 0.93],
    [0.8, peach, 0.17],
    [1, light, 0]
  ]);
  halo(40, 1.3, [
    [0, bone, 1],
    [0.29, bone, 0.97],
    [0.73, peach, 0.37],
    [1, light, 0]
  ]);
  for (let i = 1; i <= 3; i++)
    for (const dir of [-1, 1]) {
      const w = 12.4 - i * 2.8;
      pen.fillStyle = opacity(bone, 0.97 - 0.21 * i);
      pen.fillRect(-w, dir * i * 1.94 - 0.46, w * 2, 0.92);
    }
  pen.fillStyle = bone;
  pen.fillRect(-5, -1.7, 10, 3.4);
}
function contactPulse(phase) {
  if (preferred.matches) return [1, 1, 0.95];
  const t = beatClock - 0.17 - phase;
  const beat = Math.exp(-(t * t) / 0.032) + 0.52 * Math.exp(-((t - 0.27) ** 2) / 0.061);
  const breath = 0.5 + 0.5 * sin(time * 3.1 - phase * 8);
  return [
    0.79 + 0.1 * breath + 0.21 * beat,
    0.75 + 0.17 * breath + 0.31 * beat,
    cut(0.78 + 0.105 * breath + 0.131 * beat)
  ];
}
function contacts(x, i, entry, focus, u, delta) {
  const v = releaseStatus(entry),
    age = time - entry.fire;
  const over = rack.hot === 'probe' + i;
  const pressure = rack.lit === i ? rack.light : 0;
  pen.save();
  pen.translate(x, 0);
  pen.scale(u, u);
  if (rack.pending.has(entry)) {
    // The contact collapses onto a travelling point of light while we
    // wait for bytes. Only a completed transfer drives the numeric dial.
    const still = preferred.matches,
      dip = still ? 0 : 1 - smooth(0.015, 0.25, age);
    const pulse = still ? 0.5 : 0.5 - 0.5 * cos(age * 5.8);
    const travel = 27 * (1 - dip);
    pen.fillStyle = opacity(palette.light, 0.48);
    pen.fillRect(-travel, 12.5, 2 * travel, 1.15);
    pen.translate(still ? 0 : travel * sin(age * 4.6), 12.5 * (1 - dip));
    pen.scale(0.23 + 0.77 * dip, 0.24 + 0.76 * dip + 0.18 * pulse);
    stamp('filament', 0, 0, 86, 52, filament, 2);
  } else if (!entry.testable) {
    textMark('—', 0, 0, 17, palette.mid);
  } else if (v === null) {
    const power = focus ? 1.12 : 1;
    pen.scale(power * (1 - 0.23 * pressure), power * (1 + 0.18 * pressure));
    // The light follows the shared beat a little later down the column.
    stamp(
      'filament',
      0,
      0,
      86,
      52,
      filament,
      2,
      undefined,
      cut((delta + 3) * rowH * 0.00047, 0, 0.26)
    );
    if (pressure > 0.005) {
      pen.save();
      pen.globalAlpha *= pressure;
      pen.fillStyle = palette.bone;
      for (let dir of [-1, 1]) {
        const tip = dir * (37 - 12 * pressure);
        pen.fillRect(tip - 1, -3.7, 2, 7.4);
      }
      pen.restore();
    }
  } else {
    const elapsed = time - (entry.settledAt ?? -10);
    const heat = !preferred.matches && elapsed < 1.08,
      dip = heat ? 1 - smooth(0.015, 0.25, elapsed) : 0;
    const c = heat ? palette.peach : v >= entry.minimum ? palette.bone : palette.hot;
    if (dip > 0.01) {
      pen.save();
      pen.globalAlpha *= dip;
      pen.scale(0.23 + 0.75 * dip, 1 + 0.39 * dip);
      stamp('filament', 0, 0, 86, 52, filament, 2);
      pen.restore();
    }
    textMark(v.toFixed(1), 0, -1, 18.6, over ? palette.bone : c, 1 - dip);
    const travel = heat ? 27 * cut(elapsed / 1.08) : 27;
    pen.fillStyle = heat || over ? palette.light : opacity(palette.mid, 0.5);
    pen.fillRect(-travel, 12.5, travel * 2, 1.2);
  }
  pen.restore();
}
function rowLabels(L, f) {
  const R = f.radius;
  pen.save();
  const pivot = g.mid + g.r2 + f.door * 290;
  pen.translate(0, pivot);
  pen.rotate(f.wind * 0.024);
  pen.scale(1 + f.breath * 0.017, 1 + f.breath * 0.017);
  pen.translate(0, -pivot);
  const a = f.side,
    cx = -sin(a) * (R + f.edge),
    cy = 477 + cos(a) * (R + f.edge);
  for (const { row, delta, y, alpha } of rowMap()) {
    const angle = a - (y - 477) / R;
    const bright = Math.exp(-delta * delta * 4.4);
    const selected = abs(delta) < 0.47;
    if (g.minimal && !selected) continue;
    const r = selected ? R - 40 : R + 60;
    radLabel(
      z2(row + 1),
      cx,
      cy,
      r,
      angle,
      angle - a,
      (selected ? 15.7 : 14) * L.u,
      selected ? '#ffca99' : '#ff9b7d',
      alpha * (0.65 + 0.35 * bright)
    );
  }
  pen.restore();
}
function titleStamp(L) {
  const movie = displayTitle(rack.id);
  const type = typeset(titleFace.family, movie, 100 * titleFace.tracking);
  const x = L.section ? -0.04 * L.w : L.centre;
  const room = L.section ? 0.68 * L.w : L.width;
  const scale = Math.min(
    0.695 * L.u,
    (room * type.height) / (type.width * titleFace.width * titleFace.cap)
  );
  stamp('title' + movie + !!L.section, x, 104 - (L.section ? 0 : g.extra), room + 42, 110, () =>
    inscription(movie, 0, scale)
  );
}
function sourceTable(L, f) {
  const { centre, width, start, end, probe, u } = L;
  const movie = films[rack.id];
  titleStamp(L);
  filterStrip(L);
  const pos = L.compact ? [0, 0.205, 0.405, 0.722, 0] : [0.008, 0.161, 0.31, 0.554, 0.746, 0];
  const col = pos.map((v) => start + v * width);
  col[col.length - 1] = probe;
  const align = L.compact
    ? ['left', 'left', 'left', 'right', 'center']
    : ['left', 'left', 'left', 'right', 'right', 'center'];
  const header = L.compact
    ? ['VIDEO', 'AUDIO', 'GiB', 'SEEDS', 'Mb/s']
    : ['VIDEO', 'CODEC', 'AUDIO', 'GiB', 'SEEDS', 'Mb/s'];
  if (L.compact) col[2] = start + width * 0.537;
  const heading = 270 - g.extra;
  const slots = col.map((x, i) => {
    const text = header[i],
      advance = text.length * 9.06 * u;
    const from = x - (align[i] === 'left' ? 0 : align[i] === 'right' ? advance : advance / 2);
    textMark(text, x, heading, 15.1 * u, palette.mid, 0.97, align[i]);
    return [from, from + advance + (text === 'SEEDS' ? 13 * u : 0)];
  });
  pointer(col.at(-2) + 9 * u, heading + 3, pi, 7 * u, palette.light);
  // Only short engravings between the names. The spring remains in the drum.
  pen.fillStyle = ramp(heading - 8, 16, [
    [0, opacity(palette.hot, 0)],
    [0.5, opacity(palette.hot, 0.77)],
    [1, opacity(palette.hot, 0)]
  ]);
  for (let i = 1; i < slots.length; i++) {
    const x = (slots[i - 1][1] + slots[i][0]) / 2;
    pen.fillRect(x - 0.65, heading - 8, 1.3, 16);
  }
  if (!rack.items.rows.length) {
    const b = rack.items;
    const label =
      b.error || (!b.done ? '•••' : b.records.length ? '00   /   ' + b.records.length : '00');
    textMark(label, centre, 395, Math.min(18 * u, width / (label.length * 0.65)), palette.peach);
    return;
  }
  const gate = latch();
  stamp('gate', centre, gate, width + 54, 64, () => {
    const glow = ramp(-30, 60, [
      [0, '#46111000'],
      [0.5, '#8e251f49'],
      [1, '#46111000']
    ]);
    pen.fillStyle = glow;
    pen.fillRect(-width * 0.5 - 10, -30, width + 20, 60);
    bearer(0, 0, width * 0.5 + 11, 21, 1, '#ff765f', 5);
  });
  // The old exposure leaves a short trace. Skip it on direct seeks so the
  // list can keep up with the user's finger all the way across the scale.
  if (rack.negative) {
    const t = smooth(0, 0.11, rack.filterAge);
    drawRows(L, col, align, rack.negative, 1 - t, -t * 12);
  }
  const t =
    preferred.matches || rack.tracking?.type === 'seek' ? 1 : smooth(0.036, 0.205, rack.filterAge);
  drawRows(L, col, align, visibleRows(), 0.14 + 0.86 * t, (1 - t) * 13);
  const fileX = centre * 0.24;
  const roomForFile = Math.min(L.w * 0.72, 2 * (fileX - L.gripAt(794 + g.extra) - 28));
  printFile(fileX, 772 + g.extra, Math.max(roomForFile, L.width), u);
  const source = rowSelected().source;
  const specs = [
    source.format,
    source.dimensions,
    source.trackers?.[0],
    source.duration ? tc(Math.floor(source.duration)) : movie.duration ? tc(movie.duration) : ''
  ]
    .filter(Boolean)
    .join('   /   ');
  if (specs)
    textMark(
      specs,
      fileX,
      821 + g.extra,
      Math.min(15.4 * u, (L.w * 0.72) / (specs.length * 0.62)),
      '#bd847a'
    );
  const sampled = source.evidence?.live?.representative;
  if (sampled) {
    const name = filename(sampled),
      count = Math.floor((L.w * 0.72) / (14 * u * 0.62));
    textMark(
      '≈  ' + (name.length > count ? '…' + name.slice(-count) : name),
      fileX,
      845 + g.extra,
      14 * u,
      palette.mid,
      0.94
    );
  }
}
function visibleRows() {
  return { map: rowMap(), list: rack.items.rows, index: rack.index, pos: rack.drums[0].pos };
}
function drawRows({ u, probe, compact }, col, align, rows, amount, shift) {
  for (const { row: i, delta, y, alpha } of rows.map) {
    const selected = rows.index === i,
      hovered = rack.hot === 'row' + i || rack.hot === 'probe' + i;
    const r = rows.list[i];
    if (alpha < 0.04) continue;
    const fields = [
      r.res ? r.res + 'p' : '—',
      r.codec.slice(0, 6),
      r.langs.length > 5 ? r.langs.slice(0, 5) + '+' : r.langs,
      r.size ? r.size.toFixed(1) : '—',
      String(r.seeds ?? '—')
    ];
    if (compact) fields.splice(1, 1);
    pen.save();
    pen.globalAlpha *= alpha * amount;
    pen.translate(0, y + shift);
    if (rows.pos < 0 && i === 0) pen.scale(1, 1 + rows.pos * 0.16);
    for (let k = 0; k < fields.length; k++) {
      const color = selected ? '#ece9e6' : hovered ? '#ffa28f' : k === 0 ? '#ecc4b3' : '#d9aa9f';
      const seeds = k === fields.length - 1;
      const tint =
        seeds && r.ready ? '#ffc085' : seeds && !r.ready && r.fire >= 0 ? '#ff8650' : color;
      textMark(fields[k], col[k], 0, 18.6 * u, tint, 1, align[k]);
    }
    contacts(probe, i, r, selected, u, delta);
    pen.restore();
  }
}
function paintSources(f) {
  const L = f.extent,
    p = f.door,
    a = f.open;
  if (p < 0.03) return;
  const settle = preferred.matches ? 0 : Math.exp(-rack.age * 8) * sin(15 * rack.age);
  if (a > 0.002) {
    pen.save();
    pen.globalAlpha = a;
    if (!L.section) rowLabels(L, f);
    pen.translate(0, 450);
    pen.rotate((1 - p + f.turnText) * 0.28 + f.wind * 0.012);
    const m = 1 + 0.016 * f.breath - 0.22 * (1 - p) + 0.22 * f.transfer;
    pen.scale(m, m);
    pen.translate(0, -450);
    pen.translate(0, settle * 12 + sin((1 - p) * pi) * 76);
    if (L.section) instruments(L, f);
    else sourceTable(L, f);
    pen.restore();
  }
  pen.save();
  pen.globalAlpha = smooth(0.19, 0.89, p);
  pen.translate(0, 450);
  pen.rotate((1 - p) * 0.51 + f.wind * 0.012);
  pen.translate(0, -450);
  drawLens(f, L);
  pen.restore();
}
