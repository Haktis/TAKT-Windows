// During the turn the meter sheds its markings and the same glass carries audio.
const sweepStart = -130 * RAD,
  sweepEnd = 130 * RAD;
const needle = (v) => sweepStart + cut(v) * (sweepEnd - sweepStart);
const glassImages = new Map();
const signed = (v) => (v > 0 ? '+' + v : String(v));
function lensArt(id, close) {
  const key = id * 2 + Number(close);
  if (glassImages.has(key)) return glassImages.get(key);
  const c = document.createElement('canvas');
  c.width = c.height = 896;
  const ctx = c.getContext('2d');
  ctx.setTransform(2, 0, 0, 2, 448, 448);
  ctx.beginPath();
  ctx.arc(0, 0, 190, 0, pi * 2);
  ctx.clip();
  const centre = [0.5, 0.46],
    cell = artCell(id),
    pic = cell.full || cell.print,
    sx = pic.width,
    sy = pic.height;
  const h = Math.max(close ? 505 : 402, (402 * sy) / sx),
    w = (h * sx) / sy;
  const x = cut(-centre[0] * w, 190 - w, -190);
  const y = cut(-centre[1] * h - 49, 190 - h, -190);
  ctx.fillStyle = '#160507';
  ctx.fillRect(-200, -200, 400, 400);
  printPhoto(ctx, pic, 4, 4, sx - 8, sy - 8, x, y, w, h);
  ctx.globalCompositeOperation = 'multiply';
  ctx.fillStyle = close ? '#dca697' : '#e4bfb0';
  ctx.fillRect(-200, -200, 400, 400);
  ctx.globalCompositeOperation = 'source-over';
  const fog = ctx.createLinearGradient(0, -190, 0, 190);
  for (const [t, tint] of [
    [0, '#1d0207ae'],
    [0.27, '#1c000031'],
    [0.4, '#20030652'],
    [0.62, '#090407ed'],
    [1, '#060204fa']
  ])
    fog.addColorStop(t, tint);
  ctx.fillStyle = fog;
  ctx.fillRect(-200, -200, 400, 400);
  const shade = ctx.createRadialGradient(0, -20, 62, 0, 0, 192);
  shade.addColorStop(0, '#0e010200');
  shade.addColorStop(0.82, '#29030684');
  shade.addColorStop(0.962, '#0c0204f4');
  shade.addColorStop(1, '#3b1211fa');
  ctx.fillStyle = shade;
  ctx.fillRect(-200, -200, 400, 400);
  ctx.fillStyle = '#18020622';
  for (let i = -190; i < 190; i += 2.25) ctx.fillRect(-195, i, 398, 0.78);
  glassImages.set(key, c);
  if (glassImages.size > 6) glassImages.delete(glassImages.keys().next().value);
  return c;
}
function lensStroke(r, from, to, color, width = 1, glow = 0) {
  if (abs(from - to) < 0.00001) return;
  stroke((c) => c.arc(0, 0, r, from - pi / 2, to - pi / 2, to < from), color, width, glow);
}
function lensRule(a, lo, hi) {
  pen.moveTo(lo * sin(a), -lo * cos(a));
  pen.lineTo(hi * sin(a), -hi * cos(a));
}
function lensGuide(a, lo, hi, c, w, glow = 0) {
  stroke(() => lensRule(a, lo, hi), c, w, glow);
}
// One cut per stop. On unusually long lists keep only the ends and the
// moving contact so the marks never merge into a solid ring.
function choiceMarks(count, position, radius, start, end) {
  if (count < 2) return;
  const pitch = (end - start) / (count - 1);
  const step = count > 36 || pitch * radius < 6 ? count - 1 : 1;
  stroke(
    () => {
      for (let i = 0; i < count; i += step) lensRule(start + i * pitch, radius, radius + 6);
    },
    opacity(palette.peach, 0.48),
    1.55
  );
  const a = start + cut(position, 0, count - 1) * pitch;
  lensGuide(a, radius - 2, radius + 9, palette.hot, 2.8, 4);
  lensGuide(a, radius, radius + 7, palette.bone, 1.45);
}
const choicePosition = (current, total) => z2(current) + ' / ' + z2(total);
function displayType(str, x, y, height, width, color = '#f1f3f4') {
  pen.save();
  pen.translate(x, y);
  pen.fillStyle = color;
  pen.font = height + 'px "oranienbaum", serif';
  pen.textAlign = 'center';
  pen.fillText(str, 0, height * 0.327, width);
  pen.restore();
}
function aperture(i = 0) {
  // One etched arch. The pale notch is the requirement, the hand is the test.
  lensStroke(216, sweepStart, sweepEnd, '#9b5146', 1.25);
  if (g.minimal) return;
  for (let n = 0; n <= 32; n++) {
    const a = needle(n / 32);
    const major = n % 8 === 0;
    lensGuide(
      a,
      216,
      major ? 233 : n % 4 === 0 ? 226 : 221,
      major ? '#fab496' : '#90463d',
      major ? 1.6 : 1
    );
    if (major) textMark(String(n * 5), ...radialPoint(0, 0, 252, a), 16, '#e3a18a', 0.82);
  }
}
// The inner rim follows the search. Limit its speed so even a single
// batch can trip the three detents in sequence. Never outrun a reply.
function advanceSearchRing(dt, f) {
  const sweep = rack.items.sweep;
  if (preferred.matches || rack.section) {
    sweep.value = sweep.target;
    sweep.hit = -1;
    return false;
  }
  if (!rack.on || f.door < 0.72) return false;
  const last = sweep.value;
  if (last < sweep.target) {
    sweep.value = Math.min(sweep.target, last + dt * 0.84);
    for (const mark of [0.5, 0.75, 1]) {
      if (last < mark && sweep.value >= mark) {
        sweep.hit = time;
        sweep.strength = mark * mark;
      }
    }
  }
  const age = time - sweep.hit;
  const flash = smooth(0, 0.047, age) * (1 - smooth(0.047, 0.29, age));
  f.ringFlash = sweep.strength * flash;
  return last !== sweep.value || age < 0.32;
}
function searchRing(flash) {
  const value = rack.items.sweep.value;
  const radius = 192 + 3.2 * flash;
  lensStroke(radius, 0, pi * 2, opacity(palette.mid, 0.26), 1.2);
  if (!value) return;
  const end = pi * 2 * value;
  const alpha = (value === 1 ? 0.4 : 0.83) + flash;
  lensStroke(radius, 0, end, opacity(palette.hot, alpha), 1.7 + 2.4 * flash, 4 + 8 * flash);
  if (flash) lensStroke(radius, 0, end, opacity(palette.bone, flash), 1.2 + flash, 4);
  if (value < 1 || flash) {
    pen.save();
    pen.translate(...radialPoint(0, 0, radius, end));
    pen.rotate(end);
    pen.globalAlpha *= value < 1 ? 1 : flash;
    pen.scale(0.29 + flash * 0.27, 0.27 + flash * 0.27);
    stamp('filament', 0, 0, 86, 52, filament, 2);
    pen.restore();
  }
}
function drawLens(f, L) {
  const q = rowSelected(),
    m = releaseStatus(q);
  const twist = f.transfer,
    level = f.level,
    src = L.radius / 280,
    track = L.wheel / 280;
  const scale = src * (1 - level) + track * level;
  const x = L.cx + (L.audio - L.cx) * level;
  const fade = 1 - smooth(0.2, 0.82, twist);
  const mag = scale * (1 + 0.012 * f.breath - 0.28 * (1 - f.door)) + (2.2 - scale) * twist * twist;
  pen.save();
  pen.translate(x, L.cy - 44 * twist);
  pen.scale(mag, mag);
  pen.save();
  pen.rotate(f.wind * 0.085 + (1 - f.door) * 1.12);
  const kick = 1 + (f.ringFlash || 0) * 0.016;
  pen.scale(kick, kick);
  const beam = f.lights.length && fade > 0.1 ? [(f.lights[0][0] - x) / mag, f.lights[0][1]] : null;
  if (level < 0.8) impression(lensArt(rack.id, false), -224, -224, 448, 448, openMask, beam);
  if (level > 0) {
    pen.globalAlpha *= smooth(0.2, 0.8, level);
    impression(lensArt(rack.id, true), -224, -224, 448, 448, openMask, beam);
  }
  pen.restore();
  if (!render.surfaces && beam) {
    const [where, strength] = f.lights[0],
      dx = (where - x) / mag;
    if (abs(dx) < 275) {
      pen.save();
      pen.globalAlpha *= strength * 0.68;
      pen.beginPath();
      pen.arc(0, 0, 188, 0, pi * 2);
      pen.clip();
      stamp(
        'reflection',
        dx,
        0,
        205,
        382,
        () => {
          const beam = pen.createLinearGradient(-59, 0, 59, 12);
          for (const [v, a] of [
            [0, 0],
            [0.32, 0.04],
            [0.46, 0.16],
            [0.52, 0.29],
            [0.55, 0.14],
            [0.9, 0]
          ])
            beam.addColorStop(v, 'rgba(255,195,154,' + a + ')');
          pen.fillStyle = beam;
          pen.fillRect(-103, -192, 206, 384);
        },
        1
      );
      pen.restore();
    }
  }
  pen.globalAlpha *= fade;
  if (fade > 0.002) {
    if (!L.section) {
      searchRing(f.ringFlash || 0);
      stamp('scale', 0, 0, 560, 550, aperture, Math.max(1, (src * ink.height) / g.h));
      const reference = needle(q.minimum / 160);
      lensGuide(reference, 200, 234, '#ffb292', 1.85);
      pointer(...radialPoint(0, 0, 211, reference), reference, 8.5, '#ffcb9c');
      if (m !== null) {
        const angle = needle(rack.dial);
        lensStroke(211, sweepStart, angle, '#fd694c', 2.2);
        lensGuide(angle, 175, 234, '#f6efe8', 3);
        pointer(...radialPoint(0, 0, 179, angle), angle, 12, '#fbf8f2');
      }
      displayType(
        m === null && !q.minimum ? '—' : (m ?? q.minimum).toFixed(1),
        0,
        30,
        96,
        274,
        m !== null && q.ready && m < q.minimum ? '#ff8d70' : '#ece9e6'
      );
      textMark(
        m === null && q.minimum ? (q.estimate ? '~ MIN  Mb/s' : 'MIN  Mb/s') : 'Mb/s',
        0,
        103,
        19,
        '#ffbd9d'
      );
      if (m !== null && q.minimum) textMark('MIN  ' + q.minimum.toFixed(1), 0, 218, 16, '#d58c78');
    } else audioWheel(f);
  }
  pen.restore();
}
