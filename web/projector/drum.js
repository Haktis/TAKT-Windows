const $ = (s) => document.querySelector(s);
const screenEl = $('#screen'),
  ink = $('#ink');
let pen = ink.getContext('2d');
let canvas = $('#glass');
const nav = [...document.querySelectorAll('nav button')],
  project = $('#project');
const systemMotion = matchMedia('(prefers-reduced-motion: reduce)');
let userMotion = false;
const preferred = {
  get matches() {
    return userMotion ? !!option.motion : systemMotion.matches;
  }
};
const names = ['HOME', 'POPULAR', 'HISTORY'];
// Slot zero is the unexposed frame. The strips contain indices, never API ids.
const films = [{ title: { name: 'TAKT' }, name: 'TAKT', position: 0, duration: 0 }];
const sequences = [[], [], []];
const pi = Math.PI,
  abs = Math.abs,
  sign = Math.sign,
  sin = Math.sin,
  cos = Math.cos;
const mod = (n, k) => ((n % k) + k) % k,
  cut = (v, l = 0, h = 1) => Math.max(l, Math.min(v, h));
const smooth = (a, b, x) => {
  const y = cut((x - a) / (b - a));
  return y * y * (3 - 2 * y);
};
const z2 = (v) => String(v).padStart(2, '0');
const tc = (sec) =>
  [Math.floor(sec / 3600), Math.floor((sec % 3600) / 60), sec % 60].map(z2).join(':');
let g,
  render,
  ready = false,
  raf = 0,
  previous = 0,
  time = 0;
let slot = 0,
  arrangement = 0,
  target = 0,
  journeys = [0, 0, 0];
let pos = 0,
  vel = 0,
  bearing = 0,
  tiltVel = 0,
  depth = 0,
  depthVel = 0,
  deep = false;
let pressAge = 40,
  recoil = 0,
  recoilSpeed = 0,
  power = 0,
  travelAge = 40,
  zoomAge = 40;
let drag = null,
  over = -20,
  contactHeat = 0,
  filmHeat = 0,
  wheelPool = 0,
  wheelTime = -1;
let firstExposures = 2,
  copyingExposure = false;
const reflections = [];
const unlit = [0, 0, 1, 0];
let showId = 0,
  resolveTime = 40,
  direction = 1,
  navHeat = [0, 0, 0];
let beatClock = 1.1,
  beatCount = 0,
  wordKey = '',
  lastPoint = null,
  locked = false;
const slotAt = (i) =>
  sequences[arrangement][mod(Math.round(i), sequences[arrangement].length)] || 0;
