// A small, indexed-colour street set. Paint the scenery once per desktop
// palette, then expose only the lights and the foreground to the frame clock.
import { contraction } from './pulse';
import type { DesktopTheme } from './theme';

function palette(theme?: DesktopTheme) {
  const root = getComputedStyle(document.documentElement);
  const read = (name: string) => theme?.colors[name] || root.getPropertyValue('--' + name).trim();
  const light = (theme?.scheme || root.colorScheme) === 'light';
  const unpack = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
  const mix = (a: string, b: string, f: number) => {
    const end = unpack(b);
    return (
      '#' +
      unpack(a)
        .map((v, i) =>
          Math.round(v + (end[i] - v) * f)
            .toString(16)
            .padStart(2, '0')
        )
        .join('')
    );
  };
  const accent = read('accent');
  const red = unpack(accent)[0] > unpack(accent)[1] * 1.4;
  const dark = light ? read('text') : read('base');
  const ink = light ? mix(dark, accent, 0.19) : mix('#090817', dark, 0.45);
  const neon = mix(accent, light ? '#ffebc1' : read('hot'), light ? 0.5 : 0.23);
  const sky = mix(red ? '#f75664' : '#578d9b', neon, 0.5);
  const dusk = light ? mix(read('base'), accent, 0.26) : mix('#312349', accent, 0.14);
  const lit = mix('#ffbc74', neon, 0.24);
  const lamp = mix('#fff7cb', neon, 0.08);
  const plum = light ? mix(ink, neon, 0.37) : mix(ink, '#53335a', 0.32);
  return { light, mix, ink, plum, dusk, sky, lit, lamp, neon };
}

// Integer strokes keep telephone wires and lit windows sharp at 2–4x.
function brush(canvas: HTMLCanvasElement) {
  const ctx = canvas.getContext('2d')!;
  function box(x: number, y: number, w: number, h: number, color: string) {
    ctx.fillStyle = color;
    ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h));
  }
  function line(x: number, y: number, xx: number, yy: number, color: string, thick = 1) {
    const n = Math.max(Math.abs(xx - x), Math.abs(yy - y), 1);
    for (let i = 0; i <= n; i++)
      box(x + ((xx - x) * i) / n, y + ((yy - y) * i) / n, thick, thick, color);
  }
  function disc(x: number, y: number, r: number, color: string) {
    for (let v = -r; v <= r; v++) {
      const dx = Math.round(Math.sqrt(r * r - v * v));
      box(x - dx, y + v, dx * 2 + 1, 1, color);
    }
  }
  function glow(x: number, y: number, r: number, color: string) {
    const wash = ctx.createRadialGradient(x, y, 0, x, y, r);
    wash.addColorStop(0, color);
    wash.addColorStop(1, color.slice(0, 7) + '00');
    ctx.fillStyle = wash;
    ctx.fillRect(x - r, y - r, 2 * r, 2 * r);
  }
  return { box, line, disc, glow, ctx };
}

export const width = 760,
  height = 244;
