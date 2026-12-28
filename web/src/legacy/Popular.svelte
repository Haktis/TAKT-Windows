<script lang="ts">
  import { onMount } from 'svelte';
  import { get } from '../lib/api';
  import { titleMeta, toError, escapeInput, nativeButton, pad } from '../lib/types';
  import type { Title } from '../lib/types';
  import Poster from './Poster.svelte';
  import Label from './Label.svelte';
  let {
    active,
    picks,
    togglePick,
    view,
    sources,
    reduced,
    busy
  }: {
    active: boolean;
    picks: Title[];
    togglePick: (t: Title) => void;
    view: (t: Title) => void;
    sources: (t: Title, auto?: boolean) => void;
    reduced: boolean;
    busy: (v: boolean) => void;
  } = $props();
  const tabs = [
    ['movie', 'MOVIES'],
    ['series', 'SERIES'],
    ['anime', 'ANIME'],
    ['picks', 'PICKS']
  ];
  let category = $state('movie'),
    index = $state(0),
    working = $state(false),
    error = $state(''),
    count = $state(5);
  let page = $state(1),
    collection = $state<Title[]>([]),
    emptyPage = $state(false);
  let dataset = $derived(category === 'picks' ? picks : collection);
  let at = $derived(Math.max(0, Math.min(index, dataset.length - 1)));
  let start = $derived(Math.max(0, Math.min(at - Math.floor(count / 2), dataset.length - count)));
  let visible = $derived(dataset.slice(start, start + count));
  let selection = $derived(dataset[at]);
  let req: AbortController;
  const marked = (t: Title) => picks.some((p) => p.id === t.id);
  async function load(kind: string, n = 1) {
    req?.abort();
    category = kind;
    error = '';
    emptyPage = false;
    if (n === 1) {
      collection = [];
      index = 0;
      page = 1;
    }
    if (kind === 'picks') {
      busy(false);
      working = false;
      return;
    }
    const ctrl = (req = new AbortController());
    working = true;
    busy(true);
    try {
      const data = await get<Title[]>('catalog', { kind, page: String(n) }, ctrl.signal);
      if (ctrl.signal.aborted) return;
      const more = data.filter((t) => !collection.some((p) => p.id === t.id));
      emptyPage = more.length === 0;
      page = n;
      if (n > 1 && more.length) index = collection.length;
      collection = [...collection, ...more];
    } catch (e) {
      if (!ctrl.signal.aborted) error = toError(e);
    } finally {
      if (!ctrl.signal.aborted) {
        busy(false);
        working = false;
      }
    }
  }
  function move(delta: number) {
    if (document.activeElement?.closest('button')) (document.activeElement as HTMLElement).blur();
    if (
      at + delta >= dataset.length &&
      category !== 'picks' &&
      !working &&
      !emptyPage &&
      dataset.length
    ) {
      void load(category, page + 1);
      return;
    }
    index = Math.max(0, Math.min(dataset.length - 1, at + delta));
  }
  function key(e: KeyboardEvent) {
    if (!active || escapeInput(e)) return;
    if (
      ![
        'ArrowLeft',
        'ArrowRight',
        'ArrowUp',
        'ArrowDown',
        'Enter',
        ' ',
        'PageUp',
        'PageDown'
      ].includes(e.key)
    )
      return;
    if (
      nativeButton(e) &&
      e.key === 'Enter' &&
      (e.target as HTMLElement)?.matches(':focus-visible') &&
      !(e.target as HTMLElement).closest('header')
    )
      return;
    e.preventDefault();
    switch (e.key) {
      case 'ArrowLeft':
      case 'ArrowRight':
        move(e.key === 'ArrowRight' ? 1 : -1);
        break;
      case 'PageUp':
      case 'PageDown':
        move(e.key === 'PageUp' ? -count : count);
        break;
      case 'ArrowUp':
      case 'ArrowDown':
        void load(
          tabs[(tabs.findIndex(([k]) => k === category) + (e.key === 'ArrowUp' ? 3 : 1)) % 4][0]
        );
        break;
      case 'Enter':
        if (selection) view(selection);
        break;
      case ' ':
        if (selection && !e.repeat) togglePick(selection);
        break;
    }
  }
  function select(i: number) {
    if (at === i) view(dataset[i]);
    else index = i;
  }
  function resize() {
    count = window.innerWidth < 590 ? 2 : window.innerWidth < 970 ? 3 : innerWidth > 2000 ? 6 : 5;
  }
  onMount(() => {
    resize();
    void load('movie');
    return () => {
      req?.abort();
      busy(false);
    };
  });
</script>

