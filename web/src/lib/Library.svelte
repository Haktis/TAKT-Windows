<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { get } from './api';
  import {
    none,
    stamp,
    episodic,
    escapeInput,
    nativeButton,
    reveal,
    toError,
    titleMeta
  } from './types';
  import type { Title, Item, Open } from './types';
  import Icon from './Icon.svelte';
  import Poster from './Poster.svelte';
  import Label from './Label.svelte';
  let {
    active,
    history,
    search,
    view,
    open,
    requestLink,
    sources,
    magnet,
    linking,
    reduced,
    busy,
    browse,
    back
  }: {
    active: boolean;
    history: Item[];
    search: boolean;
    view: (t: Title) => void;
    open: (v: Open) => void;
    requestLink: (i: Item) => void;
    sources: (t: Title, auto: boolean, q: string) => void;
    magnet: (s: string) => void;
    linking?: Item;
    reduced: boolean;
    busy: (v: boolean) => void;
    browse: () => void;
    back: () => void;
  } = $props();
  let input = $state<HTMLInputElement>(),
    list = $state<HTMLElement>();
  let raw = $state(''),
    direct = $state(false),
    entries = $state<Title[]>([]),
    index = $state(0),
    working = $state(false),
    error = $state('');
  let query = $derived(raw.trim());
  const isMagnet = $derived(/^magnet:\?/i.test(query));
  let filter = $state('');
  let matches = $derived(
    !filter.trim()
      ? history
      : history.filter((item) =>
          [item.title.name, item.title.original, item.file.path, episodic(item.title)]
            .join(' ')
            .toLowerCase()
            .includes(filter.trim().toLowerCase())
        )
  );
  let titles = $derived(search ? entries : matches.map((i) => i.title));
  let suggestions = $derived([...new Set(history.map((i) => i.title.name))].slice(0, 5));
  let selected = $derived(titles[index]);
  let record = $derived(search ? undefined : matches[index]);
  let controller: AbortController | undefined,
    delay = 0,
    pendingEnter = false;
  export function focusInput() {
    input?.focus();
  }
  export function type(s: string) {
    raw += s;
    focusInput();
    change();
  }
  function change() {
    controller?.abort();
    clearTimeout(delay);
    pendingEnter = false;
    working = false;
    busy(false);
    index = 0;
    entries = [];
    error = '';
    if (!query || direct || query.length < 2 || isMagnet) return;
    working = true;
    busy(true);
    delay = window.setTimeout(async () => {
      const ctrl = (controller = new AbortController());
      try {
        const data = await get<Title[]>('catalog', { kind: 'movie', q: query }, ctrl.signal);
        if (ctrl.signal.aborted) return;
        entries = data;
        if (active && pendingEnter && data[0]) view(data[0]);
      } catch (e) {
        if (!ctrl.signal.aborted) error = toError(e);
      } finally {
        if (!ctrl.signal.aborted) {
          working = false;
          busy(false);
          pendingEnter = false;
        }
      }
    }, 240);
  }
  function run() {
    if (search && isMagnet) {
      magnet(query);
      return;
    }
    if (search && !query) return;
    if (search && !linking && (direct || (!entries.length && !working && query.length >= 2))) {
      sources(none, false, query);
      return;
    }
    if (working) {
      pendingEnter = true;
      return;
    }
    if (record) {
      open({ history: record.key, next: record.finished && !!record.files?.length });
      return;
    }
    if (selected) view(selected);
  }
  function key(e: KeyboardEvent) {
    if (!active || escapeInput(e) || nativeButton(e)) return;
    if (e.key === 'Enter') {
      e.preventDefault();
      run();
      return;
    }
    if (!titles.length || !['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp'].includes(e.key)) return;
    e.preventDefault();
    if (document.activeElement?.closest('button')) (document.activeElement as HTMLElement).blur();
    let n = e.key.endsWith('Down') ? 1 : -1;
    if (e.key.startsWith('Page')) n *= 10;
    index = Math.max(0, Math.min(titles.length - 1, index + n));
    void tick().then(() => reveal(list));
  }
  function select(i: number) {
    if (index === i) {
      run();
      return;
    } else {
      index = i;
      input?.focus({ preventScroll: true });
    }
  }
  onMount(() => {
    if (search) focusInput();
    return () => {
      clearTimeout(delay);
      controller?.abort();
      busy(false);
    };
  });
</script>