const active = () => slotAt(Math.round(pos));
function makeGL() {
  const gl = canvas.getContext('webgl2', {
    alpha: false,
    antialias: false,
    preserveDrawingBuffer: false,
    depth: false,
    stencil: false,
    powerPreference: 'high-performance'
  });
  if (!gl) return null;
  const pr = gl.createProgram();
  function shader(kind, src) {
    const sh = gl.createShader(kind);
    gl.shaderSource(sh, src.trim());
    gl.compileShader(sh);
    if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) throw Error(gl.getShaderInfoLog(sh));
    gl.attachShader(pr, sh);
  }
  shader(
    gl.VERTEX_SHADER,
    `#version 300 es
    void main(){
      vec2 p=vec2(float((gl_VertexID<<1)&2),float(gl_VertexID&2));
      gl_Position=vec4(p*2.-1.,0.,1.);
    }`
  );
  shader(gl.FRAGMENT_SHADER, glsl);
  gl.linkProgram(pr);
  if (!gl.getProgramParameter(pr, gl.LINK_STATUS)) throw Error(gl.getProgramInfoLog(pr));
  gl.useProgram(pr);
  const u = {};
  for (let n of [
    'tint',
    'perforate',
    'black',
    'desktop',
    'minimal',
    'panel',
    'contact',
    'still',
    'printSize',
    'res',
    'negative',
    'rings',
    'drive',
    'pulse',
    'glareA',
    'glareB',
    'plane',
    'film',
    'slots',
    'bench',
    'shutter',
    'signalMode',
    'crop',
    'popularOn',
    'lastFrame',
    'change',
    'reels',
    'rig',
    'scales',
    'grip',
    'red',
    'rose',
    'ivory'
  ])
    u[n] = gl.getUniformLocation(pr, n);
  for (const name of ['lanes', 'focus'])
    u[name] = [0, 1, 2].map((i) => gl.getUniformLocation(pr, name + '[' + i + ']'));

  gl.uniform3fv(u.red, rgb(palette.ember));
  gl.uniform3fv(u.rose, rgb(palette.hot));
  gl.uniform3fv(u.ivory, rgb(palette.bone));
  const texture = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, texture);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, plate);

  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.uniform1i(u.negative, 0);
  const projectStill = stillTexture(gl, u);
  screenEl.dataset.engine = 'glass';
  return glassSurfaces(gl, (state) => {
    gl.useProgram(pr);
    gl.viewport(0, 0, canvas.width, canvas.height);
    gl.uniform2f(u.res, canvas.width, canvas.height);
    gl.uniformMatrix3fv(u.tint, false, tints[option.colour]);
    const stock = stocks[option.colour];
    gl.uniform3fv(u.black, rgb(stock.base));
    gl.uniform1i(u.desktop, Number(!!stock.desktop));
    gl.uniform1i(u.minimal, Number(g.minimal));
    gl.uniform3fv(u.panel, rgb(stock.desktop?.Panel || stock.base));
    gl.uniform3fv(u.contact, rgb(stock.index));
    gl.uniform4f(u.rings, g.r, g.r2, g.step, g.mid);
    gl.uniform4f(u.drive, pos, vel, state.wind, state.breath);
    gl.uniform2f(u.pulse, preferred.matches ? 0 : time, state.beat);
    gl.uniform4fv(u.glareA, state.lights[0] || unlit);
    gl.uniform4fv(u.glareB, state.lights[1] || unlit);
    gl.uniform4f(u.plane, depth, state.heat, state.crest, g.w);
    gl.uniform3f(u.film, g.fh, state.shutter, filmHeat);
    gl.uniform4f(u.grip, state.seat, state.open, state.pull, state.lean);
    gl.uniform4f(u.rig, state.side, state.radius, state.edge, state.door);
    gl.uniform3f(u.scales, state.clock, films[active()].duration / 60, state.cal || 0);
    updateTexture(gl, texture);
    projectStill();
    gl.uniform1iv(u.slots, filmWindow);
    if (arrangement === 1) gl.uniform1iv(u.reels, reelFrames);
    reelUniforms(gl, u, state);
    const b = state.bench;
    gl.uniform4f(u.bench, b?.iris || 0, b?.centre || 0, b?.size || 1, b?.rotation || 0);
    gl.uniform2f(u.crop, option.picture, filmAspect(active()));
    gl.uniform1i(u.signalMode, b?.key === 'colour' ? 1 : 0);
    gl.uniform2f(u.shutter, b?.blink || 0, b?.roll || 0);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  });
}
// The plate stays centred, with extra space above and below it at low DPI.
// Pointer events, the two renderers and native buttons use this same projection.
const screenHeight = (n) => (100 * n) / g.h + '%';
const screenY = (y) => screenHeight(y + g.pad);
function resize() {
  const dpi = percentValue('uiScale') / 100;
  const curvature = percentValue('curvature') / 100;
  const h = 900 / dpi,
    pad = (h - 900) * 0.5;
  const w = (innerWidth * h) / innerHeight;
  const baseRadius = Math.max(715, w * 0.67, (w * w) / 3760 + 235);
  const r = baseRadius / curvature,
    r2 = Math.max(1040, w * 0.85) / curvature;
  const scale = cut((w * dpi) / 1210, 0.62, 1.19),
    spread = Math.min(0.286 * 900 * scale, 0.292 * w);
  const step = cut(w * dpi * 0.158, Math.min(203, w * 0.417), 286);
  const fh = Math.min(153, (step - 11) * 0.554),
    mid = 695 + Math.min(0, pad * 0.32);
  const extra = Math.max(0, pad * 0.77);
  const minimal = option.uiMode === 1;
  g = { w, h, dpi, pad, extra, baseRadius, r, r2, scale, spread, step, fh, mid, minimal };
  screenEl.dataset.uiMode = minimal ? 'minimal' : 'ballistic';
  screenEl.style.setProperty('--ui-dpi', dpi);
  screenEl.dataset.dpi = String(percentValue('uiScale'));
  screenEl.dataset.curvature = String(percentValue('curvature'));
  $('#synopsis').style.top = screenY(344);
  const ratio = Math.min(2, devicePixelRatio || 1);
  const width = Math.max(1, Math.round(innerWidth * ratio));
  const height = Math.max(1, Math.round(innerHeight * ratio));
  if (canvas.width !== width || ink.width !== width) canvas.width = ink.width = width;
  if (canvas.height !== height || ink.height !== height) canvas.height = ink.height = height;
  render?.clear?.();
  plates.clear();
  layoutUtility();
  if (adjust.on) setupButtons();
  else layoutControls();
  wordKey = '';
  wake();
}
function layoutControls() {
  const { w, spread, scale } = g;
  const size = (el, x, y, b, h, a = 0) => {
    Object.assign(el.style, {
      left: 50 + (x / w) * 100 + '%',
      top: screenY(y),
      width: (b / w) * 100 + '%',
      height: screenHeight(h),
      transform: 'translate(-50%,-50%) rotate(' + a + 'rad)'
    });
  };
  if (rack.on) {
    const L = layerGeometry();
    size(nav[0], L.gripX, L.gripY, 64, 126);
    if (!rack.section) {
      for (const i of [1, 2])
        size(
          nav[i],
          filterX(i - 1, L),
          filterY() - 7 * L.u,
          Math.min(L.width * 0.47, 198 * L.u),
          72 * L.u
        );
      size(project, L.centre, latch(rack.index), L.width - 100 * L.u, 49);
    } else {
      for (const i of [1, 2])
        size(nav[i], i === 1 ? L.audio : L.sub, L.cy, L.wheel * 1.65, L.wheel * 1.65);
      size(project, -L.w * 0.04, 824, 125, 57);
    }
  } else {
    nav.forEach((b, i) =>
      size(b, ...navPoint(i), Math.min(156 * scale, 0.304 * w), 58, navAngle(i))
    );
    size(
      project,
      0,
      slot === 1 ? 334 : 384,
      Math.min(0.86 * w, 590 * scale),
      slot === 1 ? 148 : 152
    );
  }
}
const navAngle = (i) => Math.asin(((i - 1) * g.spread) / g.r);
const navPoint = (i) => radialPoint(0, 116 + g.r, g.r - 76, navAngle(i));
const baseline = (i) => navPoint(i)[1];
function stroke(move, tint, width = 1, glow = 0) {
  pen.save();
  pen.strokeStyle = tint;
  pen.lineWidth = width;
  pen.lineJoin = 'miter';
  pen.lineCap = 'butt';
  if (glow) {
    pen.shadowColor = tint;
    pen.shadowBlur = (glow * ink.height) / g.h;
  }
  pen.beginPath();
  move(pen);
  pen.stroke();
  pen.restore();
}
function bearer(x, y, width, height, amt, tint, lum) {
  pen.save();
  pen.globalAlpha *= cut(amt);
  stroke(
    (c) => {
      for (let dir of [-1, 1]) {
        const p = x + dir * width;
        c.moveTo(p - dir * 8, y - height);
        c.lineTo(p, y - height);
        c.lineTo(p, y + height);
        c.lineTo(p - dir * 8, y + height);
      }
    },
    tint,
    1.95,
    lum
  );
  pen.restore();
}
function setButtons() {
  layoutUtility();
  project.removeAttribute('aria-description');
  for (const b of nav) b.removeAttribute('aria-description');
  if (adjust.on) {
    setupButtons();
    return;
  }
  delete screenEl.dataset.panel;
  const name = displayTitle(rack.on ? rack.id : showId < 0 ? slotAt(target) : showId);
  project.setAttribute(
    'aria-label',
    (deep
      ? 'Return from '
      : rack.section
        ? 'Play '
        : rack.on
          ? 'Select tracks for '
          : 'Open sources for ') + name
  );
  nav.forEach((b, i) => {
    const what =
      i === 0
        ? rack.section && !rack.items?.external
          ? 'Return to sources'
          : 'Reset to film'
        : rack.section
          ? sections[i]
          : ['Audio', 'Subtitle'][i - 1] +
            ' preference, ' +
            preference(i - 1) +
            ', ' +
            (prefs[i - 1] + 1) +
            ' of ' +
            prefLists[i - 1].length;
    b.setAttribute('aria-label', rack.on ? what : names[i]);
    if ((rack.on && !rack.section) || (rack.on && i === 0)) b.removeAttribute('aria-pressed');
    else b.setAttribute('aria-pressed', String(i === (rack.on ? rack.section : slot)));
    b.tabIndex = deep ? -1 : 0;
  });
  layoutControls();
  screenEl.dataset.face = titleFace.name;
  screenEl.dataset.layer = rack.on ? (rack.section ? 'TRACKS' : 'SOURCES') : 'GATE';
  screenEl.dataset.tagline = films[showId]?.title.tagline || '00';
  screenEl.dataset.reel = slot === 1 ? reelNames[reelIndex()] : '';
  screenEl.dataset.episode = slot === 1 && showId > 0 ? episodic(requestTitle(showId)) : '';
  if (rack.on) updateSelection();
  document.title =
    'TAKT / ' +
    (rack.on ? (rack.section ? 'TRACKS' : 'SOURCES') : names[slot]) +
    ' / ' +
    (slot === 1 && !rack.on ? reelNames[reelIndex()] + ' / ' : '') +
    name;
}
function paintText(f) {
  const key = [
    Math.round(bearing * 120),
    Math.round(f.breath * 50),
    Math.round(depth * 120),
    Math.round(f.shutter * 150),
    slot,
    arrangement,
    showId,
    Math.round(pos * 96),
    Math.round(f.wind * 75),
    Math.min(24, Math.floor(resolveTime / 0.0125)),
    Math.round(contactHeat * 50),
    Math.round(filmHeat * 48),
    ...navHeat.map((x) => Math.round(x * 30))
  ].join();
  // The trace has its own continuous pulse. Reuse the engraved surface once
  // both springs, the lettering and the last moving reflection have settled.
  const moving =
    taglineRoll.offset !== 0 ||
    (f.door > 0 &&
      !preferred.matches &&
      (f.door < 1 || f.transfer > 0.0001 || f.busy || f.lights.length > 0 || abs(recoil) > 0.002));
  const exposure =
    !render.surfaces && rack.on && !rack.section && !preferred.matches ? Math.floor(time * 30) : 0;
  const calibration = f.bench ? calibrationKey(f) : '';
  const labelKey =
    key +
    calibration +
    '|' +
    [rack.on, rack.rev, rack.hot, rack.section, exposure, arrangement === 1 ? reelKey() : 0].join();
  if (!moving && labelKey === wordKey && f.clock === timeAtGate() / 60) return;
  wordKey = moving || f.clock !== timeAtGate() / 60 ? '' : labelKey;
  const z = ink.height / g.h,
    scale = g.scale;
  pen.setTransform(z, 0, 0, z, ink.width / 2 + z * f.lean, z * g.pad);
  if (render.surfaces) {
    render.surfaces.length = 0;
    render.newInk = true;
  }
  pen.clearRect(-g.w / 2 - 9, -1 - g.pad, g.w + 18, g.h + 2);
  // Hold a complete exposure on the glass until the compositor presents its first GPU frame.
  if (f.door > 0 || option.colour) firstExposures = 0;
  copyingExposure = firstExposures > 0;
  if (firstExposures > 0) {
    pen.drawImage(canvas, -g.w / 2, -g.pad, g.w, g.h);
    firstExposures--;
    wordKey = '';
  }
  if (f.bench && f.door > 0.49) {
    paintSettings(f);
    return;
  }
  if (f.door > 0.49) {
    paintSources(f);
    return;
  }
  const title = films[showId];
  const lit = '#f1f3f4',
    red = '#ff5a58';
  pen.save();
  pen.globalAlpha = 1 - smooth(0.085, 0.65, depth);
  if (f.door < 0.76) {
    pen.save();
    pen.globalAlpha *= 1 - smooth(0.01, 0.43, f.door);
    const pivot = g.mid + g.r2 + f.shutter * 136 + 290 * f.door;
    pen.translate(0, pivot);
    pen.rotate(f.wind * 0.024 + depth * 0.34);
    pen.scale(1 + depth * 0.38 + f.breath * 0.017, 1 + depth * 0.38 + f.breath * 0.017);
    pen.translate(0, -pivot);
    if (!g.minimal) engraveHome(f);
    if (arrangement === 1) engravePopular(f);
    pen.restore();
  }
  pen.globalAlpha *= 1 - smooth(0.012, 0.47, f.door);
  pen.translate(0, 450);
  pen.rotate(-0.53 * f.door);
  pen.scale(1 + f.door * 0.83, 1 + f.door * 0.83);
  pen.translate(0, -450);
  const ky = 1 + depth * 0.34 + f.breath * 0.019;
  pen.translate(0, g.mid + g.r2);
  pen.rotate(f.wind * 0.018 + depth * 0.31);
  pen.scale(ky, ky);
  pen.translate(0, -g.mid - g.r2);
  navigation();
  // Changing titles resolve in-place. The clock never scrambles.
  pen.globalAlpha *= 1 - smooth(0.22, 0.9, f.shutter);
  pen.translate(0, 39 * f.shutter);
  if (arrangement === 1) popularTitle(f);
  else paintResume(f, title, scale, z, lit, red);
  pen.restore();
  if (f.door > 0 && !f.bench) paintSources(f);
  if (depth > 0.55) {
    const readout = 'II   ' + tc(arrangement === 1 ? 0 : title.position);
    pen.save();
    pen.globalAlpha = smooth(0.6, 0.98, depth);
    line(readout, 0, 843, 1.6 * scale, 0.3, '#0c0405', 16, 0.95);
    line(readout, 0, 843, 1.6 * scale, 0.3, lit, 3, 0.94);
    pen.restore();
  }
}
function paintResume(f, title, scale, z, lit, red) {
  const text = displayTitle(showId);
  if (!showId) {
    projectedTitle(text, 364, scale);
    line('SEARCH', 0, 477, 1.58 * scale, 1.6, palette.peach, 4);
    return;
  }
  const titleY = 361,
    metaY = 442,
    trackY = 514;
  pen.save();
  pen.translate(-f.wind * 38, 4 * f.breath);
  pen.rotate(f.wind * 0.021);
  projectedTitle(text, titleY, scale);
  const v = title.history;
  const specs =
    [
      arrangement === 2 ? historyDate(v) : title.title.year,
      episodic(title.title),
      title.size,
      title.audio
    ]
      .filter(Boolean)
      .join('   /   ') || upper(title.title.kind);
  const glyph = Math.min(1.38 * scale, (0.872 * g.w) / letterWidth(specs, 1, 0.65));
  stamp('format' + specs, 0, metaY, letterWidth(specs, glyph, 0.65) + 22, 45, () =>
    line(specs, 0, 0, glyph, 0.65, '#e1aca0', 2.4, 0.99, 1.035)
  );
  pen.restore();
  const mult = Math.min(scale, g.w / 668),
    hot = contactHeat;
  const total = title.duration,
    done = title.position,
    pct = total ? cut(done / total) : 0;
  const length = 283 * mult,
    start = -length * 0.5 + 15 * mult,
    end = start + length,
    elapsed = start + length * pct;
  const clockSize = 1.48 * mult;
  const ltime = start - 70 * mult;
  const ptx = ltime - 84 * mult;
  pen.save();
  pen.translate(ptx, trackY);
  pen.scale(mult, mult);
  const flash = 18 + hot * 8;
  const blob = pen.createRadialGradient(0, 0, 0, 0, 0, flash * 2.7);
  blob.addColorStop(0, 'rgba(249,45,33,' + (0.34 + hot * 0.33) + ')');
  blob.addColorStop(0.52, 'rgba(255,24,16,.059)');
  blob.addColorStop(1, 'rgba(255,20,20,0)');
  pen.fillStyle = blob;
  pen.fillRect(-90, -90, 180, 180);
  pen.shadowColor = red;
  pen.shadowBlur = (9 + hot * 7) * z;
  pen.fillStyle = hot > 0.5 ? lit : '#ff7d69';
  pen.beginPath();
  pen.moveTo(-7, -11);
  pen.lineTo(10, 0);
  pen.lineTo(-7, 11);
  pen.closePath();
  pen.fill();
  pen.restore();
  stamp(
    'times' + done + '/' + total,
    0,
    trackY,
    (end + 70 * mult) * 2 + letterWidth(tc(done), clockSize, 0) + 22,
    44,
    () => {
      line(tc(done), ltime, 0, clockSize, 0, lit, 3);
      line(tc(total), end + 70 * mult, 0, clockSize, 0, '#d7a59c', 2);
    }
  );
  stroke(
    (c) => {
      c.moveTo(start, trackY);
      c.lineTo(end, trackY);
    },
    '#8a4446',
    1.2
  );
  for (let n = 0; !g.minimal && n < 65; n++) {
    const x = start + (n * length) / 64,
      h = (n % 8 === 0 ? 5.8 : 2.4) * mult;
    pen.fillStyle = x < elapsed ? '#fa796b' : '#884545';
    pen.fillRect(x - 0.54, trackY - h, 1.08, h * 2);
  }
  stroke(
    (c) => {
      c.moveTo(start, trackY);
      c.lineTo(elapsed, trackY);
    },
    '#ff4855',
    2.8 + hot * 0.79,
    6
  );
  stroke(
    (c) => {
      c.moveTo(elapsed, trackY - 9 * mult);
      c.lineTo(elapsed, trackY + 9 * mult);
    },
    lit,
    2.4,
    6
  );
  runliner();
}
// Throw one reflection across the bevels, starting near the contact. Successive
// detents share the same pass until the first highlight has cleared the gate.
function affect(force, x, y, travel = 0) {
  wake();
  if (preferred.matches || (force < 0.2 && (drag?.active || (pressAge < 0.26 && power > 0.2))))
    return;
  power = force;
  pressAge = 0;
  // Kick the current spring. Repeated inputs can't reset its displacement.
  const limit = 0.874 * force;
  const speed = 19 * Math.sqrt(Math.max(0, limit * limit - recoil * recoil)) - 5.5 * recoil;
  recoilSpeed = Math.max(recoilSpeed, speed);
  if (force < 0.3) return;
  const dir = travel || -sign(x) || 1;
  const prev = reflections[0];
  if (prev && time - prev.start < 0.163 && prev.dir === dir) {
    prev.energy = Math.max(prev.energy, force);
    return;
  }
  const startX = travel ? -dir * 0.26 : cut(x / g.w, -0.32, 0.32) - dir * 0.115;
  reflections.unshift({ start: time, dir, startX, tilt: y < 340 ? 0.36 : 0.21, energy: force });
  reflections.length = Math.min(2, reflections.length);
}
function specular() {
  if (preferred.matches) reflections.length = 0;
  while (reflections.length && time - reflections.at(-1).start > 0.5) reflections.pop();
  return reflections.map(({ start, dir, startX, tilt, energy }) => {
    const f = cut((time - start) / 0.5);
    const x = (startX + (0.47 * dir - startX) * (f * (1.34 - 0.34 * f))) * g.w;
    const gain = energy * smooth(0, 0.15, f) * (1 - smooth(0.39, 1, f));
    return [x, gain, cut(0.03 * g.w, 31, 77), dir * tilt];
  });
}
function choose(next, pt = { x: 0, y: 690 }) {
  if (arrangement !== slot) {
    selectNewAt += next - Math.round(target);
    return;
  }
  if (target === next) return;
  advanceCatalogue(next);
  direction = sign(next - target);
  target = next;
  affect(0.73, pt.x, pt.y, -direction);
}
function visit(i) {
  if (i === 1) loadPopular();
  if (deep) {
    zoom(false);
    return;
  }
  if (slot === i) {
    affect(0.46, (i - 1) * g.spread, baseline(i));
    return;
  }
  if (slot === arrangement) journeys[slot] = Math.round(target);
  const dir = sign(i - slot);
  slot = i;
  travelAge = 0;
  // The change is made behind a closed shutter, before the next strip seats.
  selectNewAt = journeys[i];
  target = i === arrangement ? selectNewAt : Math.round(pos) + dir;
  transitionDir = dir;
  affect(1.25, (i - 1) * g.spread, baseline(i));
  setButtons();
}
let selectNewAt = 0,
  transitionDir = 1;
