// Only the nine exposed teeth on each reel have GPU addresses. Keep a few
// spare cells for the previous exposure, a search result and the lens.
const tileW = 448,
  tileH = 252;
plate.width = 4 * tileW;
plate.height = 8 * tileH;
const contactSheet = plate.getContext('2d', { alpha: false });
const filmWindow = new Int32Array(9);
const cells = new Map(),
  dirtyCells = new Set();
// On paper the same ink values run from pale to dark. Reverse the
// photographic exposure before it reaches that plate, leaving the
// engraved type, vignette and other markings in their usual order.
let paperStock = false;
function printPhoto(ctx, ...args) {
  if (paperStock) ctx.filter = 'invert(1)';
  ctx.drawImage(...args);
  if (paperStock) ctx.filter = 'none';
}
let artClock = 0,
  lastWindow = '',
  frameSet;
function exposed(list, index, origin) {
  const d = index - Math.round(origin),
    n = list.length;
  return n && d >= -Math.floor(n / 2) && d < Math.ceil(n / 2) ? list[mod(index, n)] : 0;
}
function artIndex(id) {
  return id ? (cells.get(id)?.index ?? -1) : -1;
}
function prepareFrames() {
  followFilm();
  const key = [
    arrangement,
    Math.round(pos),
    sequences[arrangement].length,
    showId,
    rack.id,
    popular.from,
    ...popular.rows.map((r) => Math.round(r.position) + '/' + r.frames.length)
  ].join();
  if (key === lastWindow) return;
  lastWindow = key;
  frameSet = new Set([active(), showId, rack.id, popular.from]);
  function windowAt(frames, origin, out, offset) {
    for (let d = -4; d <= 4; d++) {
      const n = Math.round(origin) + d;
      const id = exposed(frames, n, origin);
      frameSet.add(id);
      out[offset + mod(n, 9)] = id;
    }
  }
  windowAt(sequences[arrangement], pos, filmWindow, 0);
  if (arrangement === 1)
    for (const r of popular.rows) windowAt(r.frames, r.position, reelFrames, r.i * 9);
  for (const id of frameSet) if (id >= 0 && films[id]) artCell(id);
  for (const buffer of [filmWindow, reelFrames]) {
    if (buffer === reelFrames && arrangement !== 1) continue;
    for (let i = 0; i < buffer.length; i++) buffer[i] = artIndex(buffer[i]);
  }
}
function artCell(id) {
  let cell = cells.get(id);
  const title = films[id].title;
  const backdrop = title.backdrop || (/^tt\d+$/.test(title.poster) ? title.poster : '');
  const key = [backdrop, title.poster].join('/');
  if (!cell) {
    let index = cells.size;
    if (index >= 32) {
      const oldest = [...cells.values()]
        .filter((c) => !frameSet.has(c.id))
        .sort((a, b) => a.used - b.used)[0];
      index = oldest.index;
      cells.delete(oldest.id);
    }
    const print = document.createElement('canvas');
    print.width = tileW;
    print.height = tileH;
    cell = { id, print, index, tints: new Map() };
    cells.set(id, cell);
    etch(cell, title);
    commitArt(cell);
  }
  cell.used = ++artClock;
  if (cell.key !== key) {
    cell.key = key;
    const options = [backdrop && 'backdrop:' + backdrop, title.poster].filter(Boolean);
    if (options.length) develop(cell, options, key);
  }
  return cell;
}
// Keep film identity readable on local releases or while the catalogue is offline.
function etch(cell, t) {
  const c = cell.print.getContext('2d'),
    name = t.name || 'TAKT';
  const seed = [...name].reduce((a, v) => (a * 31 + v.codePointAt(0)) >>> 0, 1);
  const phase = seed % 31,
    off = (seed % 153) - 76;
  const sky = c.createLinearGradient(0, 0, 0, tileH);
  sky.addColorStop(0, '#151515');
  sky.addColorStop(0.59, '#686868');
  sky.addColorStop(1, '#111');
  c.fillStyle = sky;
  c.fillRect(0, 0, tileW, tileH);
  c.beginPath();
  c.arc(224 + off, 111, 72 + phase, 0, 2 * pi);
  c.fillStyle = '#a5a5a5';
  c.fill();
  for (let n = 0; n < 41; n++) {
    c.beginPath();
    for (let x = 0; x <= tileW; x += 3) {
      const h =
        sin(x * 0.018 + phase + n * 0.077) +
        0.54 * cos(x * 0.055 + 0.65 * phase + n * 0.16) +
        0.28 * sin(x * 0.13 + n * 0.035);
      c.lineTo(x, 112 + n * 3.4 + h * (18 + phase * 0.47));
    }
    c.lineTo(tileW, tileH);
    c.lineTo(0, tileH);
    c.fillStyle = '#111';
    c.fill();
    c.strokeStyle = 'rgba(190,190,190,' + (0.76 - n * 0.014) + ')';
    c.stroke();
  }
  c.fillStyle = '#eee';
  c.font = '21px pt-mono,monospace';
  c.textAlign = 'center';
  c.fillText(name.toUpperCase(), 224, 214, 394);
  if (t.episode) c.fillText(episodic(t), 224, 241);
}
const pendingImages = [];
let processing = 0;
function develop(cell, options, key) {
  if (cell.id === active()) pendingImages.unshift({ cell, options, key });
  else pendingImages.push({ cell, options, key });
  pumpImages();
}
function pumpImages() {
  while (processing < 4 && pendingImages.length) {
    const { cell, options, key } = pendingImages.shift();
    const current = () => cells.get(cell.id) === cell && cell.key === key;
    if (!current()) continue;
    processing++;
    const img = new Image();
    img.decoding = 'async';
    img.src = '/api/poster?id=' + encodeURIComponent(options.shift());
    img
      .decode()
      .then(() => {
        if (!current()) return;
        const ctx = cell.print.getContext('2d');
        const scale = Math.max(tileW / img.width, tileH / img.height);
        const w = img.width * scale,
          h = img.height * scale;
        cell.full = img;
        ctx.imageSmoothingQuality = 'high';
        ctx.drawImage(img, (tileW - w) * 0.5, (tileH - h) * 0.27, w, h);
        commitArt(cell);
        glassImages.delete(cell.id * 2);
        glassImages.delete(cell.id * 2 + 1);
        for (let m = 0; m < 3; m++) plates.delete('crop' + cell.id + m);
        wordKey = '';
        wake();
      })
      .catch(() => {
        if (current() && options.length) develop(cell, options, key);
      })
      .finally(() => {
        processing--;
        pumpImages();
      });
  }
}
function commitArt(cell) {
  cell.tints.clear();
  contactSheet.drawImage(cell.print, (cell.index % 4) * tileW, Math.floor(cell.index / 4) * tileH);
  if (render?.surfaces) dirtyCells.add(cell);
}
function updateTexture(gl, texture) {
  if (!dirtyCells.size) return;
  gl.activeTexture(gl.TEXTURE0);
  gl.bindTexture(gl.TEXTURE_2D, texture);
  for (const c of dirtyCells) {
    if (cells.get(c.id) === c)
      gl.texSubImage2D(
        gl.TEXTURE_2D,
        0,
        (c.index % 4) * tileW,
        Math.floor(c.index / 4) * tileH,
        gl.RGBA,
        gl.UNSIGNED_BYTE,
        c.print
      );
  }

  dirtyCells.clear();
}

// Keep one full-size still outside the contact sheet. No matter how wide
// the display, no print is projected at more than 1.35 times its size.
function stillSize(pic) {
  const scale = Math.min(1.35, Math.min(1190, g.w * 0.84) / pic.width, 574 / pic.height);
  return [pic.width * scale, pic.height * scale];
}
function stillTexture(gl, uniforms) {
  const texture = gl.createTexture();
  gl.activeTexture(gl.TEXTURE2);
  gl.bindTexture(gl.TEXTURE_2D, texture);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
  for (const v of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T])
    gl.texParameteri(gl.TEXTURE_2D, v, gl.CLAMP_TO_EDGE);
  gl.uniform1i(uniforms.still, 2);
  let prev;
  return () => {
    const cell = cells.get(active());
    const pic = cell?.full || cell?.print || plate;
    if (prev !== pic) {
      gl.activeTexture(gl.TEXTURE2);
      gl.bindTexture(gl.TEXTURE_2D, texture);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, pic);
      prev = pic;
    }
    gl.uniform2f(uniforms.printSize, ...stillSize(pic));
  };
}
