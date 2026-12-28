// The same discovery scheduler as the detailed source inspector. Keep one
// release object per handle so incoming batches cannot steal a user's pick.
let lastBank;
const emptyRelease = {
  tracks: [null, [['—', '', '', '']], [['OFF', '', '']]],
  values: [0, 0, 0],
  delay: [0, 0, 0],
  minimum: 0
};
function newBank(id) {
  return {
    id,
    title: requestTitle(id),
    records: [],
    rows: [],
    sweep: { target: 0, value: 0, hit: -1, strength: 0 },
    byId: new Map(),
    checks: [],
    controller: new AbortController(),
    filters: prefs,
    profile
  };
}
function codeOf(lang) {
  const l = language(lang).toUpperCase();
  const i = shortLang.indexOf(l);
  return i >= 0 ? languages[i] : l;
}
function releaseData(bank, source) {
  let r = bank.byId.get(source.id);
  if (!r) {
    r = {
      id: source.id,
      order: bank.records.length,
      fire: -10,
      values: [0, 0, 0],
      delay: [0, 0, 0]
    };
    bank.byId.set(r.id, r);
    bank.records.push(r);
  }
  const v = withFileHints(
    withListing(
      {
        ...source,
        sampleable: r.source?.sampleable || source.sampleable,
        evidence: mergeEvidence(r.source?.evidence, source.evidence)
      },
      r.info
    )
  );
  const audio = [
    ...new Set(
      [...(v.audio || []).map((t) => t.lang), ...(v.languages || [])].filter(Boolean).map(codeOf)
    )
  ];
  const subs = (v.subs || []).map((t) => codeOf(t.lang));
  const fit = requirement(v),
    live = v.evidence?.live;
  const measured = live?.millis ? ((live.rate || 0) * 8) / 1e6 : null;
  Object.assign(r, {
    source: v,
    seeds: seedCount(v),
    measured,
    ready: measured != null,
    testable: !!(v.checkable || v.sampleable || v.scrapable || measured != null),
    roles: (v.audio || [])
      .map((t) => [t.kind, t.studio, t.variant].join(' '))
      .join(' ')
      .toUpperCase(),
    group: v.name.toUpperCase(),
    wide: parseFloat(v.dimensions) > 0 && /scope|wide/i.test(v.name),
    pack: v.episode && !!v.range?.length,
    minimum: fit?.target || 0,
    estimate: fit?.assumed,
    size: v.size / 1073741824,
    res: parseInt(v.measuredQuality || v.quality) || 0,
    codec: (v.encode || v.codec || '—').toUpperCase(),
    audio,
    subs,
    langs:
      audio.map((t) => shortLang[languages.indexOf(t)] || t).join('/') || (v.multi ? 'MULTI' : '—')
  });
  bank.dirty = true;
}
function receiveEvidence(bank, updates) {
  for (const entry of updates || []) {
    const r = bank.byId.get(entry.id);
    if (!r) continue;
    const evidence = entry.evidence || { live: entry.sample, fileHints: entry.fileHints };
    const hints = entry.inspected ? { ...entry, languages: undefined } : null;
    releaseData(bank, { ...r.source, ...hints, evidence });
  }
  wake();
}
function discoveryFor(bank) {
  return createDiscovery({
    screen() {
      const visible = rowMap()
        .map((p) => bank.rows[p.row]?.id)
        .filter(Boolean);
      return {
        rows: bank.records.map((r) => r.source),
        selected: bank.pick?.id,
        visible,
        candidates: [
          bank.pick,
          ...bank.rows.filter((r) => visible.includes(r.id) && r !== bank.pick)
        ]
          .filter(Boolean)
          .slice(0, 3)
          .map((r) => r.source),
        audioFilter: !!(prefs[0] || prefs[1]),
        peerFilter: false,
        scanning: liveChecks && !rack.pending.size
      };
    },
    details(id, info) {
      const r = bank.byId.get(id);
      if (r) {
        r.info = info;
        releaseData(bank, r.source);
        wake();
      }
    },
    swarms: (data) => receiveEvidence(bank, data),
    peers: (data) => receiveEvidence(bank, data),
    progress() {},
    failed(message) {
      bank.problem = message;
    }
  });
}
let liveChecks = true;
try {
  liveChecks = localStorage.getItem('takt.livePeers') !== 'off';
} catch {}
async function findSources(bank) {
  const { signal } = bank.controller;
  bank.discovery = discoveryFor(bank);
  const query = films[bank.id].query || (bank.title.kind === 'local' ? bank.title.name : undefined);
  try {
    if (bank.title.id) {
      bank.profile = await get('preferences', { id: bank.title.id }, signal);
      if (signal.aborted) return;
      if (!bank.pinned) setFilters(bank.profile);
      refreshGlass();
    }
    await streamSources({ title: bank.title, query }, signal, (b) => {
      if (signal.aborted) return;
      bank.failed = b.failed;
      bank.total = b.total;
      bank.error = b.error;
      // One completion per enabled indexer, even for empty or failed replies.
      // Subsequent peer checks are independent of this finite search.
      if (b.total > 0 && Number.isFinite(b.done)) {
        bank.sweep.target = Math.max(bank.sweep.target, cut(b.done / b.total));
        screenEl.dataset.indexers = b.done + '/' + b.total;
      }
      for (const row of b.releases || []) releaseData(bank, row);
      rack.rev++;
      wake();
    });
    if (bank.failed && bank.failed === bank.total && !bank.records.length)
      bank.error = 'INDEXERS   /   OFFLINE';
  } catch (e) {
    if (!signal.aborted) bank.error = e.message;
  } finally {
    bank.done = true;
    if (!signal.aborted) {
      rack.rev++;
      wake();
    }
  }
}
function updateSelection() {
  const r = rack.items?.pick;
  screenEl.dataset.sources = String(rack.items?.rows.length || 0);
  if (rack.on && rack.section && r) {
    const t = r.tracks;
    if (t)
      for (const i of [1, 2]) {
        const [lang, label, codec, channels] = t[i][r.values[i]];
        nav[i].setAttribute('aria-label', sections[i] + ' ' + lang);
        nav[i].setAttribute(
          'aria-description',
          [trackPosition(r, i), label, codec, channels].filter(Boolean).join(', ')
        );
      }
  }
  if (rack.on && !rack.section && r) {
    project.setAttribute('aria-label', 'Select tracks for ' + r.source.name);
    project.style.top = screenY(latch(rack.index));
    screenEl.dataset.seeds = String(r.seeds ?? '');
  }
}
function trigger(i) {
  const bank = rack.items,
    r = bank.rows[i];
  if (!r || !r.testable || rack.pending.has(r) || bank.inspecting) return;
  bank.pinned = true;
  r.fire = time;
  rack.pending.add(r);
  screenEl.dataset.checks = String(rack.pending.size);
  bank.checks.push(r);
  rack.rev++;
  affect(0.41, layerGeometry().probe, 477 + (i - rack.drums[0].pos) * 61, 1);
  void runChecks(bank);
}
async function runChecks(bank) {
  // Multiple explicit checks share bandwidth. Match the sampler pool so
  // a drag can fill it without exhausting the browser's HTTP connections.
  bank.running ??= 0;
  if (bank.running >= 4) return;
  bank.running++;
  const { signal } = bank.controller;
  while (bank.checks.length && !signal.aborted) {
    const r = bank.checks.shift(),
      id = r.id;
    try {
      await bank.discovery.settled(id);
      if (signal.aborted) break;
      const v = r.source;
      if (v.live && (v.sampleable || v.checkable)) {
        if (!v.sampleable) {
          receiveEvidence(bank, await post('peers', { ids: [id], resolve: true }, signal));
        }
        const data = await post('peers', { ids: [id], speed: true }, signal);
        if (!signal.aborted) receiveEvidence(bank, data);
      } else if (v.checkable || v.scrapable) {
        const evidence = await post('check-swarm', { id }, signal);
        if (!signal.aborted) receiveEvidence(bank, [{ id, evidence }]);
      }
    } catch (e) {
      if (!signal.aborted && !bank.inspecting) notice(e.message);
    } finally {
      if (!signal.aborted && r.ready) {
        r.settledAt = time;
        rack.settling = time + 1.12;
      }
      rack.pending.delete(r);
      if (!signal.aborted) screenEl.dataset.checks = String(rack.pending.size);
      rack.rev++;
      wake();
    }
  }
  bank.running--;
  if (!bank.running && !signal.aborted && !bank.inspecting) bank.discovery.wake();
}