<svelte:window onkeydown={key} onresize={resize} />
<section class="workspace picker popular">
  <div class="toolbar">
    {#each tabs as [k, v]}
      <button onclick={() => load(k)} class={{ active: k === category }}>
        [{v}{k === 'picks' ? ' ' + pad(picks.length) : ''}]
      </button>
    {/each}
    {#if category === 'picks' && picks.length > 1}<button
        onclick={() => view(picks[Math.floor(Math.random() * picks.length)])}
      >
        [DRAW]
      </button>{/if}
    {#if selection}
      <div class="row end pagination">
        <button aria-label="Previous title" disabled={at === 0} onclick={() => move(-1)}>
          [‹]
        </button>
        <span>{pad(at + 1)} / {pad(dataset.length)}</span>
        <button
          aria-label="Next title"
          disabled={working || ((category === 'picks' || emptyPage) && at + 1 === dataset.length)}
          onclick={() => move(1)}
        >
          [›]
        </button>
      </div>
    {/if}
  </div>
  {#if error}<p class="problem">
      [!] {error} <button onclick={() => load(category)}>[RETRY]</button>
    </p>{/if}
  {#if selection}
    <div
      class="reel"
      style:--count={count}
      onwheel={(e) => {
        if (Math.abs(e.deltaY) > 25) move(Math.sign(e.deltaY));
      }}
    >
      {#each visible as t, i (t.id)}
        <button
          class={['cover', { focus: at === i + start }]}
          aria-label={t.name}
          aria-pressed={at === i + start}
          onclick={() => select(i + start)}
        >
          <Poster title={t} />
          {#if marked(t)}<span>[x]</span>{/if}
        </button>
      {/each}
    </div>
    <div class="blurb">
      <div>
        <h1>{selection.name}</h1>
        <p class="meta">{titleMeta(selection)}</p>
        <p class="synopsis">{selection.overview || ''}</p>
      </div>
      <div class="actions">
        {#if working}<Label name="LOADING" {reduced} />{/if}
        {#if selection.kind === 'series'}
          <button class="primary" onclick={() => view(selection)}>[EPISODES]</button>
        {:else}
          <button class="primary" onclick={() => sources(selection, true)}>[PLAY]</button>
          <button onclick={() => view(selection)}>[DETAILS]</button>
        {/if}
        <button onclick={() => togglePick(selection)}>
          {marked(selection) ? '[REMOVE PICK]' : '[+ PICK]'}
        </button>
      </div>
    </div>
  {:else if working}<div class="empty"><Label name="CATALOGUE" {reduced} /></div>
  {:else if category === 'picks'}
    <div class="empty">
      <h2>Tonight’s shortlist</h2>
      <p>Press Space on a film to keep it here for this tab.</p>
      <button onclick={() => load('movie')}>[MOVIES]</button>
    </div>
  {:else if !error}<div class="empty">No titles in this category</div>{/if}
</section>

<style>
  .popular {
    overflow: auto;
    gap: clamp(1rem, 3vh, 3rem);
  }
  .pagination {
    white-space: nowrap;
    gap: 0.45rem;
    color: var(--soft);
    font-size: 0.92em;
  }
  .reel {
    --g: clamp(1rem, 2.1vw, 3rem);
    display: grid;
    grid-template-columns: repeat(var(--count), minmax(0, 1fr));
    gap: var(--g);
    padding: 0.52rem;
    margin: auto 0 0;
    width: 100%;
    flex-shrink: 0;
  }
  .cover {
    position: relative;
    display: block;
    padding: 0;
    aspect-ratio: 2/3;
    width: 100%;
    max-width: 29vh;
    justify-self: center;
    cursor: pointer;
  }
  .cover::after {
    content: '';
    position: absolute;
    inset: 0;
    background: color-mix(in srgb, var(--base) 22%, transparent);
    transition: background 0.15s;
  }
  .cover.focus::after,
  .cover:hover::after {
    background: transparent;
  }
  .cover.focus::before {
    content: '';
    position: absolute;
    inset: -0.5rem;
    --cut: 1.55rem;
    background: var(--hot);
    clip-path: polygon(
      0 0,
      var(--cut) 0,
      var(--cut) 2px,
      2px 2px,
      2px calc(100% - 2px),
      var(--cut) calc(100% - 2px),
      var(--cut) 100%,
      0 100%,
      0 0,
      100% 0,
      100% 100%,
      calc(100% - var(--cut)) 100%,
      calc(100% - var(--cut)) calc(100% - 2px),
      calc(100% - 2px) calc(100% - 2px),
      calc(100% - 2px) 2px,
      calc(100% - var(--cut)) 2px,
      calc(100% - var(--cut)) 0,
      0 0
    );
  }
  .cover > span {
    position: absolute;
    right: 0;
    top: 0;
    padding: 0.28rem 0.48rem;
    background: var(--hot);
    color: var(--base);
    z-index: 1;
  }
  .blurb {
    margin: 0 0.5rem auto;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 2rem;
    align-items: start;
  }
  .blurb h1 {
    font-size: clamp(1.7rem, 2.65vw, 3.8rem);
    line-height: 1.18;
  }
  .blurb .actions {
    margin-top: 0;
  }
  .meta {
    margin: 0.65rem 0 1.1rem;
  }
  .synopsis {
    max-width: 82ch;
    line-clamp: 3;
    -webkit-line-clamp: 3;
  }
  @media (max-width: 940px) {
    .blurb {
      grid-template-columns: 1fr;
      gap: 1rem;
    }
    .reel {
      --g: 1.5rem;
    }
    .pagination {
      margin-left: 0;
    }
  }
  @media (max-height: 700px) {
    .cover {
      max-width: 24vh;
    }
    .synopsis {
      line-clamp: 2;
      -webkit-line-clamp: 2;
    }
  }
</style>
