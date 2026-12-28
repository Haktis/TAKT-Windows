const finder = $('#finder'),
  query = $('#query'),
  results = $('#results'),
  message = $('#message');
let noticeTimer, searchTimer, lookup;
function utilityEvent(e) {
  return proxyDialog?.open || !finder.hidden || !!e.target.closest?.('#tools,#message,#finder');
}
function utilityKey(e) {
  const k = e.key;
  if (!finder.hidden) {
    finderKey(e);
    return true;
  }
  if (e.target.closest?.('#tools,#message') && (k === 'Enter' || k === ' ')) return true;
  if (k === 'Escape' && isSessionOpen() && session.state !== 'awaiting selection') {
    e.preventDefault();
    cancelSession();
    return true;
  }
  if (
    !rack.on &&
    !adjust.on &&
    !deep &&
    !isSessionOpen() &&
    !e.ctrlKey &&
    !e.isComposing &&
    k.length === 1 &&
    /[\p{L}\p{N}]/u.test(k)
  ) {
    e.preventDefault();
    query.value = k;
    showFinder();
    query.setSelectionRange(k.length, k.length);
    return true;
  }
  if (k === '/' && !adjust.edit && !isSessionOpen()) {
    e.preventDefault();
    showFinder();
    return true;
  }
  if ((k === 'Enter' || k === ' ') && e.target === $('#return')) {
    e.preventDefault();
    if (!e.repeat) toggleBench(!adjust.on);
    return true;
  }
  return false;
}
function layoutUtility() {
  const b = $('#return'),
    r = $('#resume'),
    grip = ribPoint();
  b.hidden = rack.on || deep;
  b.setAttribute('aria-label', adjust.on ? 'Return' : 'Settings');
  Object.assign(b.style, {
    left: 50 + (grip.x / g.w) * 100 + '%',
    top: screenY(grip.y),
    width: (124 / g.w) * 100 + '%',
    height: screenHeight(54)
  });
  r.hidden = rack.on || deep || adjust.on || slot === 1 || !showId;
  r.setAttribute('aria-label', 'Resume ' + displayTitle(showId));
  Object.assign(r.style, {
    left: '50%',
    top: screenY(513),
    width: Math.min(0.83, 633 / g.w) * 100 + '%',
    height: screenHeight(70)
  });
  $('#find').hidden = adjust.on || rack.on;
  $('#load').hidden = adjust.on || (rack.on && !rack.section);
  $('#load').setAttribute('aria-label', rack.section ? 'Import subtitles' : 'Open torrent');
  $('#picker').accept = rack.section ? '.ass,.ssa,.vtt,.srt' : '.torrent';
}
function control(node, label, action, name) {
  const b = document.createElement('button');
  b.textContent = label;
  b.onclick = action;
  if (name) b.setAttribute('aria-label', name);
  node.append(b);
  return b;
}
function notice(text) {
  clearTimeout(noticeTimer);
  message.hidden = false;
  message.textContent = text;
  noticeTimer = setTimeout(showSession, 3800);
}
function showSession() {
  clearTimeout(noticeTimer);
  message.replaceChildren();
  const waiting = session.state === 'awaiting selection';
  message.hidden = !isSessionOpen() || (waiting && !session.checking);
  if (message.hidden) return;
  const failed = session.state === 'failed';
  message.textContent = failed
    ? session.message
    : waiting
      ? 'FFPROBE'
      : session.state.toUpperCase();
  if (failed) {
    control(message, '↻', () => act({ op: 'retry' }), 'Retry');
    if (session.title?.name && !rack.on)
      control(message, 'SOURCES', () => {
        cancelSession();
        enterPlane(0, filmSlot(session.title));
      });
  }
  if (!waiting)
    control(message, session.active ? '■' : '×', cancelSession, session.active ? 'Stop' : 'Cancel');
}
let searchRows = [],
  searchIndex = -1,
  searchID = 0,
  searchDirect = false,
  waitingForSearch = false,
  pendingEnter = false,
  detailMode = false;
let previewTimer;
const preview = $('#preview'),
  searchReadout = $('#searchReadout');