function zoom(value) {
  if (value === deep) return;
  if (document.activeElement instanceof HTMLButtonElement) document.activeElement.blur();
  deep = value;
  zoomAge = 0;
  affect(0.91, 0, 490);
  setButtons();
}
function tick(dt) {
  const reduced = preferred.matches;
  time += dt;
  pressAge += dt;
  travelAge += dt;
  resolveTime += dt;
  zoomAge += dt;
  beatClock += dt;
  const cycle = 1.89 + 0.2 * sin(beatCount * 3.54) + 0.07 * sin(beatCount * 0.96);
  if (beatClock > cycle) {
    beatClock -= cycle;
    beatCount++;
  }
  if (arrangement !== slot && (travelAge >= 0.128 || reduced)) {
    const delta = transitionDir * 0.79;
    arrangement = slot;
    pos = selectNewAt - delta;
    target = selectNewAt;
    vel = transitionDir * 7;
    direction = transitionDir;
    showId = -1;
    setButtons();
  }
  // Integrate in short slices. Reversals keep their current angular momentum.
  for (let n = 0; n < dt; n += 1 / 235) {
    const h = Math.min(1 / 235, dt - n);
    vel += reelForce(target - pos, vel, drag?.active ? 44 : 15.9) * h;
    pos += vel * h;
    if (taglineRoll.offset || taglineRoll.velocity) {
      taglineRoll.velocity += reelForce(-taglineRoll.offset, taglineRoll.velocity) * h;
      taglineRoll.offset += taglineRoll.velocity * h;
    }
    recoilSpeed += (-391 * recoil - 11 * recoilSpeed) * h;
    recoil += recoilSpeed * h;
    tiltVel += ((slot - bearing) * 191 - 22 * tiltVel) * h;
    bearing += tiltVel * h;
    depthVel += ((Number(deep) - depth) * 144 - 21 * depthVel) * h;
    depth = cut(depth + depthVel * h);
  }
  if (reduced || abs(recoil) + abs(recoilSpeed) < 0.0003) {
    recoil = 0;
    recoilSpeed = 0;
  }
  if (reduced || abs(target - pos) + abs(vel) < 0.00075) {
    vel = 0;
    pos = target;
  }
  if (reduced || abs(slot - bearing) + abs(tiltVel) < 0.0005) {
    tiltVel = 0;
    bearing = slot;
  }
  if (reduced || abs(Number(deep) - depth) + abs(depthVel) < 0.0005) {
    depthVel = 0;
    depth = Number(deep);
  }
  const chosen = travelAge < 0.41 && slot === arrangement ? slotAt(Math.round(target)) : active();
  if (slot === arrangement && chosen !== showId) {
    showId = chosen;
    resolveTime = 0;
    setButtons();
  }
  const fade = reduced ? 1 : 1 - Math.exp(-dt * 14);
  contactHeat += (Number(over === 3) - contactHeat) * fade;
  filmHeat += (Number((over >= 4 && over < 20) || !!(drag && drag.active)) - filmHeat) * fade;
  for (let i = 0; i < 3; i++) navHeat[i] += (Number(over === i) - navHeat[i]) * fade;
  const crest = g.spread * (bearing - 1);
  const a = pressAge;
  const heat = reduced ? 0 : power * Math.exp(-3.55 * a) * smooth(0, 0.034, a);
  const beat = reduced
    ? 0
    : Math.exp(-((beatClock - 0.136) ** 2) / 0.008) +
      0.47 * Math.exp(-((beatClock - 0.34) ** 2) / 0.012);
  const jump = reduced ? 0 : Math.exp(-6.3 * travelAge) * sin(12.5 * travelAge);
  const shutter = reduced ? 0 : smooth(0, 0.122, travelAge) * (1 - smooth(0.145, 0.435, travelAge));
  const wind = reduced
    ? 0
    : 0.835 * cut(0.046 * vel + 0.062 * tiltVel + 0.7 * jump * transitionDir, -1.15, 1.15);
  const state = {
    beat,
    heat,
    crest,
    wind,
    shutter,
    breath: recoil + 0.94 * jump,
    lights: specular()
  };
  advancePopular(dt, state);
  advanceMechanism(dt, state);
  advanceBench(dt, state);
  syncRunliner();
  prepareFrames();
  syncSynopsis();
  render(state);
  paintText(state);
  render.compose?.();
}
function frame(now) {
  raf = 0;
  if (document.hidden || !ready || locked) return;
  const dt = previous ? cut((now - previous) / 1000, 0.0001, 0.075) : 1 / 60;
  previous = now;
  tick(dt);
  if (
    !preferred.matches &&
    !session.active &&
    !(depth === 1 && zoomAge > 1.45 && vel === 0 && resolveTime > 0.5)
  )
    wake();
}
function wake() {
  if (ready && !raf && !document.hidden && !locked) raf = requestAnimationFrame(frame);
}
const point = (e) => ({
  x: ((e.clientX - innerWidth * 0.5) * g.h) / innerHeight,
  y: (e.clientY * g.h) / innerHeight - g.pad
});
function hitAt(pt) {
  const { x, y } = pt;
  if (deep) return { id: 3 };
  if (nearRibs(pt, false)) return { id: 30 };
  for (let i = 0; i < 3; i++) {
    const cy = 116 + g.r - y,
      r = g.r - 76;
    if (
      abs(Math.atan2(x, cy) - navAngle(i)) * r < Math.min(89 * g.scale, 0.154 * g.w) &&
      abs(Math.hypot(x, cy) - r) < 38
    )
      return { id: i };
  }
  if (arrangement === 1) return popularHit(pt);
  if (abs(x) < Math.min(g.w * 0.46, 327 * g.scale) && y >= 307 && y <= 559)
    return { id: y < 476 ? -2 : 3 };
  const v = g.r2 + g.mid - y;
  const m = g.r2 - Math.hypot(x, v);
  const index = Math.round((Math.atan2(x, v) * g.r2) / g.step + pos);
  if (
    abs(m) < g.fh / 2 + 45 &&
    abs(index - pos) < 4.5 &&
    exposed(sequences[arrangement], index, pos)
  )
    return { id: 4 + mod(index, 9), index };
  return { id: -1 };
}
function hover(pt) {
  const h = hitAt(pt);
  if (over !== h.id) {
    over = h.id;
    if (over !== -1) affect(0.126, pt.x, pt.y);
    else wake();
  }
  screenEl.style.cursor =
    drag && (drag.active || drag.axis) ? 'grabbing' : over === -1 ? 'default' : 'pointer';
}
window.addEventListener('pointermove', (e) => {
  if (!ready || utilityEvent(e)) return;
  const pt = point(e);
  lastPoint = pt;
  if (adjust.on) {
    benchPointer(e, pt);
    return;
  }
  if (rack.on) {
    rackMouse(pt);
    return;
  }
  if (drag) {
    if (inPopular() && dragReels(drag, pt)) {
      hover(pt);
      return;
    }
    if (
      abs(pt.x - drag.x) > 5 &&
      !deep &&
      ((drag.hit.id >= 4 && drag.hit.id < 20) || drag.hit.id < 0)
    ) {
      if (!drag.active) {
        drag.active = true;
        affect(0.61, pt.x, pt.y);
      }
      const t = performance.now() / 1000;
      const moved = (drag.x - pt.x) / (inPopular() ? enlarged() : g.step);
      const speed = (moved - drag.moved) / Math.max(t - drag.t, 0.005);
      drag.speed = 0.42 * drag.speed + 0.58 * speed;
      drag.t = t;
      drag.moved = moved;
      const old = Math.round(target);
      advanceCatalogue(drag.start + moved);
      target = drag.start + moved;
      direction = sign(drag.speed) || direction;
      if (old !== Math.round(target)) affect(0.48, pt.x, pt.y, -direction);
    }
  }
  hover(pt);
});
window.addEventListener('pointerdown', (e) => {
  if (!ready || utilityEvent(e) || e.button !== 0 || !e.isPrimary) return;
  e.preventDefault();
  if (document.activeElement instanceof HTMLButtonElement) document.activeElement.blur();
  const pt = point(e);
  if (adjust.on) {
    benchDown(e, pt);
    return;
  }
  if (rack.on) {
    rackDown(e, pt);
    return;
  }
  const hit = hitAt(pt);
  drag = {
    ...pt,
    hit,
    start: target,
    active: false,
    t: performance.now() / 1000,
    moved: 0,
    speed: 0
  };
  screenEl.setPointerCapture(e.pointerId);
  affect(0.25, pt.x, pt.y);
});
function endPointer(e) {
  if (utilityEvent(e)) return;
  if (adjust.on && e.isPrimary) {
    benchUp(e, point(e));
    return;
  }
  if (rack.on && e.isPrimary) {
    rackUp(e, point(e));
    return;
  }
  if (!drag || !e.isPrimary) return;
  const d = drag;
  drag = null;
  const pt = point(e);
  if (d.axis) {
    affect(0.32, pt.x, pt.y);
    hover(pt);
    return;
  }
  if (d.active) {
    const toss = performance.now() / 1000 - d.t < 0.095 ? cut(d.speed * 0.075, -1.8, 1.8) : 0;
    choose(Math.round(target + toss), pt);
  } else if (e.type === 'pointerup') {
    const { id, index } = d.hit;
    if (id === 30) {
      toggleBench(true);
      return;
    }
    if (inPopular() && id >= 20) {
      if (id === 23) {
        if (popular.saved.length && performance.now() / 1000 - d.t >= 0.62) recall(true);
        else markFilm();
      } else if (id === 24) turnEpisode(pt.x < episodeLayout(showId).x ? -1 : 1);
      else {
        const to = id === 25 ? d.hit.reel : id - 20;
        if (to !== reelIndex()) shiftReel(mod(to - reelIndex() + 1, 3) - 1);
        if (id === 25) choose(index, pt);
      }
      hover(pt);
      return;
    }
    if (id === -2) {
      enterPlane();
      return;
    }
    if (id === 3) {
      if (deep) zoom(false);
      else resumeFilm();
    } else if (id >= 0 && id < 3) visit(id);
    else if (id >= 4 && id < 20) {
      if (index === target) {
        enterPlane();
        return;
      } else choose(index, pt);
    }
  }
  hover(pt);
}
window.addEventListener('pointerup', endPointer);
window.addEventListener('pointercancel', endPointer);
document.documentElement.addEventListener('pointerleave', () => {
  over = -1;
  rack.hot = '';
  adjust.over = '';
  lastPoint = null;
  wake();
});
window.addEventListener(
  'wheel',
  (e) => {
    if (utilityEvent(e)) return;
    e.preventDefault();
    if (!ready || drag || rack.tracking || adjust.hold) return;
    const dx = abs(e.deltaX) > abs(e.deltaY) ? e.deltaX : e.deltaY;
    const now = performance.now();
    if (now - wheelTime > 145 || sign(dx) !== sign(wheelPool)) wheelPool = 0;
    wheelTime = now;
    wheelPool += e.deltaMode ? dx * 42 : dx;
    if (abs(wheelPool) > 43) {
      if (adjust.on) benchWheel(point(e), sign(wheelPool));
      else if (rack.on) {
        rackWheel(point(e), sign(wheelPool));
      } else if (inPopular() && popularHit(point(e)).id === 24) turnEpisode(sign(wheelPool));
      else choose(Math.round(target) + sign(wheelPool), point(e));
      wheelPool = 0;
    }
  },
  { passive: false }
);
window.addEventListener('keydown', (e) => {
  if (!ready || e.metaKey || proxyDialog?.open) return;
  if (e.altKey) {
    if (
      !finder.hidden ||
      !['KeyS', 'KeyF', 'KeyP', 'KeyI', 'KeyD', 'Digit1', 'Digit2', 'Digit3', 'Digit4'].includes(
        e.code
      )
    )
      return;
  } else if (utilityKey(e)) return;
  let key = e.key;
  if (!rack.on && !deep && !adjust.on && (e.code === 'Comma' || key === '4')) {
    if (!e.repeat) toggleBench(true);
    e.preventDefault();
    return;
  }
  if (e.ctrlKey) return;
  if (adjust.on && (key.toLowerCase() !== 'f' || adjust.edit)) {
    e.preventDefault();
    benchKey(e);
    wake();
    return;
  }
  if (rack.on && rackKey(e)) {
    e.preventDefault();
    wake();
    return;
  }
  if (rack.on) return;
  if (popularKey(e)) {
    e.preventDefault();
    wake();
    return;
  }
  if (!rack.on && !deep && e.code === 'KeyS') {
    if (!e.repeat) enterPlane();
  } else if (key === 'ArrowRight' || key === 'ArrowLeft') {
    const d = key === 'ArrowRight' ? 1 : -1;
    choose(Math.round(target) + d, { x: d * g.step, y: g.mid });
  } else if (key === 'ArrowUp' || key === 'ArrowDown') {
    visit(mod(slot + (key === 'ArrowUp' ? -1 : 1), 3));
  } else if (['1', '2', '3'].includes(key)) visit(Number(key) - 1);
  else if (key === 'Escape' || key === 'Backspace') {
    if (deep) zoom(false);
    else visit(0);
  } else if (key === 'Enter' || key === ' ') {
    if (e.repeat) {
      e.preventDefault();
      return;
    }
    const k = nav.indexOf(document.activeElement);
    if (k >= 0 && !deep) visit(k);
    else if (!deep && key === 'Enter') {
      if (inPopular() || document.activeElement === project) enterPlane();
      else resumeFilm();
    } else zoom(!deep);
  } else if (key.toLowerCase() === 'f') {
    if (document.fullscreenElement) document.exitFullscreen();
    else screenEl.requestFullscreen().catch(() => {});
  } else return;
  e.preventDefault();
  wake();
});
for (const button of nav) {
  button.addEventListener('focus', () => {
    wordKey = '';
    wake();
  });
  button.addEventListener('blur', () => {
    wordKey = '';
    wake();
  });
}
window.addEventListener('resize', resize);
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    cancelAnimationFrame(raf);
    raf = 0;
    previous = 0;
  } else wake();
});
systemMotion.addEventListener('change', () => {
  wordKey = '';
  wake();
});
canvas.addEventListener('webglcontextlost', (e) => {
  e.preventDefault();
  ready = false;
});
canvas.addEventListener('webglcontextrestored', () => {
  render = makeGL();
  changeStock();
  wordKey = '';
  ready = true;
  wake();
});
function init() {
  showId = active();
  resize();
  try {
    render = makeGL() || makeProof();
  } catch (err) {
    // A browser can expose WebGL and still reject this shader on an older driver.
    console.warn(err);
    const recovery = canvas.cloneNode();
    canvas.replaceWith(recovery);
    canvas = recovery;
    render = makeProof();
  }
  changeStock();
  setButtons();
  ready = true;
  tick(0);
  wake();
  screenEl.dataset.ready = 'true';
  const at = new URLSearchParams(location.search).get('view');
  if (at === 'settings') toggleBench(true);
  else if (at === 'popular') visit(1);
  else if (at === 'sources') enterPlane(0);
  else if (at === 'tracks') enterPlane(1);
}
