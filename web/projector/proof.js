// Alternate renderer for browsers without WebGL. It shares the clock, hit tests,
// type and scroll physics. Inked exposures are prepared once, never per frame.
function makeProof() {
  const c = canvas.getContext('2d', { alpha: false });
  screenEl.dataset.engine = 'proof';
  const pale = '#eee3dc',
    still = '#e0c3b3',
    red = '#bb9287';
  function tint(color, id) {
    const cell = artCell(id);
    if (!cell.tints.has(color)) {
      const pic = document.createElement('canvas');
      pic.width = tileW;
      pic.height = tileH;
      const ctx = pic.getContext('2d');
      ctx.drawImage(cell.print, 0, 0);
      ctx.globalCompositeOperation = 'multiply';
      ctx.fillStyle = color;
      ctx.fillRect(0, 0, tileW, tileH);
      cell.tints.set(color, pic);
    }
    return cell.tints.get(color);
  }
  function picture(color, id, x, y, w, h) {
    if (id) c.drawImage(tint(color, id), 5, 5, tileW - 10, tileH - 10, x, y, w, h);
  }
  function arc(radius, cy, color, lw, begin = -1.52, end = 1.52) {
    c.strokeStyle = color;
    c.lineWidth = lw;
    c.beginPath();
    c.arc(0, cy, radius, begin - pi * 0.5, end - pi * 0.5);
    c.stroke();
  }
  function radial(radius, cy, s, near, far) {
    const k = s / radius,
      xx = sin(k),
      yy = -cos(k);
    c.moveTo((radius - near) * xx, cy + (radius - near) * yy);
    c.lineTo((radius - far) * xx, cy + (radius - far) * yy);
  }
  function teeth(radius, cy, bias, spacing, start, inc, color, width) {
    c.strokeStyle = color;
    c.lineWidth = width;
    c.beginPath();
    for (let i = -Math.floor((g.w * 0.74) / spacing); i <= (g.w * 0.74) / spacing; i++)
      radial(
        radius,
        cy,
        i * spacing + mod(bias, spacing * 10),
        start,
        start + inc * (i % 10 === 0 ? 1 : i % 5 === 0 ? 0.6 : 0.24)
      );
    c.stroke();
  }
  const bump = (x) => Math.exp(-x * x);
  // Use the same oblique reflection on each engraved part as in the shader.
  // Canvas gradients apply to the individual strokes, never to the full view.
  function lightAt(lights, x, y) {
    let light = 0;
    for (const [centre, energy, spread, tilt] of lights) {
      const u = (x - centre + tilt * (y - 508)) / spread;
      light += energy * (0.77 * bump(u) + 0.27 * bump(0.42 * u) + 0.23 * bump((u - 1.42) * 3.1));
    }
    return cut(light);
  }
  function varnish(lights, y) {
    for (const [centre, energy, spread, tilt] of lights) {
      const x = centre - tilt * (y - 508);
      const flash = c.createLinearGradient(x - 2.7 * spread, 0, x + 2.7 * spread, 0);
      for (const [at, intensity] of [
        [0, 0],
        [0.27, 0.15],
        [0.5, 1],
        [0.73, 0.19],
        [0.78, 0.31],
        [1, 0]
      ])
        flash.addColorStop(at, 'rgba(255,224,197,' + cut(intensity * energy) + ')');
      c.save();
      c.strokeStyle = flash;
      c.stroke();
      c.restore();
    }
  }
  let old = 0,
    os;
  return (f) => {
    const busy = pressAge < 1.6 || abs(vel) > 0.01 || abs(depthVel) > 0.02 || travelAge < 1.4;
    if (!busy && !preferred.matches && previous - old < 32 && old > 0) return;
    old = previous;
    const stock = stocks[option.colour];
    os = stock.desktop;
    const { w, r2, step, fh } = g,
      r = f.radius,
      z = canvas.height / g.h,
      mid = g.mid + 136 * f.shutter + 290 * f.door;
    const cy = 477 + f.edge + r,
      c2 = mid + r2;
    const angle = f.wind * 0.024 + depth * 0.34,
      mag = 1 + depth * 0.38 + f.breath * 0.017;
    const peak = Math.asin(cut(f.crest / r, -0.92, 0.92)) * r;
    c.setTransform(z, 0, 0, z, canvas.width / 2, z * g.pad);
    c.fillStyle = os?.Base || palette.dark;
    c.fillRect(-w / 2 - 2, -g.pad - 1, w + 4, g.h + 2);
    c.translate(f.lean, 0);
    c.save();
    c.translate(0, c2);
    c.rotate(angle);
    c.scale(mag, mag);
    c.translate(0, -c2);
    c.save();
    c.beginPath();
    c.arc(0, 116 + g.r, g.r - 11, 0, 2 * pi);
    c.clip();
    const id = active();
    const cell = artCell(id);
    const pic = cell.full || cell.print;
    const [pw, ph] = stillSize(pic);
    const cx = -pw * 0.088 * (pos - Math.round(pos));
    c.globalAlpha =
      0.58 * (1 - smooth(0.35, 0.99, f.shutter)) * (1 - f.door * 0.91) * (1 - (f.bench?.iris || 0));
    c.drawImage(pic, cx - pw / 2, 389 - ph / 2, pw, ph);
    c.save();
    c.translate(cx, 389);
    c.scale(pw, ph);
    c.globalAlpha = 1;
    const shade = c.createRadialGradient(0, 0, 0.14, 0, 0, 0.5);
    const ground = os?.Base || palette.dark;
    shade.addColorStop(0, ground + '22');
    shade.addColorStop(0.64, ground + '55');
    shade.addColorStop(1, ground);
    c.fillStyle = shade;
    c.fillRect(-0.51, -0.51, 1.02, 1.02);
    c.restore();
    c.globalAlpha = 1;
    const fog = c.createLinearGradient(0, 125, 0, 700);
    fog.addColorStop(0, os?.Base || '#090406');
    fog.addColorStop(0.4, (os?.Base || '#0e0608') + '73');
    fog.addColorStop(0.76, (os?.Base || '#0b0306') + '63');
    fog.addColorStop(1, os?.Base || '#090405');
    c.fillStyle = fog;
    c.fillRect(-w * 2, -100, w * 4, 1200);
    c.restore();
    c.save();
    c.translate(0, 477);
    c.rotate(f.side);
    c.translate(0, -477);
    const sideDoor = f.bench ? 0 : f.door;
    const offset = peak * (1 - sideDoor) - (f.cal || 0) * sideDoor;
    if (g.minimal) {
      c.beginPath();
      c.lineWidth = 1.1;
      c.strokeStyle = os?.Rail || '#743037';
      for (let x = mod(offset, 9) - 9 * Math.ceil(w / 9); x < w; x += 9) radial(r, cy, x, -14, -20);
      c.stroke();
    } else {
      for (const i of [9, 24, -14, -44, -51]) arc(r + i, cy, os?.Border || '#632329', 0.85);
      teeth(
        r,
        cy,
        offset,
        r * 0.00436332313 * (1 - sideDoor) + 6.1 * sideDoor,
        -18,
        -24,
        os?.Rail || '#9b3b40',
        0.95
      );
      varnish(f.lights, 116);
      teeth(r, cy, -pos * step * 0.21, 4.4, 11, 10, os?.Border || '#64272d', 1);
      varnish(f.lights, 142);
    }
    const now = preferred.matches ? 0 : time;
    function ribs() {
      if (f.open <= 0.001) return;
      c.save();
      c.strokeStyle = os ? stock.index : f.door > 0.5 ? '#ffbf63' : palette.hot;
      if (os) {
        c.shadowColor = stock.index;
        c.shadowBlur = 5 * z;
      }
      c.lineWidth = 1.5;
      for (let j = -12; j <= 12; j++) {
        const span =
          11 + 4.8 * cos(0.475 * j) + f.pull * (8 + 5 * sin(j * 4 + Math.floor(now * 25)));
        c.globalAlpha = f.open * (1 - smooth(7, 12, abs(j)));
        c.beginPath();
        radial(r, cy, f.seat + j * 5.1, -span, span);
        c.stroke();
      }
      c.restore();
    }
    if (!os) ribs();
    const echoes = g.minimal ? 1 : 3;
    for (let j = -echoes; j <= echoes; j++) {
      c.beginPath();
      for (let fwd = -Math.ceil(w * 0.72); fwd <= w * 0.72; fwd += 1.3) {
        const dist = fwd - peak - 2.9 * j;
        const amp = (0.78 + f.beat * 0.31) * (1 - 0.057 * abs(j));
        const local = fwd - f.seat,
          weight = f.open * (1 - smooth(34, 63, abs(local)));
        const hiss = 1.9 * sin(local * 1.232) + f.pull * 5 * sin(fwd * 3.4 + Math.floor(29 * now));
        const wave =
          sin(dist * 0.043 + now) * 0.32 +
          pulse(dist) * amp +
          j * (3 + 1.35 * sin(fwd * 0.017 - now)) +
          weight * (hiss + j * f.pull * 3);
        c.lineTo((r + wave) * sin(fwd / r), cy - (r + wave) * cos(fwd / r));
      }
      if (j === 0) {
        c.setLineDash([]);
        c.shadowBlur = 15 * z;
        c.shadowColor = os?.Accent || '#fb273e';
        c.lineWidth = 4.4;
        c.strokeStyle = os?.Accent || '#ff394e';
        c.stroke();
        c.shadowBlur = 6 * z;
        c.lineWidth = 1.7;
        c.strokeStyle = os?.Hot || '#ffe2d4';
        c.stroke();
        c.shadowBlur = 0;
      } else {
        c.lineWidth = 1.1;
        c.setLineDash([3, 3]);
        c.strokeStyle = (os?.Hot || '#ff5969') + '57';
        c.stroke();
      }
    }
    c.setLineDash([]);
    if (os) ribs();
    c.restore();
    c.globalAlpha = (1 - smooth(0.49, 0.98, f.shutter)) * (1 - smooth(0.1, 0.71, f.door));
    if (arrangement === 1) drawReels(f, c2);
    else drawHome(f, c2, mid, r2, fh, step, z);
    c.restore();
    if (depth > 0) {
      c.save();
      c.globalAlpha = smooth(0.15, 0.96, depth);
      const ar = filmAspect(id);
      const h = option.picture === 2 ? Math.max(g.h, w / ar) : Math.min(g.h, w / ar);
      const dw = h * ar,
        sw = pic.width,
        sh = pic.height;
      const cw = Math.min(sw, sh * ar) * 0.975,
        ch = cw / ar;
      c.drawImage(pic, 0.5 * sw - cw / 2, 0.5 * sh - ch / 2, cw, ch, -dw / 2, 450 - h / 2, dw, h);
      c.restore();
    }
  };
  function drawHome(f, c2, mid, r2, fh, step, z) {
    c.fillStyle = os?.Base || '#090405';
    c.beginPath();
    c.arc(0, c2, r2 + fh * 0.5 + 22, 0, 2 * pi);
    c.fill();
    if (!g.minimal) {
      c.beginPath();
      c.strokeStyle = os?.Rail || '#76363a';
      c.lineWidth = 0.92;
      for (let i = 0; i < films[active()].duration / 30; i++)
        radial(
          r2,
          c2,
          i * 5 - f.clock * 10,
          -fh * 0.5 - 30,
          -fh * 0.5 - 30 - (i % 10 === 0 ? 22 : i % 5 === 0 ? 12 : 5)
        );
      c.stroke();
      varnish(f.lights, mid - fh / 2 - 40);
      for (const i of [-24, -21, 20, 24, 57])
        arc(r2 + sign(i) * fh * 0.5 + i, c2, os?.Rail || '#733634', 0.78);
    }
    for (let i = Math.round(pos) - 4; i <= Math.round(pos) + 4; i++) {
      const off = i - pos - f.door * 2.85;
      c.save();
      c.translate(0, c2);
      c.rotate((off * step) / r2);
      c.translate(0, -r2);
      c.globalAlpha *= cut(1.05 - 0.142 * abs(off));
      const theta = (off * step) / r2;
      for (let s = -6; !g.minimal && s <= 6; s++) {
        const x = (s * step) / 13,
          yy = (x * x) / (2 * r2);
        for (let l of [-1, 1]) {
          const py = yy + l * (fh * 0.5 + 10),
            dx = sin(theta) * (r2 - py) + cos(theta) * x;
          const amount = lightAt(f.lights, dx, mid + py);
          c.fillStyle = os
            ? amount > 0.3
              ? os.Hot
              : os.Echo
            : 'rgb(' +
              (174 + 81 * amount) +
              ',' +
              (82 + 125 * amount) +
              ',' +
              (75 + 97 * amount) +
              ')';
          c.fillRect(x - step / 60, py - 2, step / 30, 4.5);
        }
      }
      picture(
        red,
        exposed(sequences[arrangement], i, pos),
        -step / 2 + 6,
        -fh * 0.5 + 2,
        step - 12,
        fh - 3
      );
      const opacity = c.globalAlpha;
      c.globalAlpha *= bump(off / 0.58);
      if (c.globalAlpha > 0.005)
        picture(
          pale,
          exposed(sequences[arrangement], i, pos),
          -step / 2 + 6,
          -fh * 0.5 + 2,
          step - 12,
          fh - 3
        );
      const reflection = lightAt(f.lights, sin(theta) * r2, mid);
      if (reflection > 0.003) {
        c.globalAlpha = opacity * reflection * 0.25;
        c.globalCompositeOperation = 'lighter';
        picture(
          still,
          exposed(sequences[arrangement], i, pos),
          -step / 2 + 6,
          -fh * 0.5 + 2,
          step - 12,
          fh - 3
        );
      }
      c.restore();
    }
    c.beginPath();
    c.strokeStyle = os?.Text || '#ffd2bc';
    c.lineWidth = 1.9;
    for (let i of [-1, 1])
      for (let dir of [-1, 1]) {
        const x = dir * (step / 2 - 2),
          y = mid + i * (fh / 2 + 4);
        c.moveTo(x - dir * 15, y);
        c.lineTo(x, y);
        c.lineTo(x, y - i * 16);
      }
    c.moveTo(0, mid - fh / 2 - 25);
    c.lineTo(0, mid - fh / 2 - 58);
    c.shadowBlur = 10 * z;
    c.shadowColor = os?.Accent || '#ff3340';
    c.stroke();
  }
  function drawReels(f, cy) {
    const dark = c.globalAlpha;
    c.fillStyle = os?.Panel || '#080304';
    c.beginPath();
    c.arc(0, cy, reelHub() - reelMid + spacing + 36, 0, 2 * pi);
    c.fill();
    for (const row of popular.rows) {
      const { radius, focus, height, step, position, frames, alpha, hot } = row;
      if (alpha < 0.005) continue;
      c.save();
      c.globalAlpha = dark * alpha * (0.55 + 0.45 * focus + 0.27 * hot);
      if (!g.minimal)
        for (const dir of [-1, 1])
          arc(radius + dir * (height / 2 + 9 + 10 * focus), cy, os?.Rail || '#753539', 0.94);
      for (let index = Math.round(position) - 4; index <= Math.round(position) + 4; index++) {
        const d = index - position - f.door * 2.85,
          angle = (d * step) / radius;
        const x = radius * sin(angle),
          id = exposed(frames, index, position);
        const power = (1 - smooth(0.34, 0.54, abs(x) / g.w)) * (1 - smooth(3.54, 4.46, abs(d)));
        if (power < 0.005) continue;
        c.save();
        c.translate(0, cy);
        c.rotate(angle);
        c.translate(0, -radius);
        c.globalAlpha *= power;
        const share = focus * bump(d / 0.54);
        c.fillStyle = share > 0.62 ? os?.Echo || '#c76963' : os?.Rail || '#7b3737';
        for (let i = -6; !g.minimal && i <= 6; i++) {
          const tx = (i * step) / 13;
          for (const dir of [-1, 1]) {
            if (!i && dir < 0 && focus > 0.5 && abs(d) * step < 104) continue;
            const ty = (tx * tx) / (2 * radius) + dir * (height / 2 + 5 + 5 * focus);
            c.fillRect(tx - step / 62, ty - 1.6, step / 31, 2 + 2.6 * focus);
          }
        }
        const pad = 4 + 2 * focus;
        c.globalAlpha *= focus + (1 - focus) * smooth(0.12, 0.95, abs(d)) * 0.69;
        picture(red, id, -step / 2 + pad, -height / 2 + 2, step - 2 * pad, height - 3);
        c.globalAlpha *= share;
        if (c.globalAlpha > 0.006)
          picture(pale, id, -step / 2 + pad, -height / 2 + 2, step - 2 * pad, height - 3);
        c.restore();
      }
      c.globalAlpha = dark * alpha * focus;
      c.beginPath();
      c.strokeStyle = os?.Text || '#ffd2bc';
      c.lineWidth = 1.9;
      for (let i of [-1, 1])
        for (let dir of [-1, 1]) {
          const x = dir * (step / 2 - 2),
            y = cy - radius + i * (height / 2 + 4) + (x * x) / (2 * radius);
          c.moveTo(x - dir * 15, y);
          c.lineTo(x, y);
          c.lineTo(x, y - i * 16);
        }
      c.shadowBlur = (10 * canvas.height) / g.h;
      c.shadowColor = os?.Accent || '#ff3340';
      c.stroke();
      c.restore();
    }
  }
}
