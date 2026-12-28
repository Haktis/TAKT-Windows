// The glass comes round to the left and becomes the audio drum. The second
// dial carries three independently geared subtitle letters.
function fitTrackName(s, limit) {
  if (s.length <= limit) return s;
  const letters = Array.from(s);
  if (letters.length <= limit) return s;
  const tail = Math.floor(limit / 3);
  return letters.slice(0, limit - tail - 1).join('') + '…' + letters.slice(-tail).join('');
}
// Keep even wide fallback glyphs inside the glass, clear of the needle.
function trackCaption(title, y, size, width, colour) {
  pen.save();
  pen.font = size + 'px "pt-mono",monospace';
  pen.textAlign = 'center';
  pen.textBaseline = 'alphabetic';
  pen.fillStyle = colour;
  pen.fillText(title, 0, y + size * 0.35, width);
  pen.restore();
}
function audioWheel(f) {
  const r = rowSelected(),
    d = rack.drums[1],
    list = r.tracks[1],
    n = list.length;
  const engaged = rack.section === 1 || rack.hot === 'audio';
  const position = d.pos;
  const bright = engaged ? '#ffbf90' : '#d7825e';
  pen.save();
  if (!g.minimal) pen.rotate(-0.16 * d.pos);
  for (const a of [-pi * 0.5, pi * 0.5]) {
    lensStroke(205, a - 0.63, a + 0.63, '#a85440', 1.45);
    for (let i = -6; !g.minimal && i <= 6; i++)
      lensGuide(
        a + i * 0.1,
        207,
        i === 0 ? 222 : i % 3 === 0 ? 216 : 212,
        i ? '#995340' : '#ffc998',
        1.4
      );
  }
  pen.restore();
  if (g.minimal) choiceMarks(n, position, 211, pi / 2 - 0.45, pi / 2 + 0.45);
  for (const a of [-pi / 2, pi / 2]) {
    if (!g.minimal) lensGuide(a, 156, 215, bright, 1.35);
    pointer(...radialPoint(0, 0, 161, a), a, 11, bright);
  }
  if (n > 1) {
    for (let j of [-1, 1]) pointer(0, j * 206, j > 0 ? pi : 0, 11, bright);
  }
  for (let i = 0; i < n; i++) {
    const delta = mod(i - position + n * 0.5, n) - n * 0.5;
    const dist = abs(delta);
    if (dist > 1.45) continue;
    const [lang, title] = list[i];
    const mix = fitTrackName(title, 25);
    const y = Math.sin(delta * 1.17) * 131;
    const selected = 1 - smooth(0.16, 0.94, dist);
    pen.save();
    pen.translate(0, y);
    pen.scale(1 - 0.21 * (1 - selected), 0.43 + 0.57 * selected);
    pen.globalAlpha *= (0.45 + 0.55 * selected) * (1 - smooth(1.05, 1.45, dist));
    if (selected > 0.005) {
      pen.save();
      pen.globalAlpha *= selected;
      displayType(lang, 0, -12, 84, 226);
      trackCaption(mix, 49, 22, 266, '#ffb595');
      pen.restore();
    }
    if (selected < 0.99) {
      pen.globalAlpha *= 1 - selected;
      pen.scale(1, 1.66);
      trackCaption(lang + '  ' + fitTrackName(title, 19), 0, 21, 308, '#ffb79b');
    }
    pen.restore();
  }
}
function ring(r, color) {
  pen.beginPath();
  pen.arc(0, 0, r, 0, 2 * pi);
  pen.fillStyle = color;
  pen.fill();
}
function knobBody() {
  // Glass absorbs into the dark between the ticks. All three apertures share
  // a tint and a split line, without separate frames or specular bevels.
  ring(195, palette.dark);
  const haze = pen.createRadialGradient(0, 0, 13, 0, 0, 195);
  for (const [k, a] of [
    [0, 0.22],
    [0.47, 0.115],
    [0.88, 0.045],
    [1, 0.09]
  ])
    haze.addColorStop(k, opacity(palette.ember, a));
  ring(195, haze);
  lensStroke(195, 0, pi * 2, opacity(palette.hot, 0.39), 1.2);
  if (!g.minimal) lensStroke(201, sweepStart, sweepEnd, opacity(palette.hot, 0.52), 1.1);
  pen.fillStyle = opacity(palette.dark, 0.73);
  pen.fillRect(-112, -51, 224, 102);
  for (let i = -1; i <= 1; i++) {
    const x = i * 72;
    pen.fillStyle = ramp(-48, 96, [
      [0, opacity(palette.ember, 0.02)],
      [0.48, opacity(palette.hot, 0.16)],
      [1, opacity(palette.ember, 0.03)]
    ]);
    pen.fillRect(x - 34, -48, 68, 96);
  }
  for (const x of [-36, 36]) {
    pen.fillStyle = opacity(palette.hot, 0.42);
    pen.fillRect(x - 0.65, -48, 1.3, 96);
  }
  for (const y of [-50, 49]) {
    pen.fillStyle = opacity(palette.hot, 0.2);
    pen.fillRect(-111, y, 222, 1);
  }
}
function bulb(c, diff, compression) {
  stamp(
    'bulb' + c,
    0,
    0,
    76,
    105,
    () => {
      pen.font = '84px "pt-mono",monospace';
      pen.textAlign = 'center';
      pen.shadowColor = palette.ember;
      pen.shadowBlur = 14;
      pen.fillStyle = palette.light;
      pen.fillText(c, 0, 29);
      pen.shadowBlur = 4;
      pen.fillStyle = palette.bone;
      pen.fillText(c, 0, 29);
      pen.shadowBlur = 0;
      pen.fillStyle = opacity(palette.dark, 0.2);
      for (let i = -34; i < 37; i += 3.5) pen.fillRect(-34, i, 68, 0.75);
    },
    1.65,
    [
      0.055,
      cut(0.5 + (-47 - 97 * diff) / (105 * compression)),
      0.945,
      cut(0.5 + (47 - 97 * diff) / (105 * compression))
    ]
  );
}
function subtitleKnob() {
  const q = rowSelected(),
    d = rack.drums[2],
    list = q.tracks[2],
    n = list.length;
  const fraction = d.pos / Math.max(1, n - 1),
    angle = needle(fraction);
  const stress = cut(-d.pos * 1.8);
  const bright = rack.section === 2 || rack.hot === 'sub';
  stamp('knob', 0, 0, 428, 428, knobBody, 1.65);
  pen.save();
  pen.rotate(angle);
  if (!g.minimal)
    stamp(
      'ridges',
      0,
      0,
      408,
      408,
      () => {
        stroke(
          (c) => {
            for (let i = 0; i < 180; i++) lensRule((i * pi) / 90, 184, i % 5 ? 189 : 194);
          },
          opacity(palette.hot, 0.5),
          1.32
        );
      },
      1.55
    );
  const ink = bright ? palette.bone : palette.peach;
  stamp(
    'needle' + bright,
    0,
    -184,
    42,
    81,
    () => {
      stroke(
        (c) => {
          c.moveTo(0, -20);
          c.lineTo(0, 27);
        },
        palette.hot,
        3.8,
        11
      );
      stroke(
        (c) => {
          c.moveTo(0, -21);
          c.lineTo(0, 27);
        },
        ink,
        2.4
      );
      pointer(0, 27, pi, 9, ink);
    },
    1.55
  );
  pen.restore();
  if (g.minimal) choiceMarks(n, d.pos, 210, sweepStart, sweepEnd);
  for (let i = 0; !g.minimal && i < n; i++) {
    const a = needle(i / Math.max(1, n - 1));
    lensGuide(
      a,
      210,
      !i || i === n - 1 ? 235 : i % 5 === 0 ? 230 : 224,
      i === q.values[2] ? palette.bone : palette.mid,
      i === q.values[2] ? 2.85 : 1.55
    );
  }
  if (!g.minimal || stress)
    lensGuide(sweepStart - 0.014, 209, 238, stress ? palette.bone : palette.peach, 2.15);
  // A fast turn advances whole letters through the mask. Short phase offsets
  // between the shafts keep the left, centre and right drums distinct.
  for (let i = 0; i < 3; i++) {
    const x = (i - 1) * 72;
    const v = d.pos + 0.009 * (1 - i) * cut(d.vel, -19, 19);
    pen.save();
    pen.translate(x, 0);
    pen.beginPath();
    pen.rect(-34, -47, 68, 94);
    pen.clip();
    for (let j = Math.floor(v); j <= Math.ceil(v); j++) {
      if (j < 0 || j >= n) continue;
      const diff = j - v;
      pen.save();
      pen.translate(0, 97 * diff);
      pen.scale(1, 1 - 0.23 * abs(diff));
      bulb(list[j][0][i], diff, 1 - 0.23 * abs(diff));
      pen.restore();
    }
    pen.fillStyle = opacity(palette.dark, 0.68);
    pen.fillRect(-35, -1, 70, 2.4);
    pen.fillStyle = opacity(palette.light, 0.22);
    pen.fillRect(-34, 1, 68, 1);
    pen.restore();
  }
  const style = fitTrackName(list[q.values[2]][1], 25);
  if (style) trackCaption(style, 83, 18.3, 214, palette.peach);
  else
    stroke(
      (c) => {
        c.moveTo(-14, 98);
        c.lineTo(14, 98);
      },
      palette.shadow,
      1.5
    );
}
function syncRail(L, i) {
  const { limit } = offsetSpec(i),
    q = rowSelected(),
    off = i === 2 && !q.values[2],
    value = off ? 0 : q.delay[i];
  const track = railY(L),
    cx = i === 1 ? L.audio : L.sub;
  const half = L.wheel * 0.61;
  pen.save();
  pen.translate(cx, track);
  if (off) pen.globalAlpha *= 0.39;
  const over = rack.hot === 'delay' + i;
  const light = over ? '#ffdfbb' : '#ca8874';
  stroke(
    (c) => {
      c.moveTo(-half, 0);
      c.lineTo(half, 0);
    },
    '#833b31',
    1.08
  );
  if (!g.minimal)
    stroke(
      (c) => {
        for (let n = -20; n <= 20; n++) {
          const x = (n * half) / 20,
            h = n === 0 ? 9 : n % 5 === 0 ? 6 : 2.6;
          c.moveTo(x, -h);
          c.lineTo(x, h);
        }
      },
      '#ac6350',
      1.04
    );
  const x = (value / limit) * half;
  if (value)
    stroke(
      (c) => {
        c.moveTo(0, 0);
        c.lineTo(x, 0);
      },
      '#fa7755',
      2.2
    );
  stroke(
    (c) => {
      c.moveTo(x, -10);
      c.lineTo(x, 10);
    },
    '#ffdab2',
    2
  );
  textMark('−', -half - 18, 0, 20 * L.u, light);
  textMark('+', half + 18, 0, 20 * L.u, light);
  textMark((off ? '--' : signed(value)) + ' ms', 0, 33, 17.8 * L.u, light);
  pen.restore();
}
function railY(L) {
  return L.cy + Math.max(201, 0.99 * L.wheel) + 27;
}
function instruments(L, f) {
  const r = rowSelected();
  titleStamp(L);
  pointer(-L.w * 0.04, 824, pi / 2, rack.hot === 'play' ? 28 : 23, palette.bone);
  printFile(-L.w * 0.04, 170, L.w * 0.69, L.u);
  for (const i of [1, 2]) {
    const x = i === 1 ? L.audio : L.sub,
      y = L.cy - Math.max(164, L.wheel * 0.865);
    const hot = rack.section === i;
    textMark(
      i === 1 ? 'A U D I O' : 'S U B T I T L E S',
      x,
      y,
      16 * L.u,
      hot ? '#ffccaf' : '#e29b83'
    );
    const [, , codec, channels] = r.tracks[i][r.values[i]];
    const format = [codec, channels].filter(Boolean).join(' ');
    const reading = [trackPosition(r, i), format].filter(Boolean).join('   ·   ');
    textMark(reading, x, L.cy + L.wheel * 0.82, 16.8 * L.u, palette.peach, hot ? 0.98 : 0.8);
    syncRail(L, i);
  }
  pen.save();
  pen.translate(L.sub, L.cy);
  const ratio = L.wheel / 280;
  pen.scale(ratio, ratio);
  subtitleKnob();
  pen.restore();
}
