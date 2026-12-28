function calibrationKey(f) {
  const b = adjust,
    Z = f.bench;
  const animated =
    !preferred.matches &&
    (['compressor', 'motion'].includes(selectedKey()) ||
      (!render.surfaces && selectedKey() === 'colour'));
  return [
    b.rev,
    animated ? Math.round(time * 50) : 0,
    Math.round(b.focus * 120),
    Math.round(b.tab * 120),
    Math.round(b.grip * 50),
    Math.round(b.rotation * 1400),
    Math.round(Z.iris * 400),
    Math.round(Z.roll * 280),
    Math.round(Z.blink * 180),
    Math.min(60, Math.round(b.sweep * 60))
  ].join();
}
function benchTitle(str, x, y, height, limit, glow = 8, gap = 0.146) {
  const run = typeset(titleFace.family, str, 100 * gap);
  const k = Math.min(height / run.height, limit / run.width);
  pen.save();
  pen.translate(x, y);
  pen.scale(k, k);
  pen.font = '100px "oranienbaum", serif';
  pen.fillStyle = palette.bone;
  for (const letter of run.letters) {
    pen.shadowColor = opacity(palette.hot, 0.64);
    pen.shadowBlur = (glow * ink.height) / g.h;
    pen.fillText(letter.char, letter.x, run.height * 0.5);
    pen.shadowColor = palette.peach;
    pen.shadowBlur = (2.2 * ink.height) / g.h;
    pen.fillText(letter.char, letter.x, run.height * 0.5);
  }
  pen.restore();
}
function benchNav(L, peak) {
  const R = L.r - 77;
  for (const [i, t] of L.tabs.entries()) {
    const lit = i === adjust.panel,
      hot = adjust.over === 'tab' + i;
    pen.save();
    pen.translate(t.x, t.y);
    pen.rotate(-t.a);
    const cell = 1.56 * cut(L.u, 0.71, 1.14);
    stamp('under' + i + lit + hot, 0, 0, 200, 60, () =>
      curvedWord(
        t.label,
        -R,
        cell,
        1.12,
        lit ? palette.bone : hot ? palette.peach : '#cf9285',
        lit ? 6 : 2
      )
    );
    pen.restore();
  }
  const theta = Math.asin(((adjust.tab - 1) * L.spread) / L.r);
  const extent = letterWidth(panels[adjust.panel], 1.56 * cut(L.u, 0.71, 1.14), 1.12) / 2 + 17;
  for (const d of [-1, 1]) {
    const a = theta + (d * extent) / R;
    pen.save();
    pen.translate(sin(a) * R, 790 - L.r + R * cos(a));
    pen.rotate(-a);
    stamp('carrier' + d, 0, 0, 40, 52, () =>
      stroke(
        (c) => {
          c.moveTo(-d * 8, -15);
          c.lineTo(0, -15);
          c.lineTo(0, 15);
          c.lineTo(-d * 8, 15);
        },
        '#ff8376',
        1.95,
        6
      )
    );
    pen.restore();
  }
  if (g.minimal) return;
  const origin = Math.asin(cut(-peak / L.r, -0.96, 0.96));
  for (let n = -18; n <= 18; n++) {
    if (!n) continue;
    const a = origin + 5 * RAD * n,
      xx = (L.r + 63) * sin(a);
    if (abs(xx) > L.w * 0.5 || abs(a) > 1.25) continue;
    const y = 790 - L.r + (L.r + 65) * cos(a);
    pen.save();
    pen.translate(xx, y);
    pen.rotate(-a);
    textMark((n < 0 ? '-' : '+') + z2(abs(n) * 5), 0, 0, 12.4, palette.peach, 0.41);
    if (n % 3 === 0) pointer(0, -19, pi, 5, palette.mid);
    pen.restore();
  }
}
function drawSetting(k, lit, hot, roll = 0) {
  const name = setDefs[k][0],
    val = settingName(k);
  const amount = lit ? 1 : hot ? 0.89 : 0.7;
  const col = lit ? palette.bone : hot ? palette.peach : '#e3aaa0';
  line(name, 0, -22, 1.16, 1.65, lit ? palette.peach : palette.mid, 2, lit ? 1 : 0.92);
  pen.translate(0, 11);
  const active = readValue(k);
  if (g.minimal && k === 'colour') {
    line(val, 0, 0, Math.min(1.63, 180 / letterWidth(val, 1, 0.65)), 0.65, col, lit ? 5 : 1.6);
  } else if (k === 'colour') {
    // A row of slots, from the deepest oxide to the exposed paper.
    for (let i = 0; i < 17; i++) {
      const colour = i < 11 ? palette.hot : palette.bone;
      const x = (i - 8) * 6.7 + roll * adjust.dir * 3.35;
      pen.fillStyle = opacity(colour, i < 11 ? 0.18 + i * 0.068 : 0.44 + (i - 11) * 0.11);
      pen.fillRect(x - 2.15, -9, 4.3, 18);
    }
  } else if (binary(k) && !g.minimal) {
    const gap = k === 'motion' ? 28 : 9;
    textMark(val, -21, 0, 21, col, lit ? 1 : 0.93, 'center', lit ? 3 : 1);
    const x = gap + 26;
    for (let j = 0; j < 12; j++) {
      const here = j < 6 === !active;
      pen.fillStyle = opacity(here ? palette.hot : palette.mid, here ? 0.54 : 0.25);
      pen.fillRect(x + (j - 6) * 3.2, -6.5, 1.28, 13);
    }
    const xx = x + (active ? 15 : -19) + (active ? -34 : 34) * roll;
    pen.shadowColor = palette.hot;
    pen.shadowBlur = (8 * ink.height) / g.h;
    pen.fillStyle = active ? palette.bone : palette.mid;
    pen.fillRect(xx - 1.6, -10, 3.2, 20);
    return;
  } else {
    const size = Math.min(1.63, 139 / letterWidth(val, 1, 0.65));
    if (roll > 0) {
      const offset = adjust.dir * roll;
      for (const [text, x, a] of [
        [val, offset, 1 - roll],
        [adjust.prior, offset - adjust.dir, roll]
      ]) {
        if (!text || a < 0.01) continue;
        pen.save();
        pen.translate(48 * x, 0);
        pen.scale(1 - abs(x) * 0.68, 1);
        line(text, 0, 0, Math.min(1.63, 139 / letterWidth(text, 1, 0.65)), 0.65, col, 0, a);
        pen.restore();
      }
    } else line(val, 0, 0, size, 0.65, col, lit ? 5 : 1.6, 0.96);
  }
  if (service(k) && k !== 'routes') {
    const a = Math.min(139, letterWidth(val, 1.63, 0.65)) / 2 + 13;
    pen.fillStyle = palette.peach;
    pen.shadowColor = palette.ember;
    pen.shadowBlur = 8;
    pen.fillRect(-a - 2, -2.25, 4.5, 4.5);
    return;
  }
  if (g.minimal) {
    if (hot || lit) {
      pen.fillStyle = lit ? palette.hot : palette.mid;
      pen.fillRect(-16, 16, 32, 1.5);
    }
    return;
  }
  const width = k === 'colour' ? 60 : Math.min(69, letterWidth(val, 1.63, 0.65) / 2);
  for (const dir of [-1, 1]) {
    for (let n = 0; n < 9; n++) {
      const x = dir * (width + 10 + 3.4 * n) + 3.4 * mod(roll * 5, 1) * sign(adjust.dir || 1);
      const h = (8.6 - 0.42 * n) * (1 - 0.1 * (n % 2));
      pen.fillStyle = opacity(palette.hot, (1 - n * 0.092) * amount);
      pen.fillRect(x - 0.65, -h, 1.3, 2 * h);
    }
  }
}
function sideBank(f) {
  const { L, roll, iris } = f.bench;
  for (const ctrl of L.wings) {
    const { key: k, x, y } = ctrl;
    const lit = f.bench.key === k,
      hot = adjust.over === k;
    const turn = adjust.direction * roll * (f.bench.leaving ? -0.22 : 0.34);
    const u = L.narrow ? Math.min(L.w < 505 ? 0.72 : 0.84, ctrl.h / 65) : L.u;
    const dy = (1 - iris) * 24;
    pen.save();
    pen.translate(0, L.cy);
    pen.rotate(turn * sign(x) + 0.009 * f.wind);
    pen.translate(x * (1 + (1 - iris) * 0.31 + 0.007 * f.breath), y - L.cy + dy);
    const recoil = lit ? 1 - smooth(0, 0.27, adjust.press) : 0;
    pen.scale(u * (1 - 0.05 * recoil), u * (1 + 0.07 * recoil));
    const key = 'bank' + k + settingName(k) + lit + hot;
    if (lit && adjust.press < 0.166 && adjust.prior)
      drawSetting(k, lit, hot, 1 - smooth(0, 0.166, adjust.press));
    else
      stamp(
        key,
        0,
        0,
        255,
        86,
        () => drawSetting(k, lit, hot),
        Math.max(1.48, (ink.height / g.h) * 1.1)
      );
    pen.restore();
  }
}
function graduation(n) {
  const angle = (i) => (i / Math.max(1, n - 1) - 0.5) * pi * 1.35;
  const start = n === 1 ? -2.13 : angle(0),
    last = n === 1 ? 2.13 : angle(n - 1);
  lensStroke(216, 0, 2 * pi, '#6a2829', 1);
  lensStroke(221, start, last, '#8e423a', 1);
  const cuts = n < 2 ? 80 : (n - 1) * Math.max(4, Math.round(115 / (n - 1)));
  for (let i = 0; i <= cuts; i++) {
    const a = start + ((last - start) * i) / cuts;
    lensGuide(a, 223, 227 + (i % 5 === 0 ? 4 : 0), '#94423e', 0.98);
  }
  for (let i = 0; i < n; i++) {
    const a = n === 1 ? 0 : angle(i);
    lensGuide(a, 217, 236, palette.peach, 1.5);
    if (n > 14 && i % 2) continue;
    textMark(z2(i + 1), ...radialPoint(0, 0, 249, a), 13.3, palette.peach, 0.8);
  }
  for (let j = -38; j <= 38; j++) {
    const major = j % 10 === 0;
    lensGuide(
      pi + j * 0.02,
      212,
      major ? 226 : 217,
      major ? '#c9665b' : '#743230',
      major ? 1.32 : 1
    );
  }
}
function irisScale(f) {
  const z = f.bench,
    n = choiceCount(z.key),
    position = z.leaving ? adjust.former : adjust.focus;
  if (g.minimal) {
    const reading = settingPosition(z.key);
    if (!reading) return;
    pen.save();
    pen.globalAlpha *= 1 - z.roll;
    pen.rotate(z.yaw + 0.21 * adjust.rotation);
    choiceMarks(n, position, 216, -0.675 * pi, 0.675 * pi);
    pen.restore();
    // The empty sources scope already prints this reading inside the glass.
    if (z.section !== 1 || adjust.bank.records.length)
      textMark(reading, 0, 232, 17.5, palette.peach, 0.83 * (1 - z.roll));
    return;
  }
  const angle = n <= 1 ? 0 : (position / (n - 1) - 0.5) * pi * 1.35;
  pen.save();
  pen.rotate(z.yaw + 0.21 * adjust.rotation);
  stamp(
    'caliper' + n,
    0,
    0,
    537,
    537,
    () => graduation(n),
    Math.max(1.36, (ink.height / g.h) * 1.1)
  );
  pen.rotate(angle);
  stamp('witness', 0, -220, 44, 74, () => {
    stroke(
      (c) => {
        c.moveTo(0, -13);
        c.lineTo(0, 19);
      },
      palette.hot,
      3,
      11
    );
    stroke(
      (c) => {
        c.moveTo(0, -14);
        c.lineTo(0, 20);
      },
      palette.bone,
      1.3,
      4
    );
    pointer(0, 23, pi, 8, palette.peach);
  });
  pen.restore();
}
function paintSettings(f) {
  const { L, iris, roll, blink, size, centre } = f.bench;
  if (iris < 0.001) return;
  pen.save();
  pen.globalAlpha = iris;
  pen.translate(0, 23 * (1 - iris));
  benchNav(L, f.crest);
  const label = f.bench.section === 3 ? 'NETWORK' : 'SETTINGS';
  stamp('benchTitle' + label, 0, L.narrow ? 41 : 73, 510, 108, () =>
    benchTitle(label, 0, 0, L.narrow ? 25 : 43, 440, 13, 0.175)
  );
  pen.save();
  pen.globalAlpha *= 1 - roll;
  sideBank(f);
  pen.restore();
  pen.restore();
  pen.save();
  pen.globalAlpha = iris;
  pen.translate(0, centre);
  pen.scale(size, size);
  if (!render.surfaces) proofIris(f);
  irisScale(f);
  pen.globalAlpha *= cut(1 - roll) * (1 - smooth(0.36, 0.68, blink));
  const aperture = 1 - 0.59 * roll - 0.18 * blink;
  pen.scale(aperture, aperture);
  pen.translate(0, blink * 6);
  instrument(f);
  pen.restore();
}
function displayTitle(id) {
  return films[id]?.name || 'TAKT';
}
const ratios = [1, 2.5, 5],
  thresholds = [1, 0.25, 0.08],
  gain = [1, 1.6, 2.4];