<svelte:window onkeydown={key} />
<section class="workspace picker">
  <div class="toolbar">
    {#if search}
      <div class="field">
        <Icon name="search" />
        <input
          bind:this={input}
          aria-label="Search"
          placeholder={direct ? 'Release name or group' : 'Название, title, IMDb ID or magnet'}
          spellcheck="false"
          autocomplete="off"
          value={raw}
          oninput={(e) => {
            raw = e.currentTarget.value;
            change();
          }}
        />
        {#if raw}<button
            aria-label="Clear"
            onclick={() => {
              raw = '';
              change();
              focusInput();
            }}
          >
            <Icon name="close" />
          </button>{/if}
      </div>
      {#if !linking}
        <div class="segment">
          <button
            class={{ active: !direct }}
            onclick={() => {
              direct = false;
              change();
              focusInput();
            }}
          >
            Titles
          </button>
          <button
            class={{ active: direct }}
            onclick={() => {
              direct = true;
              change();
              focusInput();
            }}
          >
            Releases
          </button>
        </div>
      {/if}
    {:else}
      <h2>History</h2>
      <div class="field">
        <Icon name="search" /><input
          aria-label="Filter history"
          placeholder="Filter by title, episode or file"
          bind:value={filter}
          oninput={() => (index = 0)}
        />
      </div>
    {/if}
    <button class="end" onclick={back}><Icon name="back" />Back</button>
  </div>
  {#if linking}<div class="muted">Link {linking.title.name} to a catalogue title</div>{/if}
  {#if working}
    <div class="empty"><Label name="SEARCHING" {reduced} /></div>
  {:else if !titles.length}
    <div class="empty">
      <div class="symbol"><Icon name={search ? 'search' : 'history'} /></div>
      {#if !search && filter}<h2>No matches in your history</h2>
        <button onclick={() => (filter = '')}>Clear filter</button>
      {:else if !search}<h2>Nothing watched yet.</h2>
        <p>Play a film or episode to start your history.</p>
      {:else if error}<p class="problem">[!] {error}</p>
      {:else if isMagnet && !linking}<h2>Open this magnet?</h2>
      {:else if direct}<h2>Search every configured tracker</h2>
        <p>Enter a release name, group or exact title.</p>
      {:else if query.length >= 2}<h2>No matching titles</h2>
      {:else}<h2>{linking ? 'Find the correct title' : 'Find a film or series'}</h2>
        <p>Search in Russian or English.{linking ? '' : ' A magnet skips the catalogue.'}</p>
      {/if}
      {#if search && query.length >= 2 && !linking}
        <button class="primary" onclick={run}>
          {isMagnet ? 'Open magnet' : 'Search releases'}
        </button>
      {:else if !linking && !filter}
        {#if search && suggestions.length && !direct}
          <div class="row suggestions">
            {#each suggestions as name}
              <button
                class="secondary"
                onclick={() => {
                  raw = '';
                  type(name);
                }}
              >
                <Icon name="history" />{name}
              </button>
            {/each}
          </div>
        {:else}<button class="secondary" onclick={browse}>
            <Icon name="folder" />Open a torrent
          </button>{/if}
      {/if}
    </div>
  {:else}
    <div class="split">
      <div class="scroll" bind:this={list}>
        <div class="header-row">
          {titles.length}
          {search
            ? titles.length === 1
              ? 'match'
              : 'matches'
            : titles.length === 1
              ? 'file'
              : 'files'}
        </div>
        {#each titles as title, i}
          {const item = $derived(matches[i])}
          <button
            class={['columns', 'lib', { selected: i === index }]}
            data-current={i === index}
            aria-pressed={i === index}
            onclick={() => select(i)}
          >
            <div class="thumb"><Poster {title} /></div>
            <span class="title">
              <strong>{title.name}</strong>
              <small>
                {[
                  title.year,
                  title.kind === 'series' ? 'Series' : title.kind === 'local' ? 'Local' : 'Film',
                  episodic(title),
                  title.episodeName
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </small>
            </span>
            {#if !search}
              <span class="date">
                {item.updated
                  ? new Date(item.updated).toLocaleDateString(undefined, {
                      day: 'numeric',
                      month: 'short'
                    })
                  : ''}
              </span>
              <span class="record">
                {item.finished ? 'Finished' : stamp(item.position)}
                <span class="progress">
                  <span
                    style:width={item.duration
                      ? Math.min(100, (item.position * 100) / item.duration) + '%'
                      : '0%'}
                  ></span>
                </span>
              </span>
            {/if}
            <Icon name="right" />
          </button>
        {/each}
      </div>
      {#if selected}
        <aside>
          <div class="small-poster"><Poster title={selected} /></div>
          <div class="about">
            <h2>{selected.name}</h2>
            <p class="meta">{titleMeta(selected)}</p>
            {#if record}
              <p class="muted">{record.file.path}</p>
            {:else if selected.overview}
              <p class="synopsis">{selected.overview}</p>
            {/if}
            <div class="actions">
              <button class="primary" onclick={run}>
                <Icon name={search ? 'arrow' : 'play'} />
                {search
                  ? 'Open'
                  : record?.finished
                    ? record.files?.length
                      ? 'Next episode'
                      : 'Replay'
                    : 'Resume'}
              </button>
              {#if record}
                <button onclick={() => open({ history: record!.key, inspect: true })}>
                  Tracks
                </button>
                {#if selected.kind === 'local'}<button onclick={() => requestLink(record!)}>
                    Link title
                  </button>{/if}
              {/if}
              {#if !linking}<button
                  onclick={() =>
                    sources(selected, false, selected.kind === 'local' ? selected.name : '')}
                >
                  Sources
                </button>{/if}
            </div>
          </div>
        </aside>
      {/if}
    </div>
  {/if}
</section>

<style>
  .field {
    font-size: 1.14rem;
  }
  .field button {
    color: var(--muted);
  }
  .symbol {
    font-size: 2rem;
    color: var(--hot);
  }
  .suggestions {
    justify-content: center;
    gap: 0.55rem;
    margin-top: 1rem;
  }
  .suggestions button {
    font-size: 0.92rem;
    max-width: 20rem;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .split {
    grid-template-columns: minmax(0, 1.37fr) minmax(0, 1fr);
  }
  .header-row {
    padding: 0.45rem 0 0.85rem;
  }
  .lib {
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 1.1rem;
    padding: 0.75rem 1rem;
    border-radius: var(--radius);
  }
  .lib:has(.record) {
    grid-template-columns: auto minmax(0, 1fr) auto auto auto;
  }
  .lib.selected {
    box-shadow: inset 3px 0 var(--hot);
    color: var(--text);
    background: var(--tint);
  }
  .lib.selected :global(svg),
  .lib.selected strong {
    color: var(--hot);
  }
  .thumb {
    width: 3.1rem;
    aspect-ratio: 2/3;
  }
  .title strong,
  .title small {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .title strong {
    font-size: 1.12rem;
    font-weight: 720;
  }
  small,
  .date,
  .record {
    font: 500 0.84rem/1.6 var(--mono);
    color: var(--muted);
  }
  .record {
    text-align: right;
  }
  .progress {
    display: block;
    height: 3px;
    margin-top: 0.3rem;
  }
  aside {
    display: flex;
    flex-direction: column;
    justify-content: safe center;
    padding-block: 0.5rem;
  }
  .small-poster {
    width: min(85%, 27vh);
    aspect-ratio: 2/3;
    flex: none;
    margin-bottom: 1.55rem;
  }
  .muted {
    overflow-wrap: anywhere;
  }
  .synopsis {
    -webkit-line-clamp: 3;
    line-clamp: 3;
  }
  .meta {
    margin: 0.65rem 0 1rem;
  }
  .actions {
    margin-top: 1.4rem;
  }
  @media (min-aspect-ratio: 21/10) {
    .split {
      grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr);
    }
    aside {
      flex-direction: row;
      align-items: safe center;
      gap: 2rem;
    }
    .small-poster {
      width: 40%;
      margin: 0;
    }
    .about {
      min-width: 0;
    }
  }
  @media (max-width: 900px) {
    .split {
      grid-template-columns: 1fr;
    }
    .small-poster,
    .synopsis,
    .date {
      display: none;
    }
    .lib:has(.record) {
      grid-template-columns: auto minmax(0, 1fr) auto auto;
    }
    .lib {
      gap: 0.65rem;
      padding: 0.5rem 0.75rem;
    }
    aside h2 {
      font-size: 1.3rem;
    }
    .actions {
      margin-top: 0.7rem;
    }
    .meta {
      margin: 0.35rem 0 0.65rem;
    }
    .thumb {
      width: 2.5rem;
    }
  }
  @media (max-width: 670px) {
    .field {
      flex-basis: 100%;
      order: 1;
    }
  }
</style>
