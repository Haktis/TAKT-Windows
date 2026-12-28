<script lang="ts">
  import Icon from './Icon.svelte';
  import { fromAction } from 'svelte/attachments';
  import { tick, onMount, untrack } from 'svelte';
  import { get, post, streamSources } from './api';
  import type {
    SourceSearch,
    Release,
    Open,
    Batch,
    Prefs,
    Availability,
    Evidence,
    Listing
  } from './types';
  import { escapeInput, inForm, nativeButton, toError, size, reveal, episodic } from './types';
  import {
    audioSummary,
    subSummary,
    seedCount,
    compareReleases,
    initialOrder,
    loadPreset,
    trackPreferences,
    matchesRelease,
    sortNames,
    sortKeys,
    type Order,
    type Filters,
    type SortKey
  } from './sourceTools';
  import {
    createDiscovery,
    expiresAt,
    mergeEvidence,
    withListing,
    withFileHints,
    type PeerResult,
    type CheckMode
  } from './sourceScan';
  import { hasLocal, isPreview, streamFit } from './streamFit';
  import { createSignals } from './seedSignal';
  import Label from './Label.svelte';
  import SourceFilters from './SourceFilters.svelte';
  import SourceFacts from './SourceFacts.svelte';

  let {
    request,
    active,
    busy,
    back,
    open,
    reduced,
    prefs
  }: {
    request: SourceSearch;
    active: boolean;
    busy: (b: boolean) => void;
    back: () => void;
    open: (r: Open) => void;
    reduced: boolean;
    prefs: Prefs;
  } = $props();
  const columns: SortKey[] = ['quality', 'name', 'encode', 'audio', 'subs', 'size', 'seeds'];
  const shortcuts: SortKey[] = ['rank', 'stream', 'seeds', 'size'];
  const preset = loadPreset();
  let filters = $state<Filters>(preset.filters);
  let orders = $state<Order[]>(preset.orders);
  let profile = $state<Prefs>();
  let filter = $state(''),
    edition = $state(''),
    error = $state(''),
    saved = $state(false);
  let batch = $state<Batch>({ total: 0, done: 0, failed: 0 });
  let rows = $state.raw<Release[]>([]);
  let working = $state(false),
    stopped = $state(false),
    pinned = $state(false),
    showFailures = $state(false),
    freeze = $state(false);
  let index = $state(0),
    visible = $state.raw<string[]>([]),
    tabVisible = $state(true);
  let list = $state<HTMLElement>(),
    aside = $state<HTMLElement>(),
    input: HTMLInputElement;
  let checking = $state(''),
    problem = $state(''),
    problemId = $state(''),
    autoCheck = $state(false);
  let checkMode = $state<CheckMode>();
  let ctrl: AbortController, probe: AbortController | undefined;
  let liveOn = $state(true),
    liveProblem = $state('');
  let detailing = $state.raw<string[]>([]),
    scanning = $state.raw<string[]>([]);
  const enriched = new Map<string, Listing>();
  const hasLive = $derived(rows.some((r) => r.live));
  const discovery = createDiscovery({
    screen: () => ({
      rows,
      selected,
      visible,
      candidates: row ? [row, ...filtered.slice(0, 3).filter((r) => r.id !== selected)] : [],
      scanning: liveOn && !checking,
      audioFilter: !!(
        filters.audioLang ||
        filters.kind ||
        filters.subLang ||
        filters.subType ||
        filters.subFormat ||
        filters.variant ||
        filters.studio
      ),
      peerFilter: !!(
        filters.activity ||
        filters.minSeeds != null ||
        filters.maxSeeds != null ||
        sortByHealth
      )
    }),
    details: (id, info) => {
      enriched.set(id, info);
      applyUpdates(rows.map((r) => (r.id === id ? enrich(r) : r)));
    },
    swarms: refreshEvidence,
    peers: mergePeers,
    progress: (info, ids) => {
      detailing = info;
      scanning = ids;
    },
    failed: (message) => {
      liveProblem = message;
    }
  });
  const pulse = createSignals((ids) => {
    visible = ids;
  });
  const terms = $derived(filter.trim().toLowerCase().split(/\s+/).filter(Boolean));
  const editions = $derived([...new Set(rows.map((r) => r.edition).filter(Boolean))].sort());
  const filtered = $derived(rows.filter((r) => matchesRelease(r, filters, terms, edition)));
  const row = $derived(filtered[index]);
  const selected = $derived(row?.id);
  const ranked = $derived(
    filtered.reduce<Release | undefined>(
      (best, r) => (!best || r.score > best.score ? r : best),
      undefined
    )
  );
  const compare = $derived(compareReleases(orders, profile || prefs));
  const sortByHealth = $derived(orders.some(({ key }) => key === 'seeds' || key === 'stream'));
  const filtering = $derived(!!filter || !!edition || Object.keys(filters).length > 0);

  function enrich(r: Release) {
    const info = enriched.get(r.id);
    if ((!info && !r.evidence?.fileHints) || r.inspected) return r;
    return trackPreferences(withFileHints(withListing(r, info)), profile || prefs);
  }
  const visibleKey = $derived(
    [selected, ...visible.filter((id) => id !== selected)].filter(Boolean).slice(0, 15).join(',')
  );

  function manual() {
    pinned = true;
    freeze = true;
  }
  function move(i: number) {
    manual();
    index = Math.max(0, Math.min(filtered.length - 1, i));
    void tick().then(() => reveal(list));
  }
  function change(v: Filters) {
    filters = v;
    saved = false;
    move(0);
  }
  function reset() {
    filter = '';
    edition = '';
    filters = {};
    orders = [initialOrder];
    saved = false;
    rerank();
  }
  function save() {
    manual();
    try {
      localStorage.setItem('takt.sources.v1', JSON.stringify({ filters, orders }));
      saved = true;
    } catch {
      error = 'This browser could not save the view.';
    }
  }
  function rerank() {
    rows = [...rows].sort(compare);
    move(0);
    freeze = false;
  }
  function sort(key: SortKey, secondary = false) {
    const first = orders[0];
    const prev = orders.find((o) => o.key === key);
    const order = { key, desc: prev ? !prev.desc : !['name', 'encode'].includes(key) };
    orders = secondary && first.key !== key ? [first, order] : [order];
    saved = false;
    rerank();
  }
  function arrow(key: SortKey) {
    const i = orders.findIndex((o) => o.key === key);
    return i < 0 ? '' : (orders[i].desc ? '↓' : '↑') + (i === 1 ? '²' : '');
  }
  function replace(next: Release[], hold: boolean) {
    const id = hold ? selected : undefined;
    const wasVisible = id && visible.includes(id);
    const oldIndex = index;
    rows = next;
    if (id) {
      const i = filtered.findIndex((r) => r.id === id);
      index = i >= 0 ? i : Math.max(0, Math.min(index, filtered.length - 1));
      if (active && wasVisible && i >= 0 && i !== oldIndex && sortByHealth)
        void tick().then(() => reveal(list));
    }
  }
  function applyUpdates(next: Release[]) {
    // Navigation freezes positions until the next explicit sort.
    replace(freeze ? next : next.sort(compare), freeze);
  }
  function mergePeers(changes: PeerResult[]) {
    const fresh = new Map(changes.map((item) => [item.id, item]));
    applyUpdates(
      rows.map((r) => {
        const change = fresh.get(r.id);
        if (!change) return r;
        const evidence = mergeEvidence(r.evidence, {
          live: change.sample,
          fileHints: change.fileHints
        });
        return enrich({ ...r, sampleable: true, evidence });
      })
    );
  }
  function toggleLive() {
    liveOn = !liveOn;
    liveProblem = '';
    if (!liveOn) {
      discovery.pausePeers();
      probe?.abort();
    }
    try {
      localStorage.setItem('takt.livePeers', liveOn ? 'on' : 'off');
    } catch {}
  }
  $effect(() => {
    if (!active || !tabVisible) {
      discovery.pause();
      return;
    }
    rows;
    filtered;
    selected;
    visibleKey;
    liveOn;
    filters;
    orders;
    checking;
    untrack(() => discovery.wake());
  });
  function receive(b: Batch) {
    if (b.error) {
      error = b.error;
      return;
    }
    batch = b;
    if (!b.releases?.length) return;
    const merged = new Map(rows.map((v) => [v.id, v]));
    for (const entry of b.releases) {
      const prior = merged.get(entry.id);
      if (prior?.sampleable) entry.sampleable = true;
      entry.evidence = mergeEvidence(prior?.evidence, entry.evidence);
      if (prior?.inspected && !entry.inspected) {
        Object.assign(entry, {
          audio: prior.audio,
          languages: undefined,
          subs: prior.subs,
          noSubs: prior.noSubs,
          multi: prior.multi,
          inspected: true,
          quality: prior.quality,
          dimensions: prior.dimensions,
          measuredQuality: prior.measuredQuality
        });
      }
      merged.set(entry.id, enrich(entry));
    }
    applyUpdates([...merged.values()]);
  }

  function stopSearch() {
    manual();
    ctrl.abort();
    working = false;
    stopped = true;
    busy(false);
  }
  async function search() {
    ctrl?.abort();
    probe?.abort();
    discovery.reset();
    liveProblem = '';
    enriched.clear();
    liveProblem = '';
    ctrl = new AbortController();
    const current = ctrl;
    error = '';
    working = true;
    stopped = false;
    busy(true);
    pinned = false;
    index = 0;
    rows = [];
    freeze = false;
    visible = [];
    batch = { total: 0, done: 0, failed: 0 };
    showFailures = false;
    try {
      await streamSources(request, current.signal, (b) => {
        if (!current.signal.aborted) receive(b);
      });
      if (request.auto && !pinned && ranked && !error && active && !current.signal.aborted) {
        if (
          !ranked.caution &&
          (hasLocal(ranked) || (ranked.live && isPreview(ranked)) || seedCount(ranked) !== 0) &&
          !streamFit(ranked).weak
        )
          play(ranked, false);
        else pinned = true;
      }
    } catch (e) {
      if (!current.signal.aborted) error = toError(e);
    } finally {
      if (!current.signal.aborted) {
        working = false;
        busy(false);
      }
    }
  }
  function play(r: Release | undefined, inspect: boolean) {
    if (!r) return;
    manual();
    probe?.abort();
    discovery.pause();
    open({ title: request.title, release: r.id, inspect });
  }
  function refreshEvidence(updates: Availability[]) {
    const data = new Map(updates.map((v) => [v.id, v]));
    let changed = false;
    const next = rows.map((r) => {
      const v = data.get(r.id);
      if (!v) return r;
      const inspected = v.inspected && !r.inspected;
      const evidence = mergeEvidence(r.evidence, v.evidence);
      if (!inspected && JSON.stringify(evidence || null) === JSON.stringify(r.evidence || null))
        return r;
      changed = true;
      if (!inspected) return enrich({ ...r, evidence });
      return trackPreferences(
        {
          ...r,
          audio: v.audio,
          languages: undefined,
          dimensions: v.dimensions,
          measuredQuality: v.measuredQuality,
          quality:
            v.measuredQuality && parseInt(v.measuredQuality) !== parseInt(r.quality)
              ? v.measuredQuality
              : r.quality,
          subs: v.subs,
          multi: v.multi,
          inspected: true,
          noSubs: !v.subs?.length,
          evidence
        },
        profile || prefs
      );
    });
    if (changed) applyUpdates(next);
  }
  // Only 15 rows are polled. Expire every row's evidence, even if a filter
  // has hidden it or it has scrolled out of view during a long movie.
  $effect(() => {
    if (!active || !tabVisible) return;
    const next = rows.reduce((time, r) => Math.min(time, expiresAt(r.evidence)), Infinity);
    if (!Number.isFinite(next)) return;
    const timer = window.setTimeout(
      () => {
        const now = Date.now();
        applyUpdates(
          rows.map((r) =>
            expiresAt(r.evidence) <= now
              ? { ...r, evidence: mergeEvidence(r.evidence, r.evidence, now) }
              : r
          )
        );
      },
      Math.max(0, next - Date.now()) + 50
    );
    return () => clearTimeout(timer);
  });
  // One local request per settled viewport, including the selected row.
  // Stale replies cannot change a different search or the selected identity.
  $effect(() => {
    const key = visibleKey;
    if (!key || !active || !tabVisible) return;
    const abort = new AbortController();
    let timer: number;
    async function poll() {
      try {
        const data = await post<Availability[]>(
          'availability',
          { ids: key.split(',') },
          abort.signal
        );
        if (!abort.signal.aborted) refreshEvidence(data);
      } catch {
        /* Local evidence is optional. Indexer results remain usable. */
      }
      if (!abort.signal.aborted) timer = window.setTimeout(poll, 30000);
    }
    timer = window.setTimeout(poll, 500);
    return () => {
      clearTimeout(timer);
      abort.abort();
    };
  });
  async function check(id: string, mode?: CheckMode) {
    if (!id || !active || !tabVisible || checking) return;
    manual();
    const controller = new AbortController();
    probe = controller;
    checking = id;
    checkMode = mode;
    problem = '';
    problemId = '';
    try {
      if (mode) {
        await discovery.settled(id);
        if (controller.signal.aborted) return;
        const sample = await post<PeerResult[]>(
          'peers',
          { ids: [id], [mode]: true },
          controller.signal
        );
        if (!controller.signal.aborted) mergePeers(sample);
      } else {
        const evidence = await post<Evidence>('check-swarm', { id }, controller.signal);
        if (!controller.signal.aborted) refreshEvidence([{ id, evidence }]);
      }
    } catch (e) {
      if (!controller.signal.aborted) {
        problem = toError(e);
        problemId = id;
      }
    } finally {
      if (controller === probe) {
        probe = undefined;
        checking = '';
        checkMode = undefined;
      }
    }
  }
  $effect(() => {
    const id = selected;
    if (!active || !tabVisible || !id) {
      probe?.abort();
      return;
    }
    if (aside) aside.scrollTop = 0;
    return () => probe?.abort();
  });
  $effect(() => {
    if (
      !active ||
      !tabVisible ||
      !autoCheck ||
      (request.auto && !pinned) ||
      row?.live ||
      !row?.checkable ||
      row.evidence?.scraped ||
      checking ||
      problemId === selected
    )
      return;
    const id = row.id;
    const timer = window.setTimeout(() => void check(id), 800);
    return () => clearTimeout(timer);
  });

  function key(e: KeyboardEvent) {
    if (
      !active ||
      escapeInput(e) ||
      nativeButton(e) ||
      (e.target as HTMLElement)?.matches?.('select')
    )
      return;
    if (!inForm(e) && e.key === '/') {
      e.preventDefault();
      input.focus();
      return;
    }
    if (inForm(e) && e.target !== input) return;
    if (e.key === 'Enter') {
      e.preventDefault();
      play(row, true);
      return;
    }
    if (['ArrowUp', 'ArrowDown', 'PageDown', 'PageUp'].includes(e.key)) {
      e.preventDefault();
      if (!inForm(e)) (document.activeElement as HTMLElement)?.blur();
      move(index + (e.key.endsWith('Down') ? 1 : -1) * (e.key.startsWith('Page') ? 10 : 1));
      return;
    }
    if (!inForm(e) && e.key === ' ') {
      e.preventDefault();
      play(row, false);
    }
  }
  onMount(() => {
    const visibility = () => {
      tabVisible = !document.hidden;
    };
    visibility();
    document.addEventListener('visibilitychange', visibility);
    try {
      liveOn = localStorage.getItem('takt.livePeers') !== 'off';
      autoCheck = sessionStorage.getItem('takt.checkSwarm') === 'yes';
    } catch {}
    if (request.title.id)
      void get<Prefs>('preferences', { id: request.title.id })
        .then((p) => {
          profile = p;
          if (rows.length)
            applyUpdates(rows.map((r) => (r.inspected ? trackPreferences(r, p) : enrich(r))));
        })
        .catch(() => {});
    void search();
    return () => {
      ctrl.abort();
      discovery.pause();
      probe?.abort();
      busy(false);
      document.removeEventListener('visibilitychange', visibility);
    };
  });
  function toggle() {
    manual();
    autoCheck = !autoCheck;
    if (!autoCheck) probe?.abort();
    try {
      sessionStorage.setItem('takt.checkSwarm', autoCheck ? 'yes' : 'no');
    } catch {}
  }