function response(db, i) {
  const knee = 20 * Math.log10(thresholds[i]);
  return Math.min(
    0,
    Math.min(db, knee) + Math.max(db - knee, 0) / ratios[i] + 20 * Math.log10(gain[i])
  );
}
function scopeDot(x, y) {
  stamp('photon', x, y, 34, 34, () => {
    const bloom = pen.createRadialGradient(0, 0, 0, 0, 0, 16);
    for (const [t, col] of [
      [0, palette.bone],
      [0.14, palette.peach],
      [0.34, opacity(palette.hot, 0.5)],
      [1, opacity(palette.ember, 0)]
    ])
      bloom.addColorStop(t, col);
    pen.fillStyle = bloom;
    pen.fillRect(-16, -16, 32, 32);
    pen.fillStyle = palette.bone;
    pen.fillRect(-1.5, -1.5, 3, 3);
  });
}
function responseScope() {
  const i = option.compressor,
    level = preferred.matches ? 0.65 : 0.68 + 0.26 * sin(time * 2.7) + 0.043 * sin(time * 9.1);
  stamp('response' + i, 0, -36, 289, 199, () => {
    for (let n = 0; !g.minimal && n < 5; n++) {
      const x = -86 + n * 43,
        y = 68 - n * 34;
      stroke(
        (p) => {
          p.moveTo(-86, y);
          p.lineTo(86, y);
          p.moveTo(x, 68);
          p.lineTo(x, -68);
        },
        '#693032',
        0.85
      );
      textMark(-48 + n * 12, -94, y, 11.3, palette.peach, 0.73, 'right');
      textMark(-48 + n * 12, x, 80, 11.3, palette.peach, 0.73);
    }
    textMark('dB', 107, 79, 11, palette.peach, 0.82);
    stroke(
      (p) => {
        p.moveTo(-86, 68);
        p.lineTo(86, -68);
      },
      '#b15851',
      1
    );
    stroke(
      (p) => {
        for (let j = 0; j <= 96; j++)
          p.lineTo(-86 + (172 * j) / 96, -68 - (response(-48 + j / 2, i) * 136) / 48);
      },
      palette.hot,
      2.8,
      7
    );
    stroke(
      (p) => {
        for (let j = 0; j <= 96; j++)
          p.lineTo(-86 + (172 * j) / 96, -68 - (response(-48 + j / 2, i) * 136) / 48);
      },
      palette.bone,
      1.15
    );
  });
  const x = -86 + 172 * level,
    y = -104 - (response(-48 + 48 * level, i) * 136) / 48;
  scopeDot(x, y);
}
function monitorImage(id, x, y, w, h, mode = 0) {
  const cellW = tileW,
    cellH = tileH;
  const aspect = filmAspect(id);
  const scale = mode === 2 ? Math.max(w / aspect, h) : Math.min(w / aspect, h);
  const dw = scale * aspect,
    dh = scale;
  const sw = Math.min(cellW, cellH * aspect) * 0.975,
    sh = sw / aspect;
  pen.save();
  pen.fillStyle = '#060304';
  pen.fillRect(x - w / 2, y - h / 2, w, h);
  pen.beginPath();
  pen.rect(x - w / 2, y - h / 2, w, h);
  pen.clip();
  printPhoto(
    pen,
    artCell(id).print,
    0.5 * cellW - sw / 2,
    0.5 * cellH - sh / 2,
    sw,
    sh,
    x - dw / 2,
    y - dh / 2,
    dw,
    dh
  );
  pen.globalCompositeOperation = 'multiply';
  pen.fillStyle = '#fc9a72';
  pen.fillRect(x - w / 2, y - h / 2, w, h);
  pen.globalCompositeOperation = 'source-over';
  pen.fillStyle = '#26050833';
  for (let n = 0; n < h; n += 2.05) pen.fillRect(x - w / 2, y - h / 2 + n, w, 0.8);
  pen.restore();
}
function pictureScope() {
  const ar = cut(innerWidth / innerHeight, 0.98, 2.6);
  const w = Math.min(226, 141 * ar),
    h = w / ar,
    mode = option.picture;
  stamp('crop' + showId + mode, 0, -33, 290, 210, () => {
    monitorImage(showId, 0, 0, w, h, mode);
    stroke(
      (p) => {
        for (const d of [-1, 1])
          for (const s of [-1, 1]) {
            const x = d * (w / 2 + 4),
              y = s * (h / 2 + 4);
            p.moveTo(x - 12 * d, y);
            p.lineTo(x, y);
            p.lineTo(x, y - 12 * s);
          }
      },
      palette.peach,
      1.3,
      4
    );
    for (const d of [-1, 1]) {
      pen.fillStyle = palette.hot;
      pen.fillRect(-0.65, d * (h / 2 + 6), 1.3, 8 * d);
      pen.fillRect(d * (w / 2 + 6), -0.65, 8 * d, 1.3);
    }
  });
}
function nextScope() {
  const n = episodes[showId] || 1,
    limit = films[showId].chapters?.length || films[showId].title.count || 2;
  const go = option.autoplay && n < limit;
  stamp('lead' + n + '-' + limit + go, 0, -31, 282, 172, () => {
    for (const d of [-1, 1]) {
      const x = 65 * d;
      pen.save();
      pen.globalAlpha *= d > 0 && !go ? 0.35 : 1;
      for (let i = -3; !g.minimal && i <= 3; i++)
        for (const j of [1, -1]) {
          pen.fillStyle = opacity(palette.hot, 0.78);
          pen.fillRect(x + 12 * i - 2, 44 * j - 1.6, 5.6, 3.8);
        }
      stroke((p) => p.rect(x - 44, -35, 88, 70), '#ab524c', 1);
      textMark(
        d > 0 && n >= limit ? 'END' : 'E' + z2(n + Number(d > 0)),
        x,
        0,
        22,
        palette.bone,
        0.95,
        'center',
        5
      );
      pen.restore();
    }
    if (go) {
      stroke(
        (p) => {
          p.moveTo(-16, 0);
          p.lineTo(12, 0);
        },
        palette.hot,
        1.5,
        5
      );
      pointer(14, 0, pi / 2, 8, palette.peach);
    } else {
      pen.fillStyle = palette.peach;
      pen.fillRect(-4, -9, 2, 18);
      pen.fillRect(2, -9, 2, 18);
    }
  });
}
function motionScope() {
  const k = preferred.matches ? 0 : time;
  stamp('motion', 0, -32, 282, 172, () => {
    for (let j = 0; j < 4; j++) {
      stroke(
        (p) => {
          for (let x = -121; x <= 121; x++) {
            const a = cut((x + 120) / 238);
            const y = 49 - 87 * (1 - Math.exp(-a * 5.2) * cos(14 * a));
            p.lineTo(x, y + j * 3);
          }
        },
        j === 0 ? palette.peach : opacity(palette.hot, 0.32 - j * 0.065),
        1.65,
        j === 0 ? 6 : 0
      );
    }
  });
  const a = preferred.matches ? 1 : cut(mod(k, 2.22) / 1.41);
  scopeDot(-120 + 238 * a, 17 - 87 * (1 - Math.exp(-a * 5.2) * cos(14 * a)));
}
function sourceScope() {
  const { rows, count, best } = adjust.score;
  const key =
    'distribution' +
    [
      selectedKey(),
      adjust.bank.records.length,
      showId,
      ...prefs,
      count,
      best?.id,
      rows.length,
      settingName('resolution'),
      settingName('group'),
      settingName('studio'),
      option.wide,
      option.packs
    ].join('-');
  stamp(key, 0, -33, 296, 207, () => {
    const start = -108;
    for (let i = 0; (!g.minimal || rows.length) && i < 55; i++) {
      const x = start + 4 * i;
      const r = rows[Math.floor((rows.length * i) / 55)];
      const h = r ? Math.min(64, 5 + Math.sqrt(r.seeds || 0) * 3.5) : 1;
      const weight = 0.78 + 0.22 * sin(i * 0.27);
      pen.fillStyle = opacity(palette.hot, weight);
      pen.fillRect(x - 1, 15 - h, 2, h);
      pen.fillStyle = palette.peach;
      pen.fillRect(x - 1, 14 - h, 2, 1.55);
      pen.fillStyle = opacity(palette.ember, 0.23);
      pen.fillRect(x - 1, 19, 2, h * 0.33);
    }
    if (!adjust.bank.records.length) {
      const k = selectedKey();
      textMark(setDefs[k][0], 0, -60, 14, palette.peach, 0.95);
      for (let j = 0; !g.minimal && j < choiceCount(k); j++) {
        const x = (j - (choiceCount(k) - 1) / 2) * Math.min(32, 202 / choiceCount(k));
        const active = j === readValue(k);
        pen.fillStyle = active ? palette.bone : palette.mid;
        pen.fillRect(x - 1.6, active ? -29 : -14, 3.2, active ? 37 : 22);
      }
      textMark(settingPosition(k), 0, 59, 20, palette.bone);
      return;
    }
    textMark('SEEDS', 0, -72, 13, palette.peach, 0.94);
    textMark(
      z2(count) + ' / ' + z2(adjust.bank.records.length),
      0,
      59,
      20,
      palette.bone,
      1,
      'center',
      4
    );
  });
}
function serviceScope(k, section) {
  const progress = preferred.matches ? 1 : smooth(0, 0.84, adjust.sweep);
  const channel = settingsBanks[section].flat().indexOf(k);
  stamp('service' + channel + '-' + section + '-' + option.search, 0, -34, 290, 200, () => {
    const r = 86;
    const paintLead = (a, level) => {
      const xy = radialPoint(0, 0, r, a);
      stroke(
        (p) => {
          p.moveTo(...radialPoint(0, 0, 24, a));
          p.lineTo(...xy);
        },
        level ? palette.hot : '#853c37',
        level ? 2 : 1,
        level ? 6 : 0
      );
      pen.fillStyle = level ? palette.bone : palette.mid;
      pen.fillRect(xy[0] - 2.5, xy[1] - 2.5, 5, 5);
    };
    lensStroke(r, 0, pi * 2, '#733135', 0.95);
    lensStroke(23, 0, pi * 2, '#bb5a4f', 1.25);
    for (let i = 0; i < 6; i++) paintLead((i * pi) / 3 + pi / 6, i === channel);
    textMark(z2(channel + 1), 0, 0, 16, palette.bone);
  });
  const a = (channel * pi) / 3 + pi / 6;
  scopeDot(...radialPoint(0, -34, 23 + 63 * progress, a));
}
function instrument(f) {
  const { key: k, section } = f.bench,
    choice = settingName(k);
  let reading = setDefs[k][0];
  switch (k) {
    case 'uiMode':
      stamp('mode' + choice, 0, -31, 295, 182, () => {
        pen.translate(0, -7);
        pen.scale(0.82, 0.82);
        for (let n = -17; n <= 17; n++) {
          const a = (n * 9) / 340;
          const h = g.minimal ? 6 : n % 5 ? 10 : 24;
          pen.save();
          pen.translate(...radialPoint(0, 340, 355, a));
          pen.rotate(a);
          pen.fillStyle = palette.mid;
          pen.fillRect(-0.7, -h, 1.4, h);
          pen.restore();
        }
        const path = new Path2D(tracePath(340, 161));
        pen.lineWidth = 3;
        pen.strokeStyle = pen.shadowColor = palette.hot;
        pen.shadowBlur = 10;
        pen.stroke(path);
        pen.lineWidth = 1.3;
        pen.strokeStyle = palette.bone;
        pen.stroke(path);
      });
      break;
    case 'uiScale':
    case 'curvature': {
      // Reconstruct the loaded aperture, including the actual two radii.
      const ratio = Math.min(248 / g.w, 145 / g.h);
      const width = g.w * ratio,
        height = g.h * ratio;
      pen.save();
      pen.translate(0, -31);
      stroke((c) => c.rect(-width / 2, -height / 2, width, height), '#713437', 1);
      pen.beginPath();
      pen.rect(-width / 2, -height / 2, width, height);
      pen.clip();
      for (const [radius, y] of [
        [g.r, 116],
        [g.r2, g.mid]
      ]) {
        const cy = (y + radius - 450) * ratio;
        const arc = radius * ratio;
        const theta = Math.asin(Math.min(1, width / (2 * arc)));
        stroke((c) => c.arc(0, cy, arc, -pi / 2 - theta, -pi / 2 + theta), palette.hot, 1.5, 4);
        for (let i = -10; !g.minimal && i <= 10; i++) {
          const a = (i * theta) / 10;
          stroke(
            (c) => {
              c.moveTo(...radialPoint(0, cy, arc + 1, a));
              c.lineTo(...radialPoint(0, cy, arc + (i % 5 === 0 ? 8 : 4), a));
            },
            palette.peach,
            1
          );
        }
      }
      textMark('T A K T', 0, -2, Math.max(10, 110 * ratio), palette.bone);
      pen.restore();
      reading =
        k === 'uiScale' ? Math.round(g.w) + ' × ' + Math.round(g.h) : 'R   ' + Math.round(g.r);
      break;
    }
    case 'colour':
      reading = phosphorInk();
      break;
    case 'compressor': {
      const i = option.compressor;
      reading = ratios[i] + ':1   /   ' + [0, -12, -22][i] + ' dB';
      responseScope();
      break;
    }
    case 'language': {
      const name = displayTitle(showId);
      stamp('catalog' + name, 0, -35, 294, 190, () => {
        textMark('TMDB', 0, -55, 14.2, palette.peach, 0.9);
        benchTitle(name, 0, 0, 21, 242, 6, 0.086);
        textMark(films[showId].title.year || '—', 0, 46, 16, palette.peach, 0.96);
      });
      reading = option.language ? 'РУССКИЙ' : 'ENGLISH';
      break;
    }
    case 'picture':
      reading = innerWidth + ' × ' + innerHeight;
      pictureScope();
      break;
    case 'motion':
      motionScope();
      break;
    case 'autoplay':
      nextScope();
      break;
    default:
      if (section === 1) {
        sourceScope();
        const match = adjust.score.best;
        reading =
          match && adjust.score.count
            ? (match.res ? match.res + 'p  /  ' : '') + match.codec
            : setDefs[k][0];
      } else {
        reading = serviceReading(k);
        serviceScope(k, section);
      }
  }
  stamp('centre' + k + choice + reading, 0, 95, 327, 104, () => {
    benchTitle(choice, 0, -12, 31, 245, 8, 0.112);
    textMark(reading, 0, 26, 14.4, palette.peach, 0.88);
  });
}
function proofIris(f) {
  const z = f.bench;
  pen.save();
  pen.rotate(z.rotation);
  stamp('shutter', 0, 0, 448, 448, () => {
    const g = pen.createRadialGradient(0, 0, 162, 0, 0, 210);
    g.addColorStop(0, '#2c0d0e');
    g.addColorStop(0.47, '#481319');
    g.addColorStop(1, '#0e070a');
    pen.fillStyle = g;
    pen.beginPath();
    pen.arc(0, 0, 209, 0, pi * 2);
    pen.fill();
    for (let i = 0; i < 12; i++) {
      pen.rotate(pi / 6);
      stroke(
        (p) => {
          p.moveTo(0, -169);
          p.lineTo(119, -169);
        },
        '#9c4741',
        0.88
      );
    }
    lensStroke(208, 0, pi * 2, '#9b3b40', 1);
  });
  pen.restore();
  const iris = 1 - z.blink * 0.24 - z.roll * 0.54;
  pen.save();
  pen.scale(iris, iris);
  stamp('proof-glass', 0, 0, 370, 370, () => {
    const glow = pen.createRadialGradient(-13, -30, 29, 0, 0, 170);
    glow.addColorStop(0, '#2d0b11');
    glow.addColorStop(0.65, '#100307');
    glow.addColorStop(1, '#320b0d');
    pen.fillStyle = glow;
    pen.beginPath();
    pen.arc(0, 0, 170, 0, 2 * pi);
    pen.fill();
    lensStroke(170, 0, 2 * pi, '#b0594b', 1.2);
    if (g.minimal) return;
    for (let x = -120; x <= 120; x += 20)
      for (let y = -120; y <= 80; y += 20) {
        if (Math.hypot(x, y - 30) > 150) continue;
        pen.fillStyle = '#803832';
        pen.fillRect(x, y - 30, 1, 1);
      }
  });
  if (z.key === 'colour') {
    pen.translate(0, -38);
    pen.rotate(0.11 * sin(time * 0.8) + z.rotation);
    stamp('standing', 0, 0, 236, 236, () => {
      for (let j = 0; j < 28; j++) {
        const phase = (j * 2 * pi) / 28;
        stroke(
          (p) => {
            for (let t = 0; t <= 360; t++) {
              const a = t * RAD;
              const r =
                (70 + 23 * sin(3 * a + phase) + 19 * sin(2 * a - 2 * phase) + 3 * cos(5 * phase)) /
                1.16;
              p.lineTo(r * cos(a), r * sin(a));
            }
          },
          opacity(j % 4 ? palette.hot : palette.peach, 0.71),
          1.25,
          j % 4 ? 0 : 4
        );
      }
    });
  }
  pen.restore();
}
