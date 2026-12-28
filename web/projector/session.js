let cancelledSession;
let session = { revision: -1, state: 'idle' },
  opening = false,
  requestedFile = 0,
  submitting = false;
function isSessionOpen() {
  return !['idle', 'ended'].includes(session.state);
}
function currentFile() {
  return (
    session.files?.find((f) => f.id === (requestedFile || session.selected)) || session.files?.[0]
  );
}
function selectedFileLabel() {
  const file = currentFile(),
    list = session.files || [];
  if (!file) return '—';
  const position =
    list.length > 1 ? z2(list.indexOf(file) + 1) + ' / ' + z2(list.length) + '    ' : '';
  return position + filename(file.path);
}
function choiceFor(track) {
  const code = codeOf(track.lang).slice(0, 3).padEnd(3, '-');
  const name = (track.name || '').trim();
  const label = [
    track.forced && !/\bforced\b/i.test(name) ? 'FORCED' : '',
    name || (track.default && !track.forced ? 'DEFAULT' : '')
  ]
    .filter(Boolean)
    .join(' · ');
  const channels =
    { 1: 'MONO', 2: '2.0', 6: '5.1', 8: '7.1' }[track.channels] ||
    (track.channels ? track.channels + ' CH' : '');
  return [code, label, track.codec ? upper(track.codec) : '', channels, track];
}
function trackPosition(r, i) {
  const list = r.tracks[i];
  // The pending audio placeholder and the subtitle OFF stop aren't streams.
  if (i === 1) return list[0][4] ? choicePosition(r.values[i] + 1, list.length) : '';
  return list.length === 1 && session.checking ? '' : choicePosition(r.values[i], list.length - 1);
}
function attachWheels() {
  const file = currentFile();
  if (!file) return;
  if (!rack.on) {
    if (adjust.on) toggleBench(false);
    if (deep) zoom(false);
    closeFinder();
    const t = session.title?.name
      ? session.title
      : { name: filename(file.path), id: '', kind: 'local' };
    enterPlane(1, filmSlot(t), true);
    rack.items.external = true;
    rack.items.pick = { ...emptyRelease, source: { name: session.release } };
  }
  const bank = rack.items;
  bank.inspecting = true;
  bank.discovery?.pause();
  const r = rowSelected();
  const media =
    session.checked?.[file.id] || (session.probe?.fileId === file.id ? session.probe : null);
  if (media?.aspect) films[rack.id].aspect = media.aspect;
  const key =
    session.id +
    '/' +
    file.id +
    '/' +
    !!session.checking +
    '/' +
    JSON.stringify(media?.tracks || []);
  if (r.trackKey !== key) {
    // A cached header can be followed by sidecars. Keep the user's
    // current track and delay as that second response arrives.
    const same = r.trackSession === session.id && r.trackFile === file.id;
    const previous = same ? [null, ...[1, 2].map((i) => r.tracks?.[i]?.[r.values[i]]?.[4])] : null;
    const tracks = media?.tracks || [];
    const audio = tracks.filter((t) => t.kind === 'audio').map(choiceFor);
    const subs = tracks.filter((t) => t.kind === 'sub').map(choiceFor);
    const fallback = session.checking ? '•••' : '—';
    r.tracks = [null, audio.length ? audio : [[fallback, '', '', '']], [['OFF', '', ''], ...subs]];
    const pref = bank.profile || profile;
    const match = ([lang]) => preference(0) === 'ANY' || preference(0) === lang;
    const prefer = audio.findIndex(
      (t) => match(t) && pref?.dub && t[1].toLowerCase().includes(pref.dub.toLowerCase())
    );
    const a = prefer >= 0 ? prefer : audio.findIndex((t) => match(t) && t[4].default);
    const b = r.tracks[2].findIndex((t) => t[0] === preference(1));
    r.values = [0, Math.max(0, a >= 0 ? a : audio.findIndex(match)), Math.max(0, b)];
    if (!same) {
      r.delay = [0, 0, 0];
      r.choseOff = false;
    } else if (r.choseOff) r.values[2] = 0;
    if (previous)
      for (const i of [1, 2]) {
        const old = previous[i];
        if (!old) continue;
        const index = r.tracks[i].findIndex(
          (t) => t[4]?.id === old.id && t[4]?.origin === old.origin
        );
        if (index >= 0) r.values[i] = index;
      }
    r.trackSession = session.id;
    r.trackFile = file.id;
    r.trackKey = key;
    for (const i of [1, 2]) {
      rack.drums[i] = drum();
      rack.drums[i].pos = r.values[i];
    }
  }
  if (!rack.section) enterPlane(1, rack.id, true);
  if (!session.selected && !session.checking && !media && !requestedFile) {
    requestedFile = file.id;
    void act({ op: 'inspect', file: file.id });
  }
  refreshGlass();
}
function cycleFile(dir) {
  if (session.state !== 'awaiting selection' || submitting) return;
  const list = session.files || [];
  if (list.length < 2) return;
  requestedFile = list[mod(list.indexOf(currentFile()) + dir, list.length)].id;
  affect(0.55, 0, 170, dir);
  void act({ op: 'inspect', file: requestedFile });
}
async function playFile() {
  if (session.state !== 'awaiting selection' || !currentFile() || submitting || requestedFile)
    return;
  const r = rowSelected(),
    file = currentFile().id;
  const audio = r.tracks[1][r.values[1]][4],
    sub = r.tracks[2][r.values[2]][4];
  submitting = true;
  affect(0.89, 0, 825);
  const ok = await act({
    op: 'play',
    file,
    audio,
    sub,
    subOff: !sub,
    audioDelay: r.delay[1] / 1000,
    subDelay: sub ? r.delay[2] / 1000 : 0
  });
  if (!ok) submitting = false;
}
async function act(change) {
  try {
    acceptSession(await post('action', { id: session.id, ...change }));
    return true;
  } catch (e) {
    requestedFile = 0;
    notice(e.message);
    return false;
  }
}
function cancelSession() {
  if (isSessionOpen()) {
    cancelledSession = session.id;
    void act({ op: 'cancel' }).then((ok) => {
      if (!ok) cancelledSession = undefined;
    });
  }
}
async function openSession(req, file) {
  if (opening || (isSessionOpen() && session.state !== 'failed')) return;
  const origin = req.release ? rack.items : null;
  opening = true;
  requestedFile = 0;
  try {
    const s = file ? await upload(file, req.title) : await post('open', req);
    if (origin && origin.controller.signal.aborted) {
      await post('action', { id: s.id, op: 'cancel' });
      return;
    }
    acceptSession(s);
  } catch (e) {
    if (rack.on) {
      rack.items.inspecting = false;
      rack.items.discovery?.wake();
    }
    notice(e.message);
  } finally {
    opening = false;
  }
}
function acceptSession(next, fresh = false) {
  if (!fresh && next.revision <= session.revision) return;
  if (cancelledSession && next.id === cancelledSession && next.state === 'awaiting selection')
    return;
  if (next.state === 'idle' || next.state === 'ended') cancelledSession = undefined;
  const prior = session;
  session = next;
  screenEl.dataset.session = session.state;
  if (session.state !== 'awaiting selection') {
    submitting = false;
    requestedFile = 0;
  }
  if (session.state === 'awaiting selection') {
    if (requestedFile === session.selected) requestedFile = 0;
    if (!requestedFile) attachWheels();
  } else if (!isSessionOpen()) {
    if (rack.items?.inspecting) {
      rack.items.inspecting = false;
      if (rack.items.external || session.state === 'ended' || prior.active) leavePlane(true);
      else if (rack.section) leavePlane();
      else rack.items.discovery?.wake();
    }
    if (session.history || session.state === 'ended' || prior.active)
      loadHistory(true).catch((e) => notice(e.message));
  } else if (session.state === 'failed' && rack.on) {
    // Leave the failed file's controls operable for retry and cancellation.
    rack.items.inspecting = true;
  }
  showSession();
  wake();
}
function observeSession() {
  const events = new EventSource('/api/events');
  let fresh = true;
  events.onopen = () => {
    fresh = true;
  };
  events.onmessage = (e) => {
    acceptSession(JSON.parse(e.data), fresh);
    fresh = false;
  };
  events.onerror = () => notice('TAKT   /   OFFLINE');
}
async function importFile(file) {
  if (!file) return;
  if (rack.section && /\.(srt|vtt|ass|ssa)$/i.test(file.name)) {
    const r = rowSelected(),
      id = currentFile()?.id;
    try {
      const t = await upload(file);
      if (!rack.section || id !== currentFile()?.id || r !== rowSelected()) return;
      r.tracks[2].push(choiceFor(t));
      focusWheel(2);
      changeRow(2, r.tracks[2].length - 1);
    } catch (e) {
      notice(e.message);
    }
    return;
  }
  if (!file.name.toLowerCase().endsWith('.torrent')) return;
  if (rack.on) leavePlane(true);
  await openSession({}, file);
}