export function streetScene(canvas: HTMLCanvasElement, theme?: DesktopTheme) {
  const { light, mix, ink, plum, dusk, sky, lit, lamp, neon } = palette(theme);
  const dark = mix(ink, dusk, light ? 0.16 : 0.28),
    wine = mix(plum, sky, 0.26),
    ember = mix(plum, sky, 0.61);
  const wall = mix(plum, sky, 0.13),
    pink = mix(neon, lamp, 0.56);
  const plate = document.createElement('canvas');
  plate.width = width;
  plate.height = height;
  const { box, line, disc, glow, ctx } = brush(plate);
  let seed = 812;
  const rand = () => (seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) / 4294967296;
  const int = (limit: number) => Math.floor(rand() * limit);

  // The last daylight is a narrow band behind the apartment blocks.
  const stops: [number, string][] = light
    ? [
        [0, dusk],
        [44, mix(dusk, lamp, 0.34)],
        [113, lit],
        [185, lamp]
      ]
    : [
        [0, dark],
        [36, dusk],
        [81, mix(dusk, sky, 0.52)],
        [118, sky],
        [146, lit],
        [185, lamp]
      ];
  for (let i = 1; i < stops.length; i++) {
    const [y0, a] = stops[i - 1],
      [y1, b] = stops[i];
    for (let y = y0; y < y1; y++) {
      const col = mix(a, b, (y - y0) / (y1 - y0));
      box(0, y, width, 1, col);
      if (y % 3 === 0) for (let x = 0; x < width; x += 2) box(x, y, 1, 1, ink + '0b');
    }
  }
  for (let i = 0; i < 190; i++) box(int(width), int(95), 1, 1, lamp + (rand() < 0.8 ? '55' : 'ae'));
  glow(224, 63, 79, lit + '58');
  glow(224, 63, 31, lit + '72');
  disc(224, 63, 21, lamp);
  for (let i = 0; i < 40; i++) {
    const x = int(35) - 17,
      y = int(34) - 17;
    if (x * x + y * y < 315) box(224 + x, 63 + y, 1 + int(4), 1, lit + '34');
  }
  // Wisps break up the moon, leaving plenty of open sky around the sign.
  function cloud(x: number, y: number, w: number, h: number, col: string, rim: string) {
    for (let i = 0; i < 28; i++) {
      const u = rand();
      const depth = Math.floor((1 - Math.abs(2 * u - 1)) * h * rand());
      const dx = x + u * w,
        len = 3 + int(w * 0.34);
      box(dx, y - depth, len, depth + 1, col);
      if (i % 3 === 0) box(dx + 3, y + 1, len, 1, rim);
    }
    for (let i = 0; i < 6; i++) box(x + int(w), y + 3 + int(4), 2 + int(w / 3), 1, rim);
  }
  cloud(50, 56, 126, 16, dusk + 'af', sky + '91');
  cloud(81, 81, 120, 11, mix(dusk, sky, 0.4), lit + 'a0');
  cloud(228, 73, 71, 5, sky + '65', lit + 'ab');
  cloud(269, 47, 105, 14, dusk + 'ae', ember);
  cloud(180, 103, 87, 9, sky + '9f', lit + '68');
  cloud(464, 56, 147, 19, dusk + 'bf', ember);
  for (let n = 0; n < 3; n++) {
    const col = [mix(sky, dusk, 0.49), wine, plum][n];
    for (let x = 0; x < width;) {
      const w = 5 + int(9 + n * 6);
      const y = 114 + n * 16 + int(24) - Math.round(Math.abs(x - 244) * 0.16);
      box(x, y, w, 194 - y, col);
      if (rand() > 0.4) box(x + 2, y - 3, w / 2, 4, col);
      if (rand() > 0.55) box(x + 3, y - int(18), 1, 20, col);
      for (let j = y + 3; j < 180; j += 4 + n)
        for (let l = x + 2; l < x + w - 2; l += 4)
          if (rand() > 0.62) box(l, j, 2, n === 2 ? 2 : 1, rand() < 0.23 ? lit : sky + '70');
      x += w + int(4);
    }
  }
  if (light) {
    for (const [x, y] of [
      [255, 48],
      [266, 41],
      [287, 52],
      [249, 40]
    ]) {
      line(x - 3, y - 1, x, y, wine);
      line(x, y, x + 2, y - 2, wine);
    }
  }
  // Water tower and aerials.
  box(273, 96, 16, 19, plum);
  for (let j = 0; j < 6; j++) box(272 + j, 96 - j, 18 - j * 2, 1, plum);
  box(271, 112, 20, 2, ink);
  for (const x of [274, 287]) box(x, 114, 2, 43, plum);
  line(274, 115, 287, 135, plum);
  line(287, 115, 274, 135, plum);
  for (let x = 536; x < width; x += 29) {
    const y = int(46) + 38;
    box(x, y, 32, 158 - y, dark);
    box(x, y, 2, 107, wall);
    box(x + 6, y - 9, 11, 10, dark);
    for (let i = 0; i < 6; i++) {
      box(x + 4, y + i * 13 + 3, 22, 10, ink);
      for (let j = 0; j < 4; j++)
        box(x + 6 + j * 5, y + i * 13 + 4, 3, 6, rand() > 0.76 ? lit : wall);
    }
  }
  // Cinema facade. The stack of fins and speed lines echoes the wordmark.
  box(328, 65, 194, 136, dark);
  box(320, 73, 209, 127, dark);
  box(319, 72, 211, 1, ember);
  box(325, 76, 198, 26, wall);
  for (let i = 0; i < 3; i++) {
    const x = 347 + i * 9;
    box(x, 62 - i * 6, 151 - i * 18, 24, plum);
    box(x, 62 - i * 6, 151 - i * 18, 1, ember);
  }
  box(364, 51, 117, 43, ink);
  for (let i = 0; i < 7; i++) {
    const w = i < 3 ? i * 5 : 30 - 5 * i;
    box(329 + w, 79 + i * 3, 188 - w * 2, 1, i % 2 ? ember : neon);
  }
  for (let i = 0; i < 2; i++) {
    const x = 316 + i * 191;
    box(x, 67, 24, 127, dark);
    box(x + 1, 67, 22, 2, wine);
    for (let j = 0; j < 4; j++) box(x + 4 + j * 5, 70, 2, 95, wall);
    box(x + 10, 70, 2, 34, neon);
    box(x + 10, 72, 1, 34, pink);
    glow(x + 10, 83, 16, neon + '45');
  }
  box(358, 60, 130, 43, dark);
  box(360, 62, 126, 38, ink);
  for (let i = 0; i < 3; i++) {
    box(333 + i * 6, 93 - i * 4, 179 - i * 12, 2, neon);
    box(356, 73, 133, 26, ink);
  }
  glow(419, 77, 73, sky + '3a');
  // Tubular neon letters with a dark counter and a hot core.
  const letters = [
    ['1111111', '0001000', '0001000', '0001000', '0001000', '0001000', '0001000'],
    ['0011100', '0100010', '1000001', '1000001', '1111111', '1000001', '1000001'],
    ['1000001', '1000010', '1000100', '1111000', '1000100', '1000010', '1000001']
  ];
  for (const [i, glyph] of [0, 1, 2, 0].entries()) {
    const x = 367 + i * 29;
    glow(x + 10, 78, 25, neon + '4c');
    for (let j = 0; j < 7; j++)
      for (let k = 0; k < 7; k++)
        if (letters[glyph][j][k] === '1') {
          box(x + k * 3 - 1, 65 + j * 4, 5, 6, neon);
        }
    for (let j = 0; j < 7; j++)
      for (let k = 0; k < 7; k++)
        if (letters[glyph][j][k] === '1') {
          box(x + k * 3, 66 + j * 4, 3, 4, lamp);
        }
  }
  // Foyer, glass doors, ticket window, and the two illuminated one-sheets.
  box(302, 117, 240, 78, ink);
  for (let i = 0; i < 62; i++) box(302 + i * 4, 132, 2, 60, wall);
  box(355, 133, 135, 58, ink);
  for (const x of [359, 377, 395, 432, 450, 468]) {
    box(x, 138, 16, 48, wine);
    box(x + 1, 140, 14, 9, lit);
    box(x + 1, 151, 14, 31, ember);
    box(x + 2, 151, 2, 29, sky);
    box(x + 1, 151, 14, 6, lit);
    box(x + 3, 152, 2, 4, lamp);
    box(x + 11, 152, 2, 4, lamp);
    box(x + 5, 158, 1, 22, wine);
    box(x + 1, 168, 14, 2, ink);
    box(x + 2, 168, 4, 1, lit);
    box(x + 1, 178, 14, 6, wine);
    line(x + 13, 154, x + 2, 173, lamp + '47', 2);
  }
  box(412, 144, 21, 45, ink);
  box(414, 147, 17, 18, lit);
  box(410, 164, 25, 3, neon);
  box(414, 168, 17, 19, wine);
  for (let j = 0; j < 5; j++) box(415 + j * 3, 168, 1, 19, ember);
  disc(423, 155, 2, wine);
  box(420, 158, 7, 6, wine);
  for (const x of [323, 501]) {
    box(x - 3, 144, 26, 38, ink);
    box(x - 1, 146, 22, 34, lit);
    box(x, 147, 20, 32, ember);
    disc(x + 10, 159, 7, x === 323 ? lamp : sky);
    for (let j = 0; j < 20; j++) box(x + j, 171 - 5 * Math.sin(j / 4) - int(4), 1, 7, plum);
    box(x, 172, 20, 7, plum);
    box(x + 3, 173, 14, 2, lit);
    box(x + 6, 176, 8, 1, pink);
    glow(x + 10, 156, 22, sky + '4a');
  }
  box(347, 188, 150, 3, wine);
  box(342, 191, 160, 2, plum);
  box(338, 194, 168, 2, wine);
  for (let i = 0; i < 3; i++) box(347 - i * 5, 188 + 3 * i, 150 + i * 10, 1, ember);
  // Marquee and chaser bulbs.
  box(297, 99, 251, 34, ink);
  box(301, 98, 243, 2, neon);
  box(294, 101, 257, 2, pink);
  box(294, 102, 257, 1, neon);
  box(295, 129, 255, 1, neon);
  for (let i = 0; i < 7; i++) box(297 + i * 2, 130 + i, 251 - 4 * i, 1, i % 3 ? wine : ember);
  for (let i = 0; i < 13; i++) {
    box(312 + i * 18, 134, 5, 1, lamp);
    glow(314 + i * 18, 135, 12, lit + '73');
  }
  for (let i = 0; i < 82; i++) for (const y of [105, 126]) box(300 + i * 3, y, 2, 1, lit);
  box(305, 108, 235, 16, neon);
  box(306, 109, 233, 14, lamp);
  for (const y of [111, 116, 121]) box(306, y, 233, 1, lit + '85');
  for (const x of [318, 527]) {
    box(x - 1, 111, 2, 10, ember);
    box(x - 5, 115, 10, 2, ember);
    box(x - 2, 114, 4, 4, ember);
  }
  // Street.
  box(0, 195, width, 49, dark);
  box(0, 196, width, 2, plum);
  box(0, 200, width, 1, wine);
  for (let x = 180; x < 630; x += 4) box(x, 197, 2, 1, rand() > 0.7 ? lit : wine);
  for (let i = 0; i < 440; i++) {
    const x = int(550) + 100,
      y = 202 + int(43);
    box(x, y, 1 + int(17), 1, rand() > 0.5 ? plum : ink);
  }
  for (const x of [249, 302, 331, 363, 384, 402, 420, 439, 454, 480, 511, 544, 584]) {
    const len = 15 + int(32);
    for (let i = 0; i < len; i++) {
      const y = 196 + int(len);
      box(
        x - 12 + int(19),
        y,
        1 + int(14),
        1,
        (rand() > 0.72 ? lit : sky) + (y < 213 ? '83' : '4a')
      );
    }
  }
  for (let i = 0; i < 10; i++) box(60 * i, 216, 36, 2, wall);
  function person(x: number, y: number, h: number, coat: string) {
    const head = y - h;
    line(x - 1, y - 9, x - 2, y - 1, ink, 2);
    line(x + 1, y - 9, x + 2, y - 1, ink, 2);
    box(x - 3, head + 5, 7, h - 12, coat);
    box(x - 2, head + 4, 5, 5, ink);
    disc(x, head + 2, 2, ink);
    line(x - 2, head + 6, x - 5, y - 9, ink);
    box(x + 3, head + 6, 1, 6, wine);
  }
  person(375, 190, 23, ink);
  person(382, 190, 20, plum);
  person(428, 189, 19, plum);
  person(458, 192, 21, ink);
  person(494, 195, 25, plum);
  person(502, 196, 23, ink);
  // Side street.
  for (const x of [205, 254, 547, 569]) {
    const y = x === 547 ? 121 : 156;
    box(x, y, 2, 196 - y, ink);
    box(x - 4, y - 6, 10, 9, ink);
    box(x - 2, y - 5, 6, 7, lit);
    box(x, y - 5, 2, 7, lamp);
    box(x - 6, y - 7, 14, 1, ink);
    glow(x, y - 2, 20, lit + '7b');
  }
  function wire(x: number, y: number, to: number, end: number, sag: number, col: string) {
    for (let u = x; u < to; u++) {
      const t = (u - x) / (to - x);
      box(u, y + (end - y) * t + 4 * sag * t * (1 - t), 1, 1, col);
    }
  }
  for (const [x, y, w] of [
    [255, 103, 2],
    [156, 34, 5],
    [584, 9, 7]
  ]) {
    box(x, y, w, 217 - y, ink);
    for (const dy of [6, 17]) {
      box(x - 12, y + dy, w + 24, 2, ink);
      for (const dx of [-11, -6, 9, 14]) box(x + dx, y + dy - 3, 2, 4, ink);
    }
    box(x - 4, y + 29, w + 1, 14, ink);
    box(x + w, y + 32, 4, 7, ink);
    for (let i = 0; i < 3; i++) box(x - 3, y + 30 + i * 3, 3, 1, wall);
  }
  for (const d of [0, 6, 13]) {
    wire(0, 16 + d, 158, 39 + d, 24, ink);
    wire(158, 39 + d, 256, 108 + d, 16, ink);
    wire(256, 108 + d, 297, 110 + d, 7, dark);
    wire(584, 15 + d, width, 1 + d, 14, ink);
  }
  wire(305, -8, 585, 15, 28, ink);
  wire(291, -8, 585, 22, 29, ink);
  wire(364, -8, 585, 29, 21, ink);
  for (const [x, y] of [
    [183, 64],
    [188, 70],
    [518, 30],
    [525, 29]
  ]) {
    box(x, y, 4, 2, ink);
    box(x + 1, y - 2, 2, 4, ink);
  }
  function foliage(x: number, y: number, r: number) {
    for (let j = 0; j < 32; j++) {
      const u = x + int(r * 2) - r,
        v = y + int(r) - r / 2;
      disc(u, v, 3 + int(7), ink);
      for (let i = 0; i < 13; i++)
        box(u + int(20) - 10, v + int(20) - 10, 1 + int(3), 1 + int(2), rand() > 0.8 ? dark : ink);
    }
  }
  for (const [x, y, r] of [
    [619, 32, 42],
    [626, 82, 30],
    [602, 118, 36],
    [597, 147, 37],
    [173, 131, 25],
    [183, 162, 28],
    [224, 177, 14]
  ])
    foliage(x, y, r);
  box(597, 124, 39, 86, ink);
  box(122, 161, 57, 51, ink);
  for (let i = 0; i < 9; i++) foliage(131 + i * 14, 205, 20);
  for (let i = 0; i < 6; i++) foliage(575 + i * 15, 209, 17);
  glow(269, 184, 30, sky + '8b');
  // Railing in silhouette. Leave a seat for the regular.
  for (let i = 0; i < 8; i++) box(106 + i * 25, 201, 3, 44, ink);
  box(110, 200, 192, 4, ink);
  box(113, 200, 188, 1, wine);
  box(107, 219, 196, 3, ink);
  box(297, 197, 6, 47, ink);
  for (let i = 0; i < 8; i++) foliage(70 + i * 28, 235, 24);
  // The neighbouring shop is only in frame on a wide screen.
  box(666, 52, 94, 144, ink);
  for (let i = 0; i < 5; i++) {
    box(663, 54 + i * 18, 97, 2, wall);
    for (let j = 0; j < 4; j++) {
      box(670 + j * 23, 58 + i * 18, 14, 11, rand() < 0.16 ? ember : dark);
      box(678 + j * 23, 58 + i * 18, 2, 11, ink);
    }
  }
  box(666, 150, 94, 3, wine);
  box(666, 154, 94, 2, neon);
  for (let i = 0; i < 6; i++) box(671 + i * 15, 160, 12, 34, wall);
  box(663, 98, 15, 54, wine);
  box(665, 100, 11, 49, neon);
  box(666, 101, 9, 47, dark);
  for (let i = 0; i < 5; i++) {
    box(669, 105 + i * 9, 3, 3, pink);
    box(668, 106 + i * 9, 5, 1, lamp);
  }
  glow(668, 127, 33, sky + '45');
  box(624, 157, 31, 43, dark);
  box(625, 158, 28, 40, wine);
  for (let j = 0; j < 3; j++) {
    box(627, 160 + j * 6, 24, 5, pink);
    for (let i = 0; i < 6; i++) box(628 + i * 4, 161 + j * 6, 2, 4, rand() < 0.6 ? ember : wine);
  }
  box(629, 190, 20, 5, ink);
  box(645, 181, 5, 2, neon);
  glow(639, 170, 28, sky + '39');
  for (let i = 0; i < 6; i++) foliage(721 + i * 14, 183, 17);
  for (let i = 0; i < 8; i++) foliage(646 + i * 19, 228, 27);
  const front = brush(canvas);
  const stars = light ? [] : Array.from({ length: 32 }, () => [int(570), 4 + int(69), rand() * 6]);
  return (time: number, perk: boolean) => {
    const { box, line, disc, ctx } = front;
    ctx.drawImage(plate, 0, 0);
    for (const [x, y, phase] of stars) {
      const power = Math.sin(time * 1.6 + phase);
      if (power > 0.54) {
        box(x, y, 1, 1, lamp);
        if (power > 0.96) {
          box(x - 1, y, 3, 1, lamp + 'b5');
          box(x, y - 1, 1, 3, lamp + 'b5');
        }
      }
    }
    for (let i = Math.floor(time * 5) % 6; i < 82; i += 6)
      for (const y of [105, 126]) box(300 + i * 3, y, 2, 1, lamp);
    // The cinema's lightbox plays the same double beat as the stream meter.
    const beat = 0.78 + 0.62 * contraction((time * 1000) % 1450);
    for (let x = -90; x <= 90; x++) {
      const v = x * 0.061;

      const y =
        116 +
        3 * (Math.sin(v * 1.8 + time) * 0.38 + 1.23 * beat * Math.sin(5 * v) * Math.exp(-v * v));
      box(422 + x, y, 1, 1, ember);
      box(422 + x, y + 1, 1, 1, wine + 'be');
    }
    // A black cat watches the door, then looks back.
    const look = perk || time % 17 > 14;
    disc(269, 195, 5, ink);
    box(265, 189, 8, 10, ink);
    const x = look ? 269 : 271;
    box(x - 4, 184, 9, 7, ink);
    box(x - 3, 183, 7, 2, ink);
    for (let i = 0; i < 4; i++) {
      box(x - 4, 181 + i, i + 1, 1, ink);
      box(x + 4 - i, 181 + i, i + 1, 1, ink);
    }
    if (look && (perk || time % 17 < 16.6)) {
      box(x - 2, 186, 1, 1, lamp);
      box(x + 2, 186, 1, 1, lamp);
    }
    box(273, 190, 1, 7, ember);
    const end = 263 + Math.sin(time * (perk ? 6 : 1.75)) * 4;
    line(265, 197, 260, 201, ink, 2);
    line(260, 201, 260, 209, ink, 2);
    line(260, 209, end, 213, ink, 2);
    line(end, 213, end + 3, 211, ink, 2);
  };
}
