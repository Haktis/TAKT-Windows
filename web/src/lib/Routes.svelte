<script lang="ts">
  import Icon from './Icon.svelte';
  import { onDestroy, untrack } from 'svelte';
  import { post } from './api';
  import { toError, type Indexer, type Network, type RouteTest } from './types';
  let {
    refresh,
    network,
    jackett,
    entries,
    updated,
    close
  }: {
    refresh: () => Promise<void>;
    network: Network;
    jackett: string;
    entries: Indexer[];
    updated: (v: Indexer) => void;
    close: () => void;
  } = $props();
  let items = $state<Indexer[]>(untrack(() => entries.map((i) => ({ ...i }))));
  let search = $state(''),
    issue = $state(''),
    testing = $state(false);
  let progress = $state(0),
    total = $state(0);
  let pending = $state<Record<string, boolean>>({});
  let controller = new AbortController();
  const shown = $derived(
    items.filter((i) =>
      [
        i.name,
        i.id,
        i.language,
        i.route,
        i.test?.route,
        i.test?.issue,
        i.test?.issue ? 'failed' : ''
      ]
        .join(' ')
        .toLowerCase()
        .includes(search.trim().toLowerCase())
    )
  );
  const enabled = $derived(shown.filter((i) => i.route !== 'off'));
  const options = { direct: 'Direct', proxy: 'Proxy', auto: 'Auto', same: 'Same' };
  const engine = $derived(
    (
      {
        system: 'System',
        direct: 'Direct',
        blocked: 'Blocked by global proxy',
        unknown: 'Unverified · paused'
      } as Record<string, string>
    )[network.engine]
  );
  function routes(i: Indexer) {
    return [i.automatic ? 'auto' : '', i.direct ? 'direct' : '', i.proxy ? 'proxy' : ''].filter(
      Boolean
    ) as (keyof typeof options)[];
  }
  async function save(i: Indexer, field: 'route' | 'download', select: HTMLSelectElement) {
    if (pending[i.id]) return;
    const route = field === 'route' ? select.value : i.route;
    const download = field === 'download' ? select.value : i.download;
    issue = '';
    pending[i.id] = true;
    try {
      const data = await post<Indexer>('route', { id: i.id, route, download });
      Object.assign(i, data);
      updated(i);
    } catch (e) {
      select.value = i[field];
      issue = toError(e);
    } finally {
      pending[i.id] = false;
    }
  }
  async function test(i: Indexer, signal: AbortSignal) {
    if (signal.aborted || pending[i.id]) return;
    pending[i.id] = true;
    try {
      const t = await post<RouteTest>('test-indexer', { id: i.id, route: i.route }, signal);
      if (!signal.aborted) {
        i.test = t;
        if (!t.issue && i.route === 'auto') i.last = t.route;
        updated(i);
      }
    } catch (e) {
      if (!signal.aborted) issue = toError(e);
    } finally {
      pending[i.id] = false;
    }
  }
  async function testAll() {
    if (testing) {
      controller.abort();
      return;
    }
    const pendingItems = [...enabled];
    total = pendingItems.length;
    progress = 0;
    issue = '';
    testing = true;
    const signal = controller.signal;
    async function worker() {
      while (!signal.aborted && pendingItems.length) {
        const i = pendingItems.shift();
        if (i) {
          await test(i, signal);
          progress++;
        }
      }
    }
    await Promise.all([worker(), worker(), worker()]);
    testing = false;
    if (signal.aborted) controller = new AbortController();
  }
  let signingIn = $state(false),
    accountIssue = $state(''),
    confirmForget = $state(false);
  async function account(action: 'connect' | 'disconnect') {
    if (action === 'disconnect' && !confirmForget) {
      confirmForget = true;
      return;
    }
    signingIn = true;
    accountIssue = '';
    try {
      await post('ru-account', { action }, controller.signal);
      await refresh();
    } catch (e) {
      if (!controller.signal.aborted) accountIssue = toError(e);
    } finally {
      signingIn = false;
      confirmForget = false;
    }
  }
  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      close();
    }
  }
  onDestroy(() => controller.abort());
</script>

