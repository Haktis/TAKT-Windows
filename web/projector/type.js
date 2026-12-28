// Display letters carry the film's voice. Everything that belongs to the machine
// keeps its pitch and alignment, including during a change of title.
const titleFace = {
  family: 'oranienbaum',
  name: 'Oranienbaum',
  cap: 60,
  tracking: 0.146,
  width: 0.94
};
// Measure once in design units. Shaping full rows at a fixed size keeps them
// centred at fractional pixel ratios in both Firefox and Chromium.
const lettering = new Map();
function typeset(family, str, tracking) {
  const key = family + '|' + tracking + '|' + str;
  if (lettering.has(key)) return lettering.get(key);
  pen.save();
  pen.font = '100px "' + family + '", monospace';
  const height = pen.measureText('H').actualBoundingBoxAscent || 70;
  const chars = Array.from(str);
  const widths = chars.map((c) => pen.measureText(c).width);
  const width = widths.reduce((a, b) => a + b, 0) + (chars.length - 1) * tracking;
  let left = -width * 0.5;
  const letters = chars.map((char, i) => {
    const x = left,
      advance = widths[i];
    left += advance + tracking;
    return { char, x, advance };
  });
  pen.restore();
  const result = { width, height, letters };
  lettering.set(key, result);
  return result;
}
function letterWidth(str, cell, gap) {
  const run = typeset('pt-mono', str, gap * 10);
  return run.width * ((9.15 * cell) / run.height);
}
function line(str, x, y, cell, gap, tint, glow = 0, amount = 1, stretch = 1) {
  if (amount <= 0.005 || !str) return;
  const run = typeset('pt-mono', str, gap * 10),
    scale = (cell * 9.15) / run.height;
  pen.save();
  pen.globalAlpha *= amount;
  pen.translate(x, y);
  pen.scale(scale, scale * stretch);
  pen.font = '100px "pt-mono", monospace';
  pen.fillStyle = tint;
  if (glow > 0.1) {
    pen.shadowColor = tint;
    pen.shadowBlur = (glow * 0.68 * ink.height) / 900;
  }
  for (const { char, x } of run.letters) {
    if (char === ' ') continue;
    pen.fillText(char, x, run.height / 2);
  }
  pen.restore();
}
function inscription(title, y, scale) {
  const face = titleFace;
  const run = typeset(face.family, title, 100 * face.tracking);
  const sy = Math.min((scale * face.cap) / run.height, (0.842 * g.w) / (run.width * face.width));
  const sx = sy * face.width;
  const z = ink.height / 900;
  const settling = !preferred.matches && resolveTime < 0.29;
  pen.save();
  pen.translate(0, y);
  pen.scale(sx, sy);
  pen.font = '100px "' + face.family + '", serif';
  const base = run.height * 0.5;
  // Hold each letter's final advance during the decryption. A slash or a digit
  // can flicker inside the slot without pushing its neighbours out of place.
  for (let i = 0; i < run.letters.length; i++) {
    const { char, x, advance } = run.letters[i];
    if (char === ' ') continue;
    const age = settling
      ? resolveTime - (direction > 0 ? i : run.letters.length - 1 - i) * 0.012
      : 1;
    if (age < 0.102) {
      const code = '/+47:|*-1#><';
      const glyph = code[(i * 5 + Math.floor(resolveTime * 28) + showId) % code.length];
      pen.save();
      pen.translate(x + 0.5 * advance, 0);
      pen.font = '67px "pt-mono", monospace';
      pen.textAlign = 'center';
      pen.fillStyle = '#ffae95';
      pen.shadowColor = '#ff4026';
      pen.shadowBlur = 9 * z;
      pen.globalAlpha *= 0.61;
      pen.fillText(glyph, 0, run.height * 0.29, advance * 0.93);
      pen.restore();
      continue;
    }
    const remnant = 1 - smooth(0.102, 0.157, age);
    pen.fillStyle = '#f1f3f4';
    pen.shadowColor = 'rgba(254,66,34,.50)';
    pen.shadowBlur = (19 + 13 * remnant) * z;
    pen.fillText(char, x, base);
    pen.shadowColor = 'rgba(255,160,119,.63)';
    pen.shadowBlur = (3.8 + 6 * remnant) * z;
    const intensity = pen.globalAlpha;
    pen.globalAlpha = intensity * 0.74;
    pen.fillText(char, x, base);
    pen.globalAlpha = intensity;
  }
  pen.restore();
}

