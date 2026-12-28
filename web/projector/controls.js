function probeAt(p, L) {
  if (rack.section || abs(p.x - L.probe) > 39 * L.u) return -1;
  for (const entry of rowMap())
    if (entry.alpha > 0.21 && abs(entry.y - p.y) < rowH / 2) return entry.row;
  return -1;
}
function rackHit(p) {
  const L = layerGeometry(),
    { x, y } = p;
  if (abs(y - L.gripY) < 70 && abs(x - L.gripAt(y)) < 39) return 'reset';
  if (rack.section) {
    if (abs(x + L.w * 0.04) < 80 && abs(y - 824) < 33) return 'play';
    if (abs(x + L.w * 0.04) < L.w * 0.36 && abs(y - 170) < 32) return 'file';
    for (let i = 1; i <= 2; i++) {
      const cx = i === 1 ? L.audio : L.sub;
      if (abs(x - cx) < 0.63 * L.wheel + 28 && abs(y - railY(L) - 10) < 40) return 'delay' + i;
      if (Math.hypot(x - cx, y - L.cy) < 0.94 * L.wheel) return i === 1 ? 'audio' : 'sub';
    }
    return '';
  }
  for (const i of [0, 1]) {
    if (
      abs(x - filterX(i, L)) < Math.min(L.width * 0.235, 104 * L.u) &&
      y > filterY() - 46 * L.u &&
      y < filterY() + 32 * L.u
    )
      return 'pref' + i;
  }
  if (Math.hypot(x - L.cx, y - L.cy) < L.radius * 0.93) return 'dial';
  const probe = probeAt(p, L);
  if (probe >= 0) return 'probe' + probe;
  if (x > L.start - 16 && x < L.end + 16) {
    for (const entry of rowMap()) {
      if (entry.alpha > 0.21 && abs(y - entry.y) < rowH / 2) return 'row' + entry.row;
    }
  }
  if (abs(y - 772 - g.extra) < 32 && abs(x - L.centre * 0.24) < L.w * 0.37) return 'file';
  return '';
}
function hitLamp(point) {
  const i = probeAt(point, layerGeometry());
  if (i >= 0 && !rack.tracking.seen.has(i)) {
    rack.tracking.seen.add(i);
    trigger(i);
  }
}
function focusWheel(i) {
  if (!i || rack.section === i) return;
  rack.section = i;
  rack.rev++;
  setButtons();
  wake();
}
function handleReleaseRoll(d, n) {
  const delta = n - d.last;
  if (!delta) return;
  d.last = n;
  ringChange(delta, d.axis);
}
function dragWheel(t, p) {
  const L = layerGeometry(),
    cx = t.axis === 1 ? L.audio : L.sub;
  const dx = p.x - cx,
    dy = p.y - L.cy;
  const diff = t.y - p.y;
  if (Math.hypot(diff, p.x - t.x) < 5 && !t.moved) return;
  t.moved = true;
  const d = rack.drums[t.axis];
  if (t.angle !== undefined) {
    const phi = Math.atan2(dx, -dy);
    t.arc += mod(phi - t.angle + pi, 2 * pi) - pi;
    t.angle = phi;
    const raw = t.begin + (t.arc * (rowTotal(t.axis) - 1)) / (2 * sweepEnd);
    const n = cut(Math.round(raw), 0, rowTotal(t.axis) - 1);
    if (n !== selection(t.axis)) changeRow(t.axis, n);
    d.force = raw < 0 ? -1 + Math.exp(raw * 0.66) : cut(raw - n, -0.48, 0.48);
    d.held = true;
  } else if (!t.axis || t.axis === 2) {
    const along = t.axis ? diff + (p.x - t.x) * 0.8 : diff;
    const raw = t.begin + along / (t.axis ? 42 : rowH);
    handleReleaseRoll(t, Math.round(Math.max(0, raw)) - t.begin);
    d.force = raw < 0 ? -1.28 * (1 - Math.exp(raw * 0.7)) : raw - Math.round(raw);
    d.held = true;
  } else handleReleaseRoll(t, Math.round(diff / (L.wheel * 0.31)));
  affect(0.11, p.x, p.y);
  rack.rev++;
}
function disarmWheels() {
  for (const d of [...rack.drums, ...rack.rolls]) {
    d.held = false;
    d.force = 0;
  }
}
function seekFilter(axis, p) {
  const L = layerGeometry();
  const x = (p.x - filterX(axis, L)) / (railHalf * L.u);
  const index = Math.round(cut((x + 1) * 0.5) * (prefLists[axis].length - 1));
  if (index === prefs[axis]) return;
  filterBy(axis, index - prefs[axis]);
  // The thumb is coupled directly to the point while scrubbing.
  rack.rolls[axis] = drum();
}
function dragFilter(task, p) {
  const u = layerGeometry().u,
    dx = p.x - task.x,
    dy = p.y - task.y;
  if (!task.moved && Math.hypot(dx, dy) < 5) return;
  if (!task.moved) task.vertical = abs(dy) > abs(dx);
  task.moved = true;
  const d = rack.rolls[task.axis];
  const raw = -(task.vertical ? dy : dx) / (86 * u);
  const steps = Math.round(raw);
  if (steps !== task.last) {
    filterBy(task.axis, steps - task.last);
    task.last = steps;
  }
  d.held = true;
  d.force = raw - steps;
  rack.rev++;
  wake();
}
function rackMouse(pt) {
  if (rack.hot === 'file') {
    rack.rev++;
    wake();
  }
  const h = rackHit(pt);
  if (h !== rack.hot) {
    rack.hot = h;
    if (h && h !== 'reset' && !rack.tracking) affect(0.08, pt.x, pt.y);
    else wake();
  }
  const task = rack.tracking;
  const grabbing = task?.type === 'roll' || task?.type === 'filter';
  const canGrab = h === 'audio' || h === 'sub' || h.startsWith('pref');
  screenEl.style.cursor = grabbing
    ? 'grabbing'
    : !h
      ? 'default'
      : h.startsWith('delay')
        ? 'ew-resize'
        : canGrab
          ? 'grab'
          : 'pointer';
  if (!task) return;
  if (task.type === 'probe') {
    // A stroke between sparse touch or mouse samples still closes every key.
    const steps = Math.ceil(Math.hypot(pt.y - task.y, pt.x - task.x) / 10);
    for (let i = 1; i <= steps; i++)
      hitLamp({
        x: task.x + ((pt.x - task.x) * i) / steps,
        y: task.y + ((pt.y - task.y) * i) / steps
      });
    task.x = pt.x;
    task.y = pt.y;
  }
  if (task.type === 'delay') {
    const L = layerGeometry(),
      cx = task.axis === 1 ? L.audio : L.sub;
    if (abs(task.x - pt.x) > 2) task.moved = true;
    const norm = (pt.x - cx) / (L.wheel * 0.61);
    setOffset(norm * offsetSpec(task.axis).limit, task.axis);
  }
  if (task.type === 'roll') dragWheel(task, pt);
  if (task.type === 'filter') dragFilter(task, pt);
  if (task.type === 'seek') seekFilter(task.axis, pt);
}
function rackDown(e, p) {
  const id = rackHit(p),
    L = layerGeometry();
  if (rack.items.inspecting && !rack.section && id !== 'reset') return;
  const task = { id, x: p.x, y: p.y, type: 'simple', last: 0, axis: 0, moved: false };
  rack.tracking = task;
  if (id.startsWith('probe')) {
    task.type = 'probe';
    task.seen = new Set();
    hitLamp(p);
  } else if (id.startsWith('pref')) {
    task.axis = Number(id.at(-1));
    if (
      abs(p.y - filterY() - railDrop * L.u) <= 10 * L.u &&
      abs(p.x - filterX(task.axis, L)) <= (railHalf + 7) * L.u
    ) {
      task.type = 'seek';
      task.moved = true;
      seekFilter(task.axis, p);
    } else {
      task.type = 'filter';
      affect(0.16, p.x, p.y);
    }
  } else if (id === 'reset') {
    rack.hot = id;
    rack.rev++;
    affect(0.2, L.gripX, L.gripY);
  } else if (id.startsWith('delay')) {
    task.axis = Number(id.at(-1));
    task.type = 'delay';
    focusWheel(task.axis);
    rackMouse(p);
  } else if (id.startsWith('row') || id === 'sub' || id === 'audio') {
    task.type = 'roll';
    task.axis = id === 'sub' ? 2 : id === 'audio' ? 1 : 0;
    task.begin = selection(task.axis);
    focusWheel(task.axis);
    if (id === 'sub' && Math.hypot(p.x - L.sub, p.y - L.cy) > 0.47 * L.wheel) {
      task.angle = Math.atan2(p.x - L.sub, L.cy - p.y);
      task.arc = 0;
    }
    affect(0.23, p.x, p.y);
  }
  screenEl.setPointerCapture(e.pointerId);
}
function rackUp(e, p) {
  const t = rack.tracking;
  if ((t?.type === 'probe' || t?.type === 'seek') && e.type === 'pointerup') rackMouse(p);
  rack.tracking = null;
  disarmWheels();
  if (t && !t.moved && e.type !== 'pointercancel') {
    const id = t.id,
      L = layerGeometry();
    if (id === 'reset') {
      if (rackHit(p) === 'reset') leavePlane();
    } else if (id === 'dial') trigger(rack.index);
    else if (id === 'file' && rack.section) cycleFile(1);
    else if (id === 'file' || id === 'play') openNext();
    else if (id.startsWith('pref')) {
      const i = Number(id.at(-1));
      filterBy(i, p.x < filterX(i, L) - 18 * L.u ? -1 : 1);
    } else if (id.startsWith('row')) {
      const i = Number(id.slice(3));
      if (i === rack.index) openNext();
      else {
        const entry = rowMap().find((it) => it.row === i);
        changeRow(
          0,
          entry && entry.delta > 0 && i < rack.index && rack.index >= rowTotal() - 5
            ? i + rowTotal()
            : i
        );
      }
    } else if (id === 'audio') ringChange(p.y < L.cy - 12 ? -1 : 1, 1);
    else if (id === 'sub') {
      if (t.angle !== undefined)
        changeRow(2, Math.round(cut((t.angle / sweepEnd + 1) * 0.5) * (rowTotal(2) - 1)));
      else ringChange(p.x < L.sub - 20 ? -1 : 1, 2);
    }
  }
  rack.rev++;
  wake();
  if (rack.on) rackMouse(p);
  else hover(p);
}
function rackWheel(p, dir) {
  if (rack.items.inspecting && !rack.section) return;
  const hit = rackHit(p);
  if (!rack.section) {
    if (hit.startsWith('pref')) filterBy(Number(hit.at(-1)), dir);
    else ringChange(dir);
    return;
  }
  if (hit === 'file') {
    cycleFile(dir);
    return;
  }
  const focus =
    hit === 'audio'
      ? 1
      : hit === 'sub'
        ? 2
        : hit.startsWith('delay')
          ? Number(hit.at(-1))
          : rack.section;
  focusWheel(focus);
  if (hit.startsWith('delay')) changeOffset(-dir, focus);
  else ringChange(dir, focus);
}
function rackKey(e) {
  const k = e.key,
    tab = nav.indexOf(document.activeElement);
  if (rack.items.inspecting && !rack.section && !['Escape', 'Backspace', 'r', 'R'].includes(k))
    return true;
  if ((k === 'Enter' || k === ' ') && tab >= 0) {
    if (!e.repeat) {
      if (!tab) leavePlane();
      else if (rack.section) {
        focusWheel(tab);
        ringChange(1, tab);
      } else filterBy(tab - 1, e.shiftKey ? -1 : 1);
    }
  } else if (rack.section && (k === 'PageUp' || k === 'PageDown'))
    cycleFile(k === 'PageUp' ? -1 : 1);
  else if (k === 'Escape' || k === 'Backspace') {
    if (!e.repeat) leavePlane();
  } else if (k === 'Home' || k === 'End') {
    if (!rack.section && tab > 0) {
      const axis = tab - 1;
      filterBy(axis, (k === 'Home' ? 0 : prefLists[axis].length - 1) - prefs[axis]);
    } else changeRow(rack.section, k === 'Home' ? 0 : rowTotal() - 1);
  } else if (k === 'ArrowUp' || k === 'ArrowDown' || k === 'PageUp' || k === 'PageDown') {
    const dir = k.endsWith('Up') ? -1 : 1;
    const axis = rack.section && tab > 0 ? tab : rack.section;
    if (!rack.section && tab > 0) filterBy(tab - 1, dir);
    else {
      focusWheel(axis);
      ringChange(dir * (k.startsWith('Page') ? 5 : 1), axis);
    }
  } else if (k === 'ArrowLeft' || k === 'ArrowRight') {
    const dir = k === 'ArrowLeft' ? -1 : 1;
    if (e.shiftKey && rack.section) changeOffset(dir);
    else if (rack.section) focusWheel(dir === 1 ? 2 : 1);
    else if (tab > 0) filterBy(tab - 1, dir);
    else if (dir > 0) enterPlane(1);
    else leavePlane();
  } else if (k === 'Enter') {
    if (!e.repeat) openNext();
  } else if (k === ' ') {
    if (!e.repeat) {
      if (rack.section) setOffset(0);
      else trigger(rack.index);
    }
  } else if (['1', '2', '3'].includes(k)) {
    if (k === '1') leavePlane();
    else enterPlane(Number(k) - 1);
  } else if (k === '0' && rack.section) setOffset(0);
  else if (e.code === 'KeyS' && !e.repeat && rack.section) leavePlane();
  else if (e.code === 'KeyR' && !e.repeat) leavePlane();
  else return false;
  return true;
}