<svelte:window onkeydowncapture={key} />
<div class="network">
  <aside>
    <div class="eyebrow">Routing</div>
    <dl class="facts">
      <dt>Catalogue</dt>
      <dd>{network.catalogue === 'proxy' ? 'Proxy · search, posters, popular' : 'System'}</dd>
      <dt>Subtitles</dt>
      <dd>{network.subtitles === 'proxy' ? 'Proxy' : 'System'}</dd>
      <dt>TorrServer</dt>
      <dd class={{ active: network.engine === 'direct' }}>{engine}</dd>
      {#if network.catalogue === 'proxy'}<dt>Local proxy</dt>
        <dd>{network.proxyOnline ? 'Listening' : 'Offline'}</dd>{/if}
    </dl>
    {#if network.directIssue}<p class="problem">Direct · {network.directIssue}</p>{/if}
    {#if network.proxyIssue}<p class="problem">Proxy · {network.proxyIssue}</p>{/if}
    {#if network.ruWeb}
      <div class="eyebrow">RuTracker.org</div>
      <div class="row account">
        {#if network.ruWeb === 'connected'}
          <span class="active">Session saved · Proxy</span>
          {#if !confirmForget}
            <button disabled={signingIn || testing} onclick={() => account('connect')}>
              Sign in again
            </button>
          {/if}
          <button disabled={signingIn || testing} onclick={() => account('disconnect')}>
            {confirmForget ? 'Clear local session' : 'Disconnect'}
          </button>
          {#if confirmForget}<button onclick={() => (confirmForget = false)}>Cancel</button>{/if}
        {:else}
          <button class="active" disabled={signingIn || testing} onclick={() => account('connect')}>
            Sign in
          </button>
        {/if}
      </div>
      {#if signingIn}
        <p>
          Sign in on rutracker.org in the separate window. Choose Remember me. Close that window
          when signed in.
        </p>
      {:else if network.ruWeb !== 'connected'}
        <p>
          Use a dedicated browser profile through the proxy. The website keeps your session in that
          profile.
        </p>
      {/if}
      {#if accountIssue}<p class="problem">{accountIssue}</p>{/if}
    {/if}
    <div class="eyebrow">Jackett</div>
    <div class="row">
      <a target="_blank" rel="noreferrer" href={jackett}>Open direct</a>
      {#if network.proxyJackett}<a target="_blank" rel="noreferrer" href={network.proxyJackett}>
          Open proxy
        </a>{/if}
    </div>
    <p>Sign in on the route you want to use. Each profile keeps its own accounts and cookies.</p>
    <p>
      <strong>Auto</strong> remembers the last working route and tries another on connection failure.
      Available for public indexers configured in both profiles.
    </p>
    <p>
      <strong>Fetch</strong> controls .torrent retrieval. Same follows search. Switching routes requires
      a matching hash. Magnets go straight to TorrServer.
    </p>
    <p>
      <strong>Off</strong> skips searches and tests without removing the Jackett entry. Changes save immediately
      for new searches. Test results may be cached by Jackett.
    </p>
    {#if network.engine === 'direct'}<p>Direct peers can see your network address.</p>{/if}
  </aside>
  <div class="list">
    <div class="toolbar">
      <div class="field">
        <Icon name="search" /><input
          aria-label="Filter indexers"
          placeholder="Name, language, route or failed"
          bind:value={search}
        />
      </div>
      <span class="muted">{shown.length} indexers</span>
      <button
        class="active"
        disabled={!testing && (!enabled.length || Object.values(pending).some(Boolean))}
        onclick={testAll}
      >
        {testing ? 'Stop ' + progress + '/' + total : search ? 'Test visible' : 'Test all'}
      </button>
    </div>
    {#if issue}<p class="problem">{issue}</p>{/if}
    <div class="scroll">
      <div class="cells header-row">
        <span>Indexer</span><span>Search</span><span>Fetch</span><span>Last query</span><span
        ></span>
      </div>
      {#each shown as i (i.id)}
        <div class="cells entry">
          <span class="name">{i.name}</span>
          <select
            aria-label={'Search route for ' + i.name}
            value={i.route}
            disabled={pending[i.id] || testing}
            onchange={(e) => save(i, 'route', e.currentTarget)}
          >
            {#each routes(i) as v}<option value={v}>{options[v]}</option>{/each}
            <option value="off">Off</option>
            {#if i.route !== 'off' && !routes(i).includes(i.route as keyof typeof options)}<option
                disabled
                value={i.route}
              >
                {i.route} offline
              </option>{/if}
          </select>
          <select
            aria-label={'Fetch route for ' + i.name}
            value={i.download}
            disabled={i.route === 'off' ||
              (!i.automatic && i.download === 'same') ||
              pending[i.id] ||
              testing}
            onchange={(e) => save(i, 'download', e.currentTarget)}
          >
            <option value="same">Same</option>
            {#if i.automatic}{#each routes(i) as v}<option value={v}>
                  {options[v]}
                </option>{/each}
            {:else if i.download !== 'same'}
              <option disabled value={i.download}>{i.download} offline</option>
            {/if}
          </select>
          <span class="muted result">
            {#if pending[i.id]}Checking…
            {:else if i.test}<b class={{ active: !i.test.issue }}>{i.test.route}</b> · {i.test
                .issue || i.test.ms + ' ms'}
            {:else if i.last}{i.last} · saved
            {:else}—{/if}
          </span>
          <button
            disabled={i.route === 'off' || pending[i.id] || testing}
            aria-label={'Test ' + i.name}
            onclick={() => test(i, controller.signal)}
          >
            Test
          </button>
        </div>
      {:else}
        <p class="muted">No matching indexers.</p>
      {/each}
    </div>
  </div>
</div>

<style>
  .network {
    display: grid;
    grid-template-columns: minmax(0, 2.4fr) minmax(21rem, 1fr);
    gap: clamp(1.3rem, 3vw, 4rem);
    flex: 1;
    min-height: 0;
  }
  .list {
    grid-area: 1/1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
  }
  .toolbar {
    padding: 0.1rem 0.7rem 0.75rem;
    gap: 0.45rem 1rem;
  }
  .scroll {
    flex: 1;
  }
  aside {
    grid-area: 1/2;
    font-size: 0.97rem;
    padding: 1.4rem;
    border-radius: 0.6rem;
    background: var(--surface);
    line-height: 1.75;
  }
  aside p {
    margin-bottom: 1rem;
    color: var(--soft);
  }
  aside .problem {
    color: var(--hot);
  }
  .eyebrow {
    margin-bottom: 0.55rem;
  }
  .facts {
    margin: 0.75rem 0 1.65rem;
    grid-template-columns: max-content 1fr;
  }
  strong {
    font-weight: 550;
    color: var(--text);
  }
  .row {
    margin-bottom: 0.85rem;
  }
  .cells {
    display: grid;
    grid-template-columns: minmax(9ch, 1.15fr) 10ch 10ch minmax(14ch, 1.5fr) 7ch;
    align-items: center;
    gap: 1.4ch;
    overflow-wrap: anywhere;
    padding: 0.55rem 0.7rem;
    border-bottom: 1px solid var(--line);
  }
  .cells select {
    font-size: 0.92em;
    padding: 0.35rem 0.42rem;
  }
  .cells select:disabled {
    opacity: 0.55;
  }
  .header-row {
    padding-block: 0.72rem;
  }
  .entry:hover,
  .entry:focus-within {
    background: var(--panel);
  }
  .result {
    font-size: 0.86rem;
  }
  .result b {
    text-transform: uppercase;
    font-weight: 500;
  }
  @media (max-width: 1050px) {
    .network {
      grid-template-columns: 1fr;
      grid-template-rows: minmax(17rem, 1fr) auto;
      overflow: auto;
    }
    aside {
      grid-area: 2/1;
      border-top: 1px solid var(--border);
      padding-top: 1rem;
      max-height: 28vh;
    }
    .list {
      grid-area: 1/1;
    }
  }
  @media (max-width: 610px) {
    .cells select {
      min-width: 0;
      padding-inline: 0.18rem;
    }
    .cells {
      grid-template-columns: minmax(0, 1fr) 8.8ch 8.8ch 7ch;
      gap: 0.35rem 0.5rem;
      padding: 0.5rem 0;
    }
    .result {
      grid-row: 2;
      grid-column: 1/5;
    }
    .header-row span:nth-child(4) {
      display: none;
    }
    .entry {
      border-bottom: 1px solid var(--border);
    }
    .toolbar {
      padding-inline: 0;
    }
    .network {
      min-height: 28rem;
    }
  }
</style>
