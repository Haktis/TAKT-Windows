<script lang="ts">
  import { onMount } from 'svelte';
  import { get } from './api';
  import { titleMeta, toError, escapeInput, nativeButton, pad } from './types';
  import type { Title } from './types';
  import Icon from './Icon.svelte';
  import Poster from './Poster.svelte';
  import Label from './Label.svelte';
  let {
    active,
    shortlist = $bindable(false),
    picks,
    togglePick,
    view,
    sources,
    reduced,
    busy
  }: {
    active: boolean;
    shortlist: boolean;
    picks: Title[];
    togglePick: (t: Title) => void;
    view: (t: Title) => void;
    sources: (t: Title, auto?: boolean) => void;
    reduced: boolean;
    busy: (v: boolean) => void;
  } = $props();
  const tabs = [
    ['movie', 'Movies'],
    ['series', 'Series'],
    ['anime', 'Anime'],
    ['picks', 'Picks']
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
  let req: AbortController,
    lastStep = 0;
  const marked = (t: Title) => picks.some((p) => p.id === t.id);
  async function load(kind: string, n = 1) {
    req?.abort();
    category = kind;
    shortlist = kind === 'picks';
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
  $effect(() => {
    if (shortlist !== (category === 'picks')) void load(shortlist ? 'picks' : 'movie');
  });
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
  function draw() {
    index = Math.floor(Math.random() * picks.length);
    view(picks[index]);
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
    if (!shortlist) void load('movie');
    return () => {
      req?.abort();
      busy(false);
    };
  });
</script>

<svelte:window onkeydown={key} onresize={resize} />
<section class="workspace picker popular">
  <div class="toolbar">
    <h2>{shortlist ? 'Tonight’s picks' : 'Popular now'}</h2>
    {#if !shortlist}
      <div class="segment">
        {#each tabs.slice(0, 3) as [k, v]}
          <button onclick={() => load(k)} class={{ active: k === category }}>{v}</button>
        {/each}
      </div>
    {:else if picks.length > 1}
      <button class="secondary" onclick={draw}><Icon name="dice" />Draw a title</button>
    {/if}
    {#if selection}
      <div class="row end pagination">
        <button
          class="square"
          aria-label="Previous title"
          disabled={at === 0}
          onclick={() => move(-1)}
        >
          <Icon name="left" />
        </button>
        <span>{pad(at + 1)} / {pad(dataset.length)}</span>
        <button
          class="square"
          aria-label="Next title"
          disabled={working || ((category === 'picks' || emptyPage) && at + 1 === dataset.length)}
          onclick={() => move(1)}
        >
          <Icon name="right" />
        </button>
      </div>
    {/if}
  </div>
  {#if error}<p class="problem">
      [!] {error} <button onclick={() => load(category)}>Retry</button>
    </p>{/if}
  {#if selection}
    <div
      class="reel"
      style:--count={Math.min(count, dataset.length)}
      onwheel={(e) => {
        if (Math.abs(e.deltaY) > 25 && performance.now() - lastStep > 95) {
          lastStep = performance.now();
          move(Math.sign(e.deltaY));
        }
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
          {#if marked(t)}<span><Icon name="bookmark" solid /></span>{/if}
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
          <button class="primary" onclick={() => view(selection)}>
            <Icon name="series" />Episodes
          </button>
        {:else}
          <button class="primary" onclick={() => sources(selection, true)}>
            <Icon name="play" />Play
          </button>
          <button onclick={() => view(selection)}><Icon name="info" />Details</button>
        {/if}
        <button onclick={() => togglePick(selection)}>
          <Icon name="bookmark" solid={marked(selection)} />{marked(selection)
            ? 'Remove pick'
            : 'Add pick'}
        </button>
      </div>
    </div>
  {:else if working}<div class="empty"><Label name="CATALOGUE" {reduced} /></div>
  {:else if category === 'picks'}
    <div class="empty">
      <h2>No picks yet</h2>
      <p>Press Space on a film to keep it here until you close this tab.</p>
      <button class="primary" onclick={() => load('movie')}>Browse movies</button>
    </div>
  {:else if !error}<div class="empty">No titles in this category</div>{/if}
</section>

<style>
  .popular {
    overflow: auto;
    gap: clamp(1.6rem, 4vh, 4rem);
  }
  .pagination {
    white-space: nowrap;
    gap: 1.2rem;
    color: var(--muted);
    font: 500 0.9rem var(--mono);
  }
  .reel {
    display: grid;
    grid-template-columns: repeat(var(--count), minmax(0, min(28vh, 18vw)));
    gap: clamp(1.2rem, 1.9vw, 3rem);
    justify-content: center;
    flex: none;
    padding: 0.5rem;
    margin: auto 0 0;
  }
  .cover {
    position: relative;
    display: block;
    padding: 0;
    aspect-ratio: 2/3;
    width: 100%;
    transition: transform 0.2s ease-out;
  }
  .cover::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--base) 31%, transparent);
    transition: background 0.15s;
  }
  .cover.focus::after,
  .cover:hover::after {
    background: transparent;
  }
  .cover.focus {
    transform: translateY(-0.3rem);
  }
  .cover.focus::before {
    content: '';
    position: absolute;
    inset: -0.4rem;
    border: 2px solid var(--hot);
    border-radius: 0.72rem;
    box-shadow: 0 0.6rem 3rem var(--tint);
  }
  .cover > span {
    position: absolute;
    right: 0.7rem;
    top: 0.7rem;
    padding: 0.45rem;
    background: var(--hot);
    color: var(--base);
    z-index: 1;
    border-radius: 0.35rem;
  }
  .blurb {
    margin: 0 0.5rem auto;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 2rem;
    align-items: start;
  }
  .blurb h1 {
    font-size: clamp(1.9rem, 3vw, 4rem);
    line-height: 1.12;
  }
  .blurb .actions {
    margin-top: 0;
  }
  .meta {
    margin: 0.65rem 0 1.1rem;
  }
  .synopsis {
    max-width: 85ch;
    line-clamp: 3;
    -webkit-line-clamp: 3;
    font-size: 1.08rem;
  }
  @media (max-width: 970px) {
    .reel {
      grid-template-columns: repeat(var(--count), minmax(0, 26vh));
    }
    .blurb {
      grid-template-columns: 1fr;
      gap: 1rem;
    }
    .popular {
      gap: 1.6rem;
    }
    .toolbar {
      gap: 1rem;
    }
  }
  @media (max-width: 650px) {
    .segment {
      order: 1;
      width: 100%;
    }
    .segment button {
      flex: 1;
    }
    .pagination {
      gap: 0.65rem;
    }
    .pagination span {
      font-size: 0.85rem;
    }
  }
  @media (max-height: 700px) {
    .synopsis {
      line-clamp: 2;
      -webkit-line-clamp: 2;
    }
  }
</style>