</script>

<svelte:window onkeydown={key} />
<section class="workspace sources">
  <div class="toolbar source-header">
    <button onclick={back}><Icon name="back" />Back</button>
    <h2>{request.title.name || request.query} {episodic(request.title)}</h2>
    <div class="row end">
      {#if working}<Label name="SEARCHING" {reduced} />{/if}
      {#if hasLive}
        <button
          class={{ active: liveOn }}
          aria-pressed={liveOn}
          aria-label="Live peer discovery"
          onclick={toggleLive}
        >
          <Icon name="pulse" />{liveOn ? 'Live' : 'Live off'}
        </button>
      {/if}
      {#if stopped}<span>Partial results</span>{/if}
      <span>{filtering ? filtered.length + ' / ' + rows.length : rows.length} releases</span>
      {#if working && batch.total}<span>{batch.done}/{batch.total}</span>{/if}
      {#if batch.failed}<button
          aria-expanded={showFailures}
          onclick={() => {
            manual();
            showFailures = !showFailures;
          }}
        >
          {batch.failed} unavailable {showFailures ? '[−]' : '[+]'}
        </button>{/if}
    </div>
  </div>
  {#if showFailures}<p class="muted failures">{batch.unavailable?.join(' · ')}</p>{/if}
  <div class="toolbar filters">
    <div class="field">
      <Icon name="search" /><input
        bind:this={input}
        aria-label="Filter results"
        placeholder="Filter releases"
        bind:value={filter}
        oninput={() => move(0)}
        onfocus={manual}
      />
    </div>
    {#if editions.length || edition}
      <select aria-label="Cut" bind:value={edition} onchange={() => move(0)} onfocus={manual}>
        <option value="">All cuts</option>
        {#each editions as cut}<option value={cut}>{cut}</option>{/each}
      </select>
    {/if}
    <div class="segment sorts">
      {#each shortcuts as key}
        {const name = $derived(sortNames[key])}
        <button
          class={{ active: orders.some((o) => o.key === key) }}
          aria-label={name}
          onclick={(e) => sort(key, e.shiftKey)}
        >
          {name}{arrow(key)}
        </button>
      {/each}
      <select
        aria-label="Sort releases by"
        value={orders[0].key}
        onfocus={manual}
        onchange={(e) => sort(e.currentTarget.value as SortKey)}
      >
        {#each sortKeys as k}<option value={k}>{sortNames[k]}</option>{/each}
      </select>
      <button aria-label="Reverse sort" onclick={() => sort(orders[0].key)}>
        {orders[0].desc ? '↓' : '↑'}
      </button>
    </div>
    {#if working && request.auto && !pinned}
      <button onclick={manual}>Choose manually</button>
    {:else if working}
      <button onclick={stopSearch}> Stop search </button>
    {:else}
      <button onclick={search}><Icon name="refresh" />Refresh</button>
    {/if}
  </div>
  <SourceFilters
    {rows}
    count={filtered.length}
    {filters}
    {change}
    {manual}
    {reset}
    {save}
    {saved}
  />
  {#if error}<div class="problem">[!] {error}</div>{/if}
  {#if liveProblem}<div class="problem">
      {liveProblem}
      <button
        onclick={() => {
          discovery.pausePeers();
          liveProblem = '';
          discovery.wake();
        }}
      >
        Retry
      </button>
    </div>{/if}
  {#if filtered.length || (working && !rows.length && !error)}
    <div class="split">
      <div class="scroll" bind:this={list} onwheel={manual}>
        <div class="columns release header-row">
          {#each columns as k}
            <button
              aria-label={'Sort by ' + sortNames[k]}
              class={{ active: !!arrow(k) }}
              onclick={(e) => sort(k, e.shiftKey)}
            >
              {k === 'quality' ? 'Quality' : k === 'subs' ? 'Subs' : sortNames[k]}{arrow(k)}
            </button>
          {/each}
        </div>
        {#if !filtered.length}<p class="muted">Waiting for trackers…</p>{/if}
        {#each filtered as r, i (r.id)}
          <button
            class={['columns', 'release', { selected: i === index }]}
            data-current={i === index}
            onpointerdown={() => (freeze = true)}
            onclick={() => {
              if (index === i && pinned) play(r, true);
              else move(i);
            }}
          >
            <span>{r.quality || '—'}</span><span>{r.name}</span><span>{r.encode || '—'}</span>
            <span>{audioSummary(r)}</span><span>{subSummary(r)}</span><span>{size(r.size)}</span>
            <span class="seed">
              <span class="trace">
                <canvas
                  aria-hidden="true"
                  width="1"
                  height="1"
                  {@attach fromAction(pulse, () => ({
                    row: r,
                    selected: i === index,
                    checking: checking === r.id || scanning.includes(r.id),
                    active: active && tabVisible,
                    reduced
                  }))}
                ></canvas>
              </span>
              <span class={['count', { preview: isPreview(r) }]}>{seedCount(r) ?? '—'}</span>
            </span>
          </button>
        {/each}
      </div>
      {#if row}
        <aside bind:this={aside}>
          <SourceFacts
            {row}
            play={(inspect) => play(row, inspect)}
            checking={checking === row.id}
            {checkMode}
            check={(mode) => check(row.id, mode)}
            scanning={scanning.includes(row.id)}
            detailing={detailing.includes(row.id)}
            auto={autoCheck}
            {toggle}
            problem={problemId === row.id ? problem : ''}
          />
        </aside>
      {/if}
    </div>
  {:else if !error}
    <div class="empty">
      {#if filtering && (detailing.length || scanning.length)}<span>Checking more releases…</span>
      {:else if working}<span>Waiting for trackers…</span>
      {:else if stopped && !rows.length}<span>Stopped before any releases arrived.</span>
      {:else if filtering}<span>No matches for this filter.</span><button
          class="active"
          onclick={reset}
        >
          Clear filters
        </button>
      {:else if batch.failed === batch.total}<span>[!] No trackers responded.</span>
      {:else}<span>No releases found. Try a different name.</span>{/if}
    </div>
  {/if}
</section>

<style>
  .sources {
    gap: clamp(0.65rem, 1.9vh, 1.45rem);
  }
  .source-header {
    padding-bottom: 0.85rem;
  }
  .source-header h2 {
    flex: 1;
    min-width: 8rem;
    font-size: 1.55rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .source-header .row,
  .failures {
    font-size: 0.88rem;
    color: var(--soft);
  }
  .failures {
    overflow: auto;
    max-height: 5rem;
  }
  .filters {
    border-bottom: 0;
    padding: 0;
    gap: 0.45rem 1.65rem;
  }
  .sorts {
    font-size: 0.92em;
    gap: 0.25rem;
  }
  .sorts select,
  .sorts button:last-child {
    display: none;
  }
  .filters select {
    padding: 0.5rem 0.65rem;
  }
  aside {
    padding: 0 1.15rem 1.2rem 1.4rem;
    background: var(--surface);
    border-radius: 0.55rem;
  }
  .sorts button {
    padding: 0.37rem 0.8rem;
  }
  .release:not(.selected, .header-row) > span:nth-child(n + 3) {
    color: var(--muted);
  }
  .release:not(.selected, .header-row) > span:first-child {
    color: var(--strong);
  }
  .split {
    grid-template-columns: minmax(0, 2.4fr) minmax(20rem, 1fr);
    gap: clamp(1rem, 1.6vw, 2.4rem);
  }
  .release {
    font-family: var(--mono);
    font-size: 0.92rem;
    padding-block: 0.56rem;
    grid-template-columns: 9ch minmax(0, 1fr) 7ch 7.5ch 9ch 9ch 12ch;
    gap: 1.05ch;
  }
  .header-row {
    font-size: 0.92rem;
    letter-spacing: 0;
  }
  .header-row button {
    justify-content: flex-start;
    font-size: 0.92em;
    color: inherit;
    letter-spacing: 0;
    padding: 0;
    text-overflow: ellipsis;
    overflow: hidden;
  }
  .header-row button.active,
  .header-row button:hover {
    color: var(--hot);
  }
  .release > :nth-child(n + 6) {
    text-align: right;
    justify-content: flex-end;
  }
  .seed {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.65ch;
    align-self: stretch;
    margin-block: -0.46rem;
  }
  .trace {
    flex: 1;
    align-self: stretch;
    position: relative;
  }
  .seed canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .count {
    flex: none;
    min-width: 4ch;
    font-weight: 620;
    font-variant-numeric: tabular-nums;
  }
  .count.preview {
    color: var(--soft);
    font-weight: 450;
  }
  .selected .count.preview {
    color: var(--base);
  }
  @media (min-width: 1900px) {
    .release {
      grid-template-columns: 10ch minmax(0, 1fr) 9ch 10ch 11ch 10ch 15ch;
      gap: 1.35ch;
    }
  }
  @media (max-width: 1360px) {
    .sorts button {
      padding-inline: 0.45rem;
    }
    .sorts {
      padding: 0;
      background: transparent;
    }
    .sorts select,
    .sorts button:last-child {
      display: inline-block;
    }
    .sorts button:first-child,
    .sorts button:nth-child(2) {
      display: none;
    }
    .release {
      grid-template-columns: 9ch minmax(0, 1fr) 7.5ch 9ch 9ch 12ch;
    }
    .release > :nth-child(3) {
      display: none;
    }
  }
  @media (max-width: 1200px) {
    .release {
      grid-template-columns: 9ch minmax(0, 1fr) 8ch 9ch 12ch;
    }
    .release > :nth-child(5) {
      display: none;
    }
    .filters {
      gap: 0.4rem 1rem;
    }
    .sorts {
      gap: 0.4rem 0.8rem;
    }
    .field {
      min-width: min(13rem, 100%);
    }
  }
  @media (max-width: 1000px) {
    .release {
      grid-template-columns: 9ch minmax(0, 1fr) 9ch 12ch;
    }
    .release > :nth-child(4) {
      display: none;
    }
  }
  @media (max-width: 900px) {
    .split {
      grid-template-columns: 1fr;
      gap: 0.85rem;
      grid-template-rows: minmax(9rem, 1fr) auto;
    }
    .split aside {
      max-height: 30vh;
      padding-top: 0;
    }
    .sorts {
      gap: 0.4rem 0.65rem;
    }
    .sources {
      gap: 0.75rem;
    }
  }
  @media (max-width: 740px) {
    .sorts button:not(:last-child) {
      display: none;
    }
    .source-header .row {
      gap: 0.45rem 1rem;
    }
    .source-header {
      gap: 0.5rem 1rem;
    }
    .filters {
      font-size: 0.9rem;
    }
    .sorts {
      font-size: 1em;
    }
  }
  @media (max-width: 640px) {
    .release {
      grid-template-columns: minmax(0, 1fr) 8ch 8ch;
    }
    .release > :first-child {
      display: none;
    }
    .field {
      flex-basis: 100%;
    }
    .source-header .row {
      width: 100%;
    }
    .filters {
      gap: 0.25rem 0.8rem;
    }
    .source-header {
      padding-bottom: 0.45rem;
    }
    .split {
      min-height: 17rem;
    }
    .split aside {
      max-height: 23vh;
    }
  }
</style>