function showFinder(restore = false) {
  if (isSessionOpen()) return;
  if (deep) zoom(false);
  if (adjust.on) toggleBench(false);
  if (rack.on) leavePlane(true);
  drag = null;
  over = -1;
  if (!restore && (query.value.length === 1 || /^magnet:/i.test(query.value))) searchDirect = false;
  finder.hidden = false;
  screenEl.dataset.search = 'on';
  query.focus();
  query.select();
  if (!restore) searchChanged();
  else if (searchID) drawPreview();
  affect(0.7, 0, 252);
}
function closeFinder() {
  clearTimeout(searchTimer);
  clearTimeout(previewTimer);
  lookup?.abort();
  pendingEnter = waitingForSearch = false;
  finder.hidden = true;
  delete screenEl.dataset.search;
  query.blur();
  affect(0.45, 0, 252);
}
function openResults(id) {
  closeFinder();
  enterPlane(0, id);
  if (rack.on) rack.items.search = true;
}
function directSearch() {
  const term = query.value.trim();
  if (term.length < 2) return;
  if (/^magnet:\?/i.test(term)) {
    closeFinder();
    query.value = '';
    openSession({ magnet: term, inspect: true });
    return;
  }
  openResults(filmSlot({ name: term }, null, term));
}
function finderKey(e) {
  if (e.isComposing) return;
  const k = e.key;
  if (k === 'Escape') {
    e.preventDefault();
    if (detailMode) {
      detailMode = false;
      drawPreview();
      query.focus();
    } else closeFinder();
  } else if (k === 'Enter' && !e.target.closest?.('button')) {
    e.preventDefault();
    if (!e.repeat) {
      if (e.shiftKey) directSearch();
      else runSearch();
    }
  } else if (['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp'].includes(k) && searchRows.length) {
    e.preventDefault();
    const d = (k.endsWith('Down') ? 1 : -1) * (k.startsWith('Page') ? 10 : 1);
    selectResult(cut(searchIndex + d, 0, searchRows.length - 1));
  } else if (k === 'Tab' && e.ctrlKey === false) {
    const buttons = [query, ...finder.querySelectorAll('button:not(:disabled)')].filter(
      (b) => b.tabIndex >= 0 && b.offsetWidth
    );
    const i = buttons.indexOf(document.activeElement);
    e.preventDefault();
    buttons[mod(i + (e.shiftKey ? -1 : 1), buttons.length)].focus();
  }
}
function runSearch() {
  if (waitingForSearch) {
    pendingEnter = true;
    return;
  }
  if (!searchID) {
    directSearch();
    return;
  }
  if (detailMode) {
    if (!films[searchID].busy || films[searchID].title.kind !== 'series') openResults(searchID);
    return;
  }
  detailMode = true;
  drawPreview();
  void loadPreview(searchID);
  affect(0.55, 200, 390);
}
async function loadPreview(id, season = films[id].season) {
  clearTimeout(previewTimer);
  const loaded = enrichFilm(id, season);
  drawPreview();
  await loaded;
  if (searchID === id && !finder.hidden) drawPreview();
}
function selectResult(index) {
  if (index < 0 || index >= searchRows.length) return;
  detailMode = false;
  const prior = results.children[searchIndex];
  if (prior) prior.setAttribute('aria-selected', 'false');
  searchIndex = index;
  searchID = filmSlot(searchRows[index]);
  const b = results.children[index];
  b.setAttribute('aria-selected', 'true');
  query.setAttribute('aria-activedescendant', b.id);
  query.focus({ preventScroll: true });
  b.scrollIntoView({ block: 'nearest' });
  searchReadout.textContent = z2(index + 1) + ' / ' + z2(searchRows.length);
  drawPreview();
  clearTimeout(previewTimer);
  const id = searchID;
  previewTimer = setTimeout(() => void loadPreview(id), 245);
  affect(0.25, -132, 350);
}
function drawPreview() {
  const f = films[searchID];
  if (!searchID || !f) return;
  const t = f.title;
  const photo = $('#searchPoster');
  if (preview.dataset.id !== String(searchID)) {
    preview.dataset.id = String(searchID);
    photo.hidden = !t.poster;
    if (t.poster) photo.src = '/api/poster?id=' + encodeURIComponent(t.poster);
    else photo.removeAttribute('src');
    if (!preferred.matches)
      preview.animate(
        [
          { opacity: 0.18, transform: 'translateY(12px)' },
          { opacity: 1, transform: 'translateY(0)' }
        ],
        { duration: 280, easing: 'ease-out' }
      );
  }
  preview.hidden = false;
  preview.classList.toggle('detail', detailMode);
  $('#previewTitle').textContent = t.name;
  $('#previewFacts').textContent = titleMeta(t);
  $('#previewLine').textContent = (detailMode ? t.overview : t.tagline) || '';
  const actions = $('#searchActions');
  actions.replaceChildren();
  if (detailMode && f.chapters.length) {
    const steps = document.createElement('div');
    actions.append(steps);
    const dial = (axis, text, step) => {
      const b = control(steps, text, () => step(1), axis + ' ' + text);
      b.className = 'milled';
      b.onwheel = (e) => {
        e.preventDefault();
        step(sign(e.deltaY));
      };
      b.onclick = (e) =>
        step(
          e.clientX && e.clientX < b.getBoundingClientRect().left + b.offsetWidth * 0.5 ? -1 : 1
        );
      b.onkeydown = (e) => {
        if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
          e.preventDefault();
          step(e.key === 'ArrowRight' ? 1 : -1);
        }
      };
    };
    if (f.seasons?.length > 1)
      dial('Season', 'S' + z2(f.season), (dir) => {
        const next = f.seasons[mod(f.seasons.indexOf(f.season) + dir, f.seasons.length)];
        if (!f.busy) void loadPreview(searchID, next);
      });
    dial('Episode', 'E' + z2(requestTitle(searchID).episode), (dir) => {
      episodes[searchID] = 1 + mod(episodes[searchID] - 1 + dir, f.chapters.length);
      drawPreview();
      affect(0.3, 230, 540, dir);
    });
    const label = document.createElement('span');
    label.textContent = requestTitle(searchID).episodeName || '';
    steps.append(label);
  }
  if (!detailMode) control(actions, 'OPEN', runSearch);
  else
    control(
      actions,
      '‹',
      () => {
        detailMode = false;
        drawPreview();
        query.focus();
      },
      'Back to results'
    );
  const source = control(actions, 'SOURCES', () => openResults(searchID));
  if (f.busy && t.kind === 'series') source.disabled = true;
}
function searchChanged() {
  clearTimeout(searchTimer);
  clearTimeout(previewTimer);
  lookup?.abort();
  searchRows = [];
  searchIndex = -1;
  searchID = 0;
  pendingEnter = waitingForSearch = detailMode = false;
  preview.hidden = true;
  preview.dataset.id = '';
  query.removeAttribute('aria-activedescendant');
  results.replaceChildren();
  searchReadout.textContent = '00';
  finder.classList.remove('looking');
  $('#titleMode').setAttribute('aria-pressed', String(!searchDirect));
  $('#releaseMode').setAttribute('aria-pressed', String(searchDirect));
  const term = query.value.trim();
  if (!term) return;
  const magnet = /^magnet:\?/i.test(term);
  const direct = () => control(results, magnet ? 'MAGNET' : 'SOURCES   /   ' + term, directSearch);
  if (magnet || searchDirect) {
    direct();
    return;
  }
  if (term.length < 2) return;
  const controller = (lookup = new AbortController());
  waitingForSearch = true;
  finder.classList.add('looking');
  searchTimer = setTimeout(async () => {
    try {
      const list = await get('catalog', { kind: 'movie', q: term }, controller.signal);
      if (controller.signal.aborted) return;
      searchRows = list || [];
      for (const [i, t] of searchRows.entries()) {
        const b = control(results, '', () => (i === searchIndex ? runSearch() : selectResult(i)));
        b.id = 'result-' + i;
        b.tabIndex = -1;
        b.setAttribute('role', 'option');
        b.setAttribute('aria-selected', 'false');
        for (const word of [z2(i + 1), t.name, t.year || '—', t.kind === 'series' ? 'TV' : 'FM']) {
          const part = document.createElement('span');
          part.textContent = word;
          b.append(part);
        }
      }
      if (searchRows.length) selectResult(0);
      else direct();
    } catch {
      if (!controller.signal.aborted) {
        searchReadout.textContent = 'OFFLINE';
        direct();
      }
    } finally {
      if (!controller.signal.aborted) {
        finder.classList.remove('looking');
        waitingForSearch = false;
        if (pendingEnter && searchRows.length) runSearch();
        pendingEnter = false;
      }
    }
  }, 240);
}
$('#titleMode').onclick = () => {
  searchDirect = false;
  searchChanged();
  query.focus();
};
$('#releaseMode').onclick = () => {
  searchDirect = true;
  searchChanged();
  query.focus();
};
$('#searchPoster').onerror = () => {
  $('#searchPoster').hidden = true;
};
$('#find').onclick = () => showFinder();
$('#dismiss').onclick = closeFinder;
query.oninput = searchChanged;
$('#load').onclick = () => $('#picker').click();
$('#picker').onchange = (e) => {
  void importFile(e.target.files[0]);
  e.target.value = '';
};
$('#toolsMore').onclick = (event) => {
  if (!event.shiftKey) {
    location.assign('/?classic');
    return;
  }
  const mode = adjust.on
    ? 'settings'
    : rack.on && !rack.section
      ? 'sources'
      : slot === 2
        ? 'history'
        : inPopular()
          ? 'film'
          : '';
  try {
    if (mode === 'sources' || mode === 'film') {
      const id = mode === 'sources' ? rack.id : showId;
      if (id)
        sessionStorage.setItem(
          'takt.selection',
          JSON.stringify({ title: requestTitle(id), query: films[id].query })
        );
    }
  } catch {}
  location.assign('/?advanced=' + mode);
};
window.addEventListener('dragover', (e) => e.preventDefault());
window.addEventListener('drop', (e) => {
  e.preventDefault();
  void importFile(e.dataTransfer?.files[0]);
});
window.addEventListener('paste', (e) => {
  if (proxyDialog?.open || !finder.hidden || adjust.edit || rack.on || isSessionOpen()) return;
  const s = e.clipboardData?.getData('text')?.trim();
  if (s) {
    e.preventDefault();
    query.value = s;
    showFinder();
  }
});
let portable, proxyDialog;
function openProxy() {
  if (!portable?.portable || proxyDialog?.open) return;
  const first = portable.setup;
  const dialog = (proxyDialog = document.createElement('dialog'));
  dialog.id = 'portable-network';
  dialog.setAttribute('aria-labelledby', 'proxy-title');
  dialog.innerHTML = `
    <form>
      <header>TAKT   /   NETWORK</header>
      <h2 id="proxy-title">PROXY</h2>
      <label for="proxy-address">HTTP   /   SOCKS5</label>
      <input id="proxy-address" name="address" type="text" maxlength="2048" placeholder="host:port" autocomplete="off" spellcheck="false" autocapitalize="off" autofocus />
      <output aria-live="polite"></output>
      <footer>
        <button type="button" class="cancel">CANCEL</button>
        <button type="button" class="direct">DIRECT ONLY</button>
        <button type="submit">[ APPLY ]</button>
      </footer>
    </form>`;
  screenEl.append(dialog);
  const field = dialog.querySelector('input'),
    output = dialog.querySelector('output');
  if (portable.address) field.placeholder = portable.address;
  const exit = dialog.querySelector('.cancel');
  exit.hidden = first;
  exit.onclick = () => dialog.close();
  dialog.oncancel = (e) => {
    if (first) e.preventDefault();
  };
  dialog.onclose = () => {
    dialog.remove();
    proxyDialog = null;
  };
  for (const name of ['keydown', 'keyup', 'paste', 'drop', 'pointerdown', 'pointerup', 'wheel'])
    dialog.addEventListener(name, (e) => e.stopPropagation());
  const save = async (proxy) => {
    if (field.disabled) return;
    field.disabled = true;
    output.textContent = '•••';
    try {
      portable = await post('portable', { proxy });
      setDefs.endpoint[1] = portable.address
        ? portable.address.split(':')[0].toUpperCase()
        : 'DIRECT';
      dialog.close();
      if (first || new URLSearchParams(location.search).get('view') === 'proxy') {
        location.replace('/');
        return;
      }
      await readStatus();
      setTimeout(() => {
        if (adjust.on) void readStatus();
      }, 3500);
    } catch (e) {
      field.disabled = false;
      output.textContent = e.message;
      field.focus();
    }
  };
  dialog.querySelector('.direct').onclick = () => save('');
  dialog.querySelector('form').onsubmit = (e) => {
    e.preventDefault();
    const value = field.value.trim();
    if (value) void save(value);
    else field.focus();
  };
  dialog.showModal();
}
async function startProjector() {
  const data = await Promise.allSettled([
    typeReady,
    get('preferences'),
    loadHistory(),
    loadStocks(),
    get('portable').catch(() => null)
  ]);
  if (data[1].status === 'fulfilled') applyPreferences(data[1].value);
  portable = data[4].value;
  if (portable?.portable) {
    settingsBanks[3][1].unshift('endpoint');
    setDefs.endpoint[1] = portable.address
      ? portable.address.split(':')[0].toUpperCase()
      : 'DIRECT';
  }
  readMarks();
  init();
  if (
    portable?.portable &&
    (portable.setup || new URLSearchParams(location.search).get('view') === 'proxy')
  )
    openProxy();
  observeSession();
  for (const entry of data) if (entry.status === 'rejected') notice(entry.reason.message);
}
void startProjector();
