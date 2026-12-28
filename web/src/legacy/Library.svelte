<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { get } from '../lib/api';
  import {
    none,
    stamp,
    episodic,
    escapeInput,
    nativeButton,
    reveal,
    toError,
    titleMeta
  } from '../lib/types';
  import type { Title, Item, Open } from '../lib/types';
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
  let titles = $derived(search ? entries : history.map((i) => i.title));
  let selected = $derived(titles[index]);
  let record = $derived(search ? undefined : history[index]);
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
    if (!query || direct || query.length < 2 || /^magnet:\?/i.test(query)) return;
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
    if (search && /^magnet:\?/i.test(query)) {
      magnet(query);
      return;
    }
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
        <span aria-hidden="true">&gt;</span>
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
            [×]
          </button>{/if}
      </div>
      {#if !linking}
        <div class="row">
          <button
            class={{ active: !direct }}
            onclick={() => {
              direct = false;
              change();
              focusInput();
            }}
          >
            [TITLES]
          </button>
          <button
            class={{ active: direct }}
            onclick={() => {
              direct = true;
              change();
              focusInput();
            }}
          >
            [RELEASES]
          </button>
        </div>
      {/if}
    {:else}<h2>History</h2>{/if}
    <button class="end" onclick={back}>[BACK]</button>
  </div>
  {#if linking}<div class="muted">Link {linking.title.name} to a catalogue title</div>{/if}
  {#if working}
    <div class="empty"><Label name="SEARCHING" {reduced} /></div>
  {:else if !titles.length}
    <div class="empty">
      {#if !search}<h2>Nothing watched yet.</h2>
        <p>Play a film or episode to start your history.</p>
      {:else if error}<p class="problem">[!] {error}</p>
      {:else if direct}<h2>Search every configured tracker</h2>
        <p>Enter a release name, group or exact title.</p>
      {:else if query.length >= 2}<h2>No matching titles</h2>
      {:else}<h2>{linking ? 'Find the correct title' : 'Find a film or series'}</h2>
        <p>Search in Russian or English.{linking ? '' : ' A magnet skips the catalogue.'}</p>
      {/if}
      {#if search && query.length >= 2 && !linking}
        <button class="primary" onclick={run}>[SEARCH RELEASES]</button>
      {:else if !linking}<button onclick={browse}>[OPEN TORRENT]</button>{/if}
    </div>
  {:else}
    <div class="split">
      <div class="scroll" bind:this={list}>
        <div class="columns lib header-row">
          <span>Year</span><span>Title</span><span>{search ? 'Type' : 'Position'}</span>
        </div>
        {#each titles as title, i}
          <button
            class={['columns', 'lib', { selected: i === index }]}
            data-current={i === index}
            onclick={() => select(i)}
            ondblclick={() => {
              index = i;
              run();
            }}
          >
            <span>{title.year || '—'}</span>
            <span>{title.name}{title.episode ? '   ' + episodic(title) : ''}</span>
            <span>
              {search
                ? title.kind === 'series'
                  ? 'Series'
                  : 'Film'
                : history[i].finished
                  ? 'Finished'
                  : stamp(history[i].position)}
            </span>
          </button>
        {/each}
      </div>
      {#if selected}
        <aside>
          <div class="small-poster"><Poster title={selected} /></div>
          <h2>{selected.name}</h2>
          <p class="meta">{titleMeta(selected)}</p>
          {#if record}
            <p class="muted">{record.file.path}</p>
          {/if}
          <div class="actions">
            <button class="primary" onclick={run}>
              {search
                ? '[OPEN]'
                : record?.finished
                  ? record.files?.length
                    ? '[NEXT EPISODE]'
                    : '[REPLAY]'
                  : '[RESUME]'}
            </button>
            {#if record}
              <button onclick={() => open({ history: record!.key, inspect: true })}>
                [TRACKS]
              </button>
              {#if selected.kind === 'local'}<button onclick={() => requestLink(record!)}>
                  [LINK TITLE]
                </button>{/if}
            {/if}
            {#if !linking}<button
                onclick={() =>
                  sources(selected, false, selected.kind === 'local' ? selected.name : '')}
              >
                [SOURCES]
              </button>{/if}
          </div>
        </aside>
      {/if}
    </div>
  {/if}
</section>

<style>
  .lib {
    grid-template-columns: 6ch 1fr 10ch;
  }
  .lib span:last-child {
    text-align: right;
  }
  aside h2 {
    margin-top: 1.3rem;
  }
  .small-poster {
    width: min(100%, 24vh);
    aspect-ratio: 2/3;
  }
  .muted {
    overflow-wrap: anywhere;
  }
</style>