function projectedTitle(title, y, size) {
  if (!preferred.matches && resolveTime < 0.3) {
    inscription(title, y, size);
    return;
  }
  const type = typeset(titleFace.family, title, 100 * titleFace.tracking);
  const width = Math.min(
    0.85 * g.w,
    (type.width * size * titleFace.cap * titleFace.width) / type.height
  );
  stamp('theatre' + title + '-' + size, 0, y, width + 72, 144, () => inscription(title, 0, size));
}

// A glyph, the two edges of the selector and the pulse share radial bearings.
// The small texture only holds the typeset word. Its angle follows the drum.
function curvedWord(str, radius, cell, gap, tint, glow) {
  const run = typeset('pt-mono', str, gap * 10);
  const k = (cell * 9.15) / run.height;
  pen.save();
  pen.font = '100px "pt-mono",monospace';
  pen.textAlign = 'center';
  pen.fillStyle = tint;
  pen.shadowColor = tint;
  pen.shadowBlur = (glow * 0.68 * ink.height) / 900;
  for (const { char, x, advance } of run.letters) {
    const a = ((x + advance * 0.5) * k) / radius;
    pen.save();
    pen.translate(radius * sin(a), radius * (1 - cos(a)));
    pen.rotate(a);
    pen.scale(k, k);
    pen.fillText(char, 0, run.height * 0.5);
    pen.restore();
  }
  pen.restore();
}
function navigation() {
  const R = g.r - 76,
    cy = g.r + 116;
  const size = 1.62 * g.scale;
  function mount(i, draw) {
    const a = navAngle(i);
    pen.save();
    pen.translate(...radialPoint(0, cy, R, a));
    pen.rotate(a);
    draw();
    pen.restore();
  }
  function carrier(i, width, alpha) {
    if (alpha < 0.008) return;
    for (const dir of [-1, 1]) {
      const a = navAngle(i) + (dir * width) / R;
      pen.save();
      pen.translate(...radialPoint(0, cy, R, a));
      pen.rotate(a);
      pen.globalAlpha *= alpha;
      stamp('carrier' + dir, 0, 0, 40, 52, () =>
        stroke(
          (c) => {
            c.moveTo(-dir * 8, -15);
            c.lineTo(0, -15);
            c.lineTo(0, 15);
            c.lineTo(-dir * 8, 15);
          },
          '#ff8376',
          1.95,
          6
        )
      );
      pen.restore();
    }
  }
  const span = (i) => letterWidth(names[i], size, 0.95) / 2 + 18;
  for (let i = 0; i < 3; i++) {
    const select = slot === i,
      hot = navHeat[i],
      lit = select || hot > 0.48;
    mount(i, () => {
      pen.globalAlpha *= select ? 1 : 0.86 + 0.14 * hot;
      stamp('arc' + i + lit + select, 0, 0, span(i) * 2, 56, () =>
        curvedWord(
          names[i],
          R,
          size,
          0.95,
          select ? palette.bone : lit ? palette.peach : '#ce9790',
          select ? 7 : 2
        )
      );
    });
    if (!select) carrier(i, span(i) + 8 * (1 - hot), hot * 0.6);
  }
  const lo = Math.floor(cut(bearing, 0, 2)),
    hi = Math.min(lo + 1, 2);
  carrier(bearing, span(lo) + (span(hi) - span(lo)) * (bearing - lo) + abs(bearing - slot) * 9, 1);
}
